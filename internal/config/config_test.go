package config

import (
	"os"
	"path/filepath"
	"testing"
)

func writeCfg(t *testing.T, content string, mode os.FileMode) {
	t.Helper()
	root := t.TempDir()
	t.Setenv("LITTY_TEST_ROOT", root)
	if err := os.MkdirAll(filepath.Join(root, "config"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ConfigFile(), []byte(content), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(ConfigFile(), mode); err != nil {
		t.Fatal(err)
	}
}

func TestLoadParsesKeysAndComments(t *testing.T) {
	writeCfg(t, "# a comment\n\njev_model = m-1\njev_key_file=/k/file\n  # indented comment\n", 0o600)
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.JevModel != "m-1" || c.JevKeyFile != "/k/file" {
		t.Fatalf("got %+v", c)
	}
}

func TestLoadUnknownKeyFails(t *testing.T) {
	writeCfg(t, "bogus=1\n", 0o600)
	if _, err := Load(); err == nil {
		t.Fatal("want error for unknown key")
	}
}

func TestLoadRefusesGroupOrOtherBits(t *testing.T) {
	for _, m := range []os.FileMode{0o640, 0o604, 0o660, 0o644} {
		writeCfg(t, "jev_model=x\n", m)
		if _, err := Load(); err == nil {
			t.Fatalf("mode %o accepted", m)
		}
	}
}

func TestLoadMissingFileIsEmpty(t *testing.T) {
	t.Setenv("LITTY_TEST_ROOT", t.TempDir())
	c, err := Load()
	if err != nil || c != (Config{}) {
		t.Fatalf("got %+v, %v", c, err)
	}
}

func TestJevKeyFileMustBe0600AndFallsBackToEnv(t *testing.T) {
	dir := t.TempDir()
	kf := filepath.Join(dir, "key")
	os.WriteFile(kf, []byte("secret\n"), 0o600)
	os.Chmod(kf, 0o600)
	if k, err := (Config{JevKeyFile: kf}).JevKey(); err != nil || k != "secret" {
		t.Fatalf("got %q, %v", k, err)
	}
	os.Chmod(kf, 0o640)
	if _, err := (Config{JevKeyFile: kf}).JevKey(); err == nil {
		t.Fatal("loose key file accepted")
	}
	t.Setenv("TYPESAFE_API_KEY", "envkey")
	if k, err := (Config{}).JevKey(); err != nil || k != "envkey" {
		t.Fatalf("got %q, %v", k, err)
	}
	t.Setenv("TYPESAFE_API_KEY", "")
	if _, err := (Config{}).JevKey(); err == nil {
		t.Fatal("no key anywhere must error")
	}
}

func TestRunDirUsesRunUserWhenPresent(t *testing.T) {
	userRun := t.TempDir()
	home := t.TempDir()
	if got := runDir(userRun, home); got != filepath.Join(userRun, "litty") {
		t.Fatalf("with run/user: %q", got)
	}
	if got := runDir(filepath.Join(userRun, "absent"), home); got != filepath.Join(home, ".local/state/litty/run") {
		t.Fatalf("without run/user: %q", got)
	}
}

func TestTestRootMovesEverythingAndCreates0700(t *testing.T) {
	root := t.TempDir()
	t.Setenv("LITTY_TEST_ROOT", root)
	for _, d := range []string{RunDir(), StateDir(), RulesDir()} {
		if filepath.Dir(d) == d || !hasPrefix(d, root) {
			t.Fatalf("%q not under %q", d, root)
		}
		st, err := os.Stat(d)
		if err != nil || !st.IsDir() || st.Mode().Perm() != 0o700 {
			t.Fatalf("%q: %v %v", d, st, err)
		}
	}
	if !hasPrefix(ConfigFile(), root) {
		t.Fatalf("config file %q", ConfigFile())
	}
}

func hasPrefix(p, root string) bool { return len(p) > len(root) && p[:len(root)] == root }

func TestServerRunDirAndLockPath(t *testing.T) {
	t.Setenv("LITTY_TEST_ROOT", t.TempDir())
	const sock = "/tmp/tmux-1000/default"
	// sha256("/tmp/tmux-1000/default") computed independently with sha256sum.
	const hex = "7cbd633a2afc14eaaf1ef549f223186ad676349fcf8cc1043ce75a7f12832c7d"
	sd := ServerRunDir(sock)
	if filepath.Dir(sd) != RunDir() || len(filepath.Base(sd)) != 16 {
		t.Fatalf("server dir %q", sd)
	}
	lp := LockPath(sock)
	if filepath.Dir(lp) != RunDir() || filepath.Ext(lp) != ".lock" || len(filepath.Base(lp)) != 64+len(".lock") {
		t.Fatalf("lock path %q", lp)
	}
	if filepath.Base(sd) != hex[:16] || filepath.Base(lp) != hex+".lock" {
		t.Fatalf("hash mismatch: %q %q", sd, lp)
	}
	if filepath.Base(lp)[:16] != filepath.Base(sd) {
		t.Fatal("lock and server dir hash disagree")
	}
	if LockPath("/other") == lp || ServerRunDir("/other") == sd {
		t.Fatal("different sockets must differ")
	}
	if st, err := os.Stat(sd); err != nil || st.Mode().Perm() != 0o700 {
		t.Fatalf("server dir not created 0700: %v %v", st, err)
	}
}
