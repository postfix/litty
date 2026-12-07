// Package config holds litty's paths and configuration file, shared by the
// CLI, the daemon and the popup bodies. None of it reads environment
// variables except LITTY_TEST_ROOT (tests only), which moves every path under
// one folder, and TYPESAFE_API_KEY (key fallback).
package config

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

func testRoot() string { return os.Getenv("LITTY_TEST_ROOT") }

func home() string {
	h, err := os.UserHomeDir()
	if err != nil {
		return "/"
	}
	return h
}

// mk creates dir with mode 0700 (best effort: callers fail on the next write)
// and returns it.
func mk(dir string) string {
	_ = os.MkdirAll(dir, 0o700)
	return dir
}

// runDir is RunDir with its two inputs passed in, so tests can cover both
// branches.
func runDir(userRun, home string) string {
	if st, err := os.Stat(userRun); err == nil && st.IsDir() {
		return filepath.Join(userRun, "litty")
	}
	return filepath.Join(home, ".local/state/litty/run")
}

// RunDir is RUNDIR: /run/user/<uid>/litty, else ~/.local/state/litty/run.
func RunDir() string {
	if r := testRoot(); r != "" {
		return mk(filepath.Join(r, "run"))
	}
	return mk(runDir(fmt.Sprintf("/run/user/%d", os.Getuid()), home()))
}

// StateDir is STATEDIR: ~/.local/state/litty.
func StateDir() string {
	if r := testRoot(); r != "" {
		return mk(filepath.Join(r, "state"))
	}
	return mk(filepath.Join(home(), ".local/state/litty"))
}

// ConfigDir is ~/.config/litty.
func ConfigDir() string {
	if r := testRoot(); r != "" {
		return mk(filepath.Join(r, "config"))
	}
	return mk(filepath.Join(home(), ".config/litty"))
}

// ConfigPath is ConfigDir without creating the folder.
func ConfigPath() string {
	if r := testRoot(); r != "" {
		return filepath.Join(r, "config")
	}
	return filepath.Join(home(), ".config/litty")
}

// RulesPath is RulesDir without creating the folder.
func RulesPath() string { return filepath.Join(ConfigPath(), "rules") }

// RulesDir is RULESDIR: ~/.config/litty/rules.
func RulesDir() string { return mk(filepath.Join(ConfigDir(), "rules")) }

// ConfigFile is ~/.config/litty/config.
func ConfigFile() string { return filepath.Join(ConfigDir(), "config") }

func socketHash(socketPath string) string {
	sum := sha256.Sum256([]byte(socketPath))
	return hex.EncodeToString(sum[:])
}

// ServerRunDir is SRUNDIR: RUNDIR/<first 16 hex of sha256(socketPath)>.
func ServerRunDir(socketPath string) string {
	return mk(filepath.Join(RunDir(), socketHash(socketPath)[:16]))
}

// LockPath is RUNDIR/<hex sha256 of socketPath>.lock.
func LockPath(socketPath string) string {
	return filepath.Join(RunDir(), socketHash(socketPath)+".lock")
}

// Config is the parsed configuration file.
type Config struct {
	JevModel   string
	JevKeyFile string
}

// ownedByUser reports whether st belongs to the current user.
func ownedByUser(st os.FileInfo) bool {
	s, ok := st.Sys().(*syscall.Stat_t)
	return ok && int(s.Uid) == os.Getuid()
}

// Load parses the configuration file. A missing file gives an empty Config.
// Only whole-line comments are recognised, so values may contain '#'.
func Load() (Config, error) {
	path := ConfigFile()
	st, err := os.Stat(path)
	if os.IsNotExist(err) {
		return Config{}, nil
	}
	if err != nil {
		return Config{}, err
	}
	if !ownedByUser(st) {
		return Config{}, fmt.Errorf("%s: not owned by the current user", path)
	}
	if st.Mode().Perm()&0o077 != 0 {
		return Config{}, fmt.Errorf("%s: mode %o has group or other permission bits", path, st.Mode().Perm())
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, err
	}
	var c Config
	for i, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			return Config{}, fmt.Errorf("%s:%d: expected key=value", path, i+1)
		}
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		switch k {
		case "jev_model":
			c.JevModel = v
		case "jev_key_file":
			c.JevKeyFile = v
		default:
			return Config{}, fmt.Errorf("%s:%d: unknown key %q", path, i+1, k)
		}
	}
	return c, nil
}

// JevKey returns the TypeSafe API key: from JevKeyFile (which must be a
// 0600 file owned by the user), else from TYPESAFE_API_KEY.
func (c Config) JevKey() (string, error) {
	if c.JevKeyFile != "" {
		st, err := os.Stat(c.JevKeyFile)
		if err != nil {
			return "", err
		}
		if !ownedByUser(st) || st.Mode().Perm() != 0o600 {
			return "", fmt.Errorf("%s: must be owned by the user with mode 0600", c.JevKeyFile)
		}
		b, err := os.ReadFile(c.JevKeyFile)
		if err != nil {
			return "", err
		}
		return strings.TrimSpace(string(b)), nil
	}
	if k := os.Getenv("TYPESAFE_API_KEY"); k != "" {
		return k, nil
	}
	return "", fmt.Errorf("no Jev key: set jev_key_file or TYPESAFE_API_KEY")
}
