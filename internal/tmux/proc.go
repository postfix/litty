package tmux

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
)

// Replaceable in tests.
var (
	procRoot = "/proc"
	goos     = runtime.GOOS
	// psOutput runs ps(1) with the given arguments (macOS paths).
	psOutput = func(args ...string) (string, error) {
		out, err := exec.Command("ps", args...).Output()
		return string(out), err
	}
)

// TPGID returns the foreground process group of the pane's terminal, or 0
// when unknown. On Linux it is field 8 of /proc/<pid>/stat; field 2 (comm) may
// contain spaces and parentheses, so fields are counted after the last ')'.
func TPGID(panePID int) int {
	if goos == "darwin" {
		out, err := psOutput("-o", "tpgid=", "-p", strconv.Itoa(panePID))
		if err != nil {
			return 0
		}
		n, _ := strconv.Atoi(strings.TrimSpace(out))
		return max(n, 0)
	}
	b, err := os.ReadFile(filepath.Join(procRoot, strconv.Itoa(panePID), "stat"))
	if err != nil {
		return 0
	}
	i := bytes.LastIndexByte(b, ')')
	if i < 0 {
		return 0
	}
	// After ')': state ppid pgrp session tty_nr tpgid ...
	f := strings.Fields(string(b[i+1:]))
	if len(f) < 6 {
		return 0
	}
	n, err := strconv.Atoi(f[5])
	if err != nil || n < 0 {
		return 0
	}
	return n
}

// argv returns the command line of a process, or nil when unreadable.
func argv(pid int) []string {
	if goos == "darwin" {
		out, err := psOutput("-o", "args=", "-p", strconv.Itoa(pid))
		if err != nil {
			return nil
		}
		return strings.Fields(out) // ps joins argv with spaces; paths with spaces are not recoverable
	}
	b, err := os.ReadFile(filepath.Join(procRoot, strconv.Itoa(pid), "cmdline"))
	if err != nil || len(b) == 0 {
		return nil
	}
	return strings.Split(strings.TrimSuffix(string(b), "\x00"), "\x00")
}

// Command is the pane's program: the leader of the terminal's foreground
// process group, as basename(argv[0]) (the dash of a login shell dropped), or,
// for a launcher such as node, the script or package it runs. Tool runs, MCP
// servers and compilers started by the program stay in its process group, so
// they do not change the result. When the group or its command line cannot be
// read, the result is paneCurrentCommand (tmux's own view).
func Command(panePID int, paneCurrentCommand string) string {
	tpgid := TPGID(panePID)
	if tpgid == 0 {
		return paneCurrentCommand
	}
	args := argv(tpgid)
	if len(args) == 0 || args[0] == "" {
		return paneCurrentCommand
	}
	name := strings.TrimPrefix(filepath.Base(args[0]), "-")
	if name == "" {
		return paneCurrentCommand
	}
	if isLauncher[name] {
		if r := launched(name, args[1:]); r != "" {
			return r
		}
	}
	return name
}

var isLauncher = map[string]bool{"node": true, "python": true, "python3": true, "bun": true, "deno": true, "uv": true, "npx": true}

// valueOpts are the options of each launcher that take a separate value.
var valueOpts = map[string]map[string]bool{
	"node":    {"-r": true, "--require": true, "--import": true, "-e": true, "--eval": true},
	"python":  {"-c": true, "-W": true, "-X": true},
	"python3": {"-c": true, "-W": true, "-X": true},
	"npx":     {"-p": true, "--package": true},
}

// launched finds what a launcher runs: the first argument that neither starts
// with '-' nor is an option's value. For `python -m` it is the module. A path
// inside node_modules/<pkg>/ gives the package name, otherwise the basename.
// It returns "" when there is no such argument.
func launched(name string, args []string) string {
	switch {
	case (name == "deno" || name == "bun") && len(args) > 0 && args[0] == "run":
		args = args[1:]
	case name == "uv" && len(args) > 1 && args[0] == "tool" && args[1] == "run":
		args = args[2:]
	case name == "uv" && len(args) > 0 && args[0] == "run":
		args = args[1:]
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if !strings.HasPrefix(a, "-") {
			return targetName(a)
		}
		if (name == "python" || name == "python3") && a == "-m" && i+1 < len(args) {
			return args[i+1]
		}
		if valueOpts[name][a] {
			i++
		}
	}
	return ""
}

// targetName is the package name for a path inside node_modules, else the
// file's basename.
func targetName(path string) string {
	const nm = "node_modules/"
	if i := strings.LastIndex(path, nm); i >= 0 {
		parts := strings.Split(path[i+len(nm):], "/")
		if strings.HasPrefix(parts[0], "@") && len(parts) > 1 {
			return parts[1]
		}
		if parts[0] != "" && len(parts) > 1 {
			return parts[0]
		}
	}
	return filepath.Base(path)
}

var projects sync.Map // folder -> project

// gitRoot reports whether dir is a project root: its .git is a worktree
// pointer file ("gitdir: ...") or a folder holding HEAD. A stray .git folder
// without HEAD (for example one that only holds worktrees/) is not a repository.
func gitRoot(dir string) bool {
	g := filepath.Join(dir, ".git")
	st, err := os.Lstat(g)
	if err != nil {
		return false
	}
	if st.IsDir() {
		_, err := os.Stat(filepath.Join(g, "HEAD"))
		return err == nil
	}
	if !st.Mode().IsRegular() {
		return false
	}
	f, err := os.Open(g)
	if err != nil {
		return false
	}
	defer f.Close()
	buf := make([]byte, 7)
	n, _ := io.ReadFull(f, buf)
	return string(buf[:n]) == "gitdir:"
}

var hasGit = gitRoot

// Project is the nearest folder at or above cwd that is a project root (see
// gitRoot), else cwd. Results are cached per folder.
func Project(cwd string) string {
	if v, ok := projects.Load(cwd); ok {
		return v.(string)
	}
	res := cwd
	for dir := cwd; dir != "" && dir != "/" && dir != "."; dir = filepath.Dir(dir) {
		if hasGit(dir) {
			res = dir
			break
		}
	}
	projects.Store(cwd, res)
	return res
}
