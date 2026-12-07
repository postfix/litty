// Command litty is the tmux automation engine's entry point: it dispatches
// the subcommands and answers the lock-file questions (is a daemon running,
// what is its status) that need no daemon code.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"litty/internal/config"
	"litty/internal/daemon"
	"litty/internal/install"
	"litty/internal/popup"
	runprog "litty/internal/run"
	"litty/internal/tmux"
)

// Exit codes.
const (
	exitOK    = 0
	exitError = 1
	exitUsage = 2
)

// reloadWait is how long `reload` waits for the daemon's reload.result.
var reloadWait = 3 * time.Second

const usage = `usage: litty <command>

  daemon             run the engine (started from the tmux snippet)
  install            write the tmux snippet and copy the rule packs
  reload             ask the daemon to reload the rules
  test [--no-expect] <rules> <dir>
                     run rules and gate checks against recorded screens
  pause | resume     stop or restart all sends
  programs           list the programs started by rules and switch to one
  status             print litty:on, litty:paused, litty:no-utf8 or litty:off
`

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

// run executes one command line and returns the exit code.
func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return exitUsage
	}
	cmd, rest := args[0], args[1:]
	switch cmd {
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usage)
		return exitOK
	case "status", "reload", "pause", "resume":
		// These take no arguments: parse for -h and to reject strays.
		fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
		fs.SetOutput(stderr)
		if err := fs.Parse(rest); err != nil || fs.NArg() > 0 {
			if err == nil {
				fmt.Fprintf(stderr, "litty %s: unexpected argument %q\n", cmd, fs.Arg(0))
			}
			return exitUsage
		}
	case "test":
		return cmdTest(rest, stdout, stderr)
	case "install":
		return cmdInstall(stdout, stderr)
	case "warn":
		return popup.WarnMain(rest)
	case "daemon":
		bin, err := executable()
		if err != nil {
			fmt.Fprintln(stderr, "litty daemon:", err)
			return exitError
		}
		return daemon.Main(rest, bin)
	case "run-exec":
		return runprog.Main(rest)
	case "programs":
		return runprog.ProgramsMain(rest)
	default:
		fmt.Fprintf(stderr, "litty: unknown command %q\n%s", cmd, usage)
		return exitUsage
	}

	switch cmd {
	case "status":
		return cmdStatus(stdout)
	case "reload":
		return cmdReload(stdout, stderr)
	case "pause":
		return cmdOption(stderr, func() error { return tmux.SetOption("@litty_paused", "1") })
	default: // resume
		return cmdOption(stderr, func() error { return tmux.UnsetOption("@litty_paused") })
	}
}

// executable finds the running binary; a variable so tests can change it.
var executable = os.Executable

// cmdInstall writes the tmux snippet to ~/.config/litty/litty.tmux and prints
// the ~/.tmux.conf.local edits, and copies the rule packs into the rules
// folder, keeping any pack file that already exists.
func cmdInstall(stdout, stderr io.Writer) int {
	bin, err := executable()
	if err == nil {
		var snippet string
		if snippet, err = install.Render(bin); err == nil {
			path := filepath.Join(config.ConfigDir(), "litty.tmux")
			// Remove first so a stale file's mode or symlink does not apply.
			if err = os.Remove(path); err == nil || errors.Is(err, os.ErrNotExist) {
				err = os.WriteFile(path, []byte(snippet), 0o600)
			}
		}
	}
	if err != nil {
		fmt.Fprintln(stderr, "litty install:", err)
		return exitError
	}
	copied, kept, err := install.CopyPacks(config.RulesDir())
	if err != nil {
		fmt.Fprintln(stderr, "litty install:", err)
		return exitError
	}
	for _, n := range copied {
		fmt.Fprintf(stdout, "installed %s\n", n)
	}
	for _, n := range kept {
		fmt.Fprintf(stdout, "kept %s (already present)\n", n)
	}
	fmt.Fprint(stdout, install.Edits(bin))
	return exitOK
}

func cmdOption(stderr io.Writer, f func() error) int {
	if err := f(); err != nil {
		fmt.Fprintln(stderr, "litty:", err)
		return exitError
	}
	return exitOK
}

// daemonState finds the tmux server's socket and its lock file. running is
// true when the lock file exists and another process holds its lock.
type daemonState struct {
	socket  string
	lock    string
	running bool
}

func findDaemon() (daemonState, error) {
	sock, err := tmux.SocketPath()
	if err != nil {
		return daemonState{}, err // no tmux server
	}
	d := daemonState{socket: sock, lock: config.LockPath(sock)}
	f, err := os.Open(d.lock)
	if err != nil {
		return d, nil
	}
	defer f.Close()
	// A probe that wins the lock releases it when f is closed.
	switch err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); {
	case err == nil:
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	case errors.Is(err, syscall.EWOULDBLOCK):
		d.running = true
	}
	return d, nil
}

func cmdStatus(stdout io.Writer) int {
	d, err := findDaemon()
	if err != nil || !d.running {
		fmt.Fprintln(stdout, "litty:off")
		return exitOK
	}
	if v, err := tmux.ShowOption("@litty_paused"); err == nil && v == "1" {
		fmt.Fprintln(stdout, "litty:paused")
	} else if _, err := os.Stat(filepath.Join(config.ServerRunDir(d.socket), "no-utf8")); err == nil {
		fmt.Fprintln(stdout, "litty:no-utf8")
	} else {
		fmt.Fprintln(stdout, "litty:on")
	}
	return exitOK
}

// cmdReload signals the daemon and prints the result it writes. The CLI does
// not compile the rules itself: the daemon's result is the single check.
func cmdReload(stdout, stderr io.Writer) int {
	d, err := findDaemon()
	if err != nil || !d.running {
		fmt.Fprintln(stdout, "litty:off")
		return exitError
	}
	b, err := os.ReadFile(d.lock)
	pid, perr := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil || perr != nil || pid <= 1 {
		fmt.Fprintf(stderr, "litty: lock file %s holds no valid daemon pid\n", d.lock)
		return exitError
	}
	result := filepath.Join(config.ServerRunDir(d.socket), "reload.result")
	_ = os.Remove(result)
	if err := syscall.Kill(pid, syscall.SIGHUP); err != nil {
		fmt.Fprintf(stderr, "litty: signalling daemon pid %d: %v\n", pid, err)
		return exitError
	}
	deadline := time.Now().Add(reloadWait)
	for {
		if b, err := os.ReadFile(result); err == nil && len(b) > 0 {
			fmt.Fprint(stdout, string(b))
			if !strings.HasSuffix(string(b), "\n") {
				fmt.Fprintln(stdout)
			}
			if strings.TrimSpace(string(b)) == "ok" {
				return exitOK
			}
			return exitError
		}
		if time.Now().After(deadline) {
			fmt.Fprintln(stderr, "litty: no reload result from the daemon")
			return exitError
		}
		time.Sleep(20 * time.Millisecond)
	}
}
