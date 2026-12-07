package main

import (
	"bytes"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"litty/internal/config"
	"litty/internal/testroot"
)

// TestMain lets the test binary stand in for tmux (see fakeTmux).
func TestMain(m *testing.M) {
	if os.Getenv("LITTY_FAKE_TMUX") != "" {
		fakeTmuxMain()
	}
	os.Exit(testroot.Run(m))
}

// fakeTmuxMain prints fixed output: LITTY_FAKE_SOCKET for the socket path,
// LITTY_FAKE_PAUSED for @litty_paused, exit 1 when LITTY_FAKE_FAIL is set
// (no server). Every call is appended to LITTY_FAKE_LOG.
func fakeTmuxMain() {
	var args []string
	for i := 1; i < len(os.Args); i++ {
		switch os.Args[i] {
		case "-u":
		case "-L", "-S":
			i++
		default:
			args = append(args, os.Args[i])
		}
	}
	if log := os.Getenv("LITTY_FAKE_LOG"); log != "" {
		f, _ := os.OpenFile(log, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		fmt.Fprintln(f, strings.Join(args, " "))
		f.Close()
	}
	if os.Getenv("LITTY_FAKE_FAIL") != "" {
		fmt.Fprintln(os.Stderr, "no server running")
		os.Exit(1)
	}
	switch args[0] {
	case "display-message":
		fmt.Println(os.Getenv("LITTY_FAKE_SOCKET"))
	case "show-options":
		fmt.Println(os.Getenv("LITTY_FAKE_PAUSED"))
	}
	os.Exit(0)
}

const fakeSocket = "/tmp/tmux-1000/fake"

// env isolates one test: private litty folders, fake tmux first on PATH.
type env struct {
	t   *testing.T
	log string
}

func newEnv(t *testing.T) *env {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	if err := os.Symlink(exe, filepath.Join(bin, "tmux")); err != nil {
		t.Fatal(err)
	}
	e := &env{t: t, log: filepath.Join(t.TempDir(), "tmux.log")}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("LITTY_TEST_ROOT", t.TempDir())
	t.Setenv("LITTY_FAKE_TMUX", "1")
	t.Setenv("LITTY_FAKE_SOCKET", fakeSocket)
	t.Setenv("LITTY_FAKE_LOG", e.log)
	t.Setenv("LITTY_FAKE_PAUSED", "")
	t.Setenv("LITTY_FAKE_FAIL", "")
	return e
}

func (e *env) litty(args ...string) (code int, stdout, stderr string) {
	var o, er bytes.Buffer
	code = run(args, &o, &er)
	return code, o.String(), er.String()
}

// holdLock plays the daemon: it takes the lock of the fake socket and
// writes its PID into it. The returned func releases it.
func (e *env) holdLock() func() {
	e.t.Helper()
	f, err := os.OpenFile(config.LockPath(fakeSocket), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		e.t.Fatal(err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		e.t.Fatal(err)
	}
	f.Truncate(0)
	fmt.Fprint(f, os.Getpid())
	return func() { f.Close() }
}

func TestStatusOffWithoutLockOrWithFreeLock(t *testing.T) {
	e := newEnv(t)
	if code, out, _ := e.litty("status"); code != 0 || out != "litty:off\n" {
		t.Fatalf("no lock file: %d %q", code, out)
	}
	// a stale lock file nobody holds
	if err := os.WriteFile(config.LockPath(fakeSocket), []byte("12345"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, out, _ := e.litty("status"); code != 0 || out != "litty:off\n" {
		t.Fatalf("free lock: %d %q", code, out)
	}
	// the probe must not keep the lock
	release := e.holdLock()
	release()
}

func TestStatusWithHeldLock(t *testing.T) {
	e := newEnv(t)
	defer e.holdLock()()
	if code, out, _ := e.litty("status"); code != 0 || out != "litty:on\n" {
		t.Fatalf("on: %d %q", code, out)
	}
	t.Setenv("LITTY_FAKE_PAUSED", "1")
	if _, out, _ := e.litty("status"); out != "litty:paused\n" {
		t.Fatalf("paused: %q", out)
	}
	// no-utf8 shows when not paused
	t.Setenv("LITTY_FAKE_PAUSED", "")
	if err := os.WriteFile(filepath.Join(config.ServerRunDir(fakeSocket), "no-utf8"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, out, _ := e.litty("status"); out != "litty:no-utf8\n" {
		t.Fatalf("no-utf8: %q", out)
	}
}

func TestStatusOffWhenNoTmuxServer(t *testing.T) {
	e := newEnv(t)
	t.Setenv("LITTY_FAKE_FAIL", "1")
	if code, out, _ := e.litty("status"); code != 0 || out != "litty:off\n" {
		t.Fatalf("%d %q", code, out)
	}
	if code, out, _ := e.litty("reload"); code != 1 || out != "litty:off\n" {
		t.Fatalf("reload: %d %q", code, out)
	}
}

func TestReloadWithoutDaemonPrintsOffAndFails(t *testing.T) {
	e := newEnv(t)
	if code, out, _ := e.litty("reload"); code != 1 || out != "litty:off\n" {
		t.Fatalf("%d %q", code, out)
	}
}

// fakeDaemon answers SIGHUP by writing result (if not empty) to reload.result.
func fakeDaemon(t *testing.T, result string) {
	t.Helper()
	ch := make(chan os.Signal, 4)
	signal.Notify(ch, syscall.SIGHUP)
	t.Cleanup(func() { signal.Stop(ch) })
	go func() {
		for range ch {
			if result != "" {
				_ = os.WriteFile(filepath.Join(config.ServerRunDir(fakeSocket), "reload.result"), []byte(result), 0o600)
			}
		}
	}()
}

func TestReloadPrintsDaemonResult(t *testing.T) {
	e := newEnv(t)
	defer e.holdLock()()
	// A result left from an earlier reload must be deleted, not read.
	os.WriteFile(filepath.Join(config.ServerRunDir(fakeSocket), "reload.result"), []byte("stale errors"), 0o600)

	fakeDaemon(t, "ok")
	if code, out, _ := e.litty("reload"); code != 0 || strings.TrimSpace(out) != "ok" {
		t.Fatalf("ok: %d %q", code, out)
	}
}

func TestReloadExitsOneWhenDaemonReportsErrors(t *testing.T) {
	e := newEnv(t)
	defer e.holdLock()()
	fakeDaemon(t, "a.rules:3: unknown action\n")
	if code, out, _ := e.litty("reload"); code != 1 || !strings.Contains(out, "a.rules:3: unknown action") {
		t.Fatalf("%d %q", code, out)
	}
}

func TestReloadTimesOutWithoutResult(t *testing.T) {
	e := newEnv(t)
	defer e.holdLock()()
	old := reloadWait
	reloadWait = 300 * time.Millisecond
	t.Cleanup(func() { reloadWait = old })
	fakeDaemon(t, "") // receives SIGHUP, never answers
	start := time.Now()
	code, out, errs := e.litty("reload")
	if code != 1 || out != "" || !strings.Contains(errs, "no reload result") {
		t.Fatalf("%d %q %q", code, out, errs)
	}
	if time.Since(start) < 300*time.Millisecond {
		t.Fatal("did not wait")
	}
}

func TestReloadRefusesBadPid(t *testing.T) {
	e := newEnv(t)
	f, _ := os.OpenFile(config.LockPath(fakeSocket), os.O_RDWR|os.O_CREATE, 0o600)
	defer f.Close()
	syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	for _, pid := range []string{"", "x", "0", "1", "-5"} {
		f.Truncate(0)
		f.WriteAt([]byte(pid), 0)
		if code, _, errs := e.litty("reload"); code != 1 || !strings.Contains(errs, "pid") {
			t.Errorf("pid %q: %d %q", pid, code, errs)
		}
	}
}

func readLog(t *testing.T, p string) []string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		return nil
	}
	return strings.Split(strings.TrimSpace(string(b)), "\n")
}

func TestPauseAndResumeSetTheOptionAndPrintNothing(t *testing.T) {
	e := newEnv(t)
	for _, c := range []struct{ cmd, want string }{
		{"pause", "set-option -g @litty_paused 1"},
		{"resume", "set-option -gu @litty_paused"},
	} {
		os.Remove(e.log)
		if code, out, errs := e.litty(c.cmd); code != 0 || out != "" || errs != "" {
			t.Fatalf("%s: %d %q %q", c.cmd, code, out, errs)
		}
		if got := readLog(t, e.log); len(got) != 1 || got[0] != c.want {
			t.Fatalf("%s: tmux calls %q", c.cmd, got)
		}
	}
	t.Setenv("LITTY_FAKE_FAIL", "1")
	if code, _, errs := e.litty("pause"); code != 1 || errs == "" {
		t.Fatalf("failing tmux: %d %q", code, errs)
	}
}

func TestExitCodes(t *testing.T) {
	e := newEnv(t)
	t.Setenv("LITTY_CLIENT", "") // programs needs the client: exit 1
	for _, c := range []struct {
		args []string
		code int
	}{
		{nil, 2},
		{[]string{"nonsense"}, 2},
		{[]string{"status", "extra"}, 2},
		{[]string{"pause", "-x"}, 2},
		{[]string{"test"}, 2}, // usage: it takes <rules> <dir>
		{[]string{"programs"}, 1},
		{[]string{"daemon", "extra"}, 2},
		{[]string{"help"}, 0},
	} {
		code, _, _ := e.litty(c.args...)
		if code != c.code {
			t.Errorf("%q: exit %d want %d", c.args, code, c.code)
		}
	}
}

// --- litty test ---------------------------------------------------------------

const testCmdRules = `rule "approve" [program: claude, prompt_rows: 3] { has_keyword(["Do you want to proceed?"]) } -> answer(label="Yes")` + "\n"

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func runCLI(args ...string) (code int, out, errs string) {
	var o, e bytes.Buffer
	code = run(args, &o, &e)
	return code, o.String(), e.String()
}

func fixtureDir(t *testing.T, expectResult string) (rulesFile, dir string) {
	root := t.TempDir()
	rulesFile = filepath.Join(root, "t.rules")
	writeFile(t, rulesFile, testCmdRules)
	dir = filepath.Join(root, "fx")
	writeFile(t, filepath.Join(dir, "git.txt"), "Do you want to proceed?\n❯ 1. Yes\n  2. No\n")
	writeFile(t, filepath.Join(dir, "git.json"), `{"command":"claude","cwd":"/w/p","project":"/w/p","cursor_row":2,
	  "expect":{"rule":"approve","action":"answer","result":"`+expectResult+`"}}`)
	return rulesFile, dir
}

func TestTestPrintsOneLinePerFixtureAndExitsZeroWhenAllMatch(t *testing.T) {
	rulesFile, dir := fixtureDir(t, "sent")
	code, out, errs := runCLI("test", rulesFile, dir)
	if code != 0 || out != "git approve answer sent\n" {
		t.Fatalf("code %d out %q err %q", code, out, errs)
	}
}

func TestTestAcceptsARulesFolder(t *testing.T) {
	rulesFile, dir := fixtureDir(t, "sent")
	code, out, _ := runCLI("test", filepath.Dir(rulesFile), dir)
	if code != 0 || out != "git approve answer sent\n" {
		t.Fatalf("code %d out %q", code, out)
	}
}

func TestTestExitsOneWhenAResultDiffers(t *testing.T) {
	rulesFile, dir := fixtureDir(t, "refused:not_last")
	code, out, errs := runCLI("test", rulesFile, dir)
	if code != 1 || out != "git approve answer sent\n" || !strings.Contains(errs, "refused:not_last") {
		t.Fatalf("code %d out %q err %q", code, out, errs)
	}
}

func TestTestWithNoFixturesSkipsCleanly(t *testing.T) {
	rulesFile, _ := fixtureDir(t, "sent")
	code, out, errs := runCLI("test", rulesFile, filepath.Join(t.TempDir(), "none"))
	if code != 0 || out != "" || !strings.Contains(errs, "no fixtures") {
		t.Fatalf("code %d out %q err %q", code, out, errs)
	}
}

func TestTestUsageAndRuleErrors(t *testing.T) {
	if code, _, _ := runCLI("test", "only-one"); code != 2 {
		t.Fatalf("usage code %d", code)
	}
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "bad.rules"), "rule \"x\" { nope( } -> popup(text=\"a\")\n")
	if code, _, errs := runCLI("test", filepath.Join(root, "bad.rules"), root); code != 1 || errs == "" {
		t.Fatalf("bad rules: code %d err %q", code, errs)
	}
}

func TestInstallWritesSnippetAndPrintsEdits(t *testing.T) {
	e := newEnv(t)
	defer func(f func() (string, error)) { executable = f }(executable)
	executable = func() (string, error) { return "/opt/bin/litty", nil }
	code, out, errOut := e.litty("install")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	path := filepath.Join(config.ConfigDir(), "litty.tmux")
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "run-shell -b '/opt/bin/litty daemon >/dev/null 2>&1; true'") || strings.Contains(string(b), "@LITTY@") {
		t.Fatalf("snippet:\n%s", b)
	}
	if st, _ := os.Stat(path); st.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v", st.Mode().Perm())
	}
	if !strings.Contains(out, "#(/opt/bin/litty status) , %R") || !strings.Contains(out, "source-file -q ~/.config/litty/litty.tmux") {
		t.Fatalf("printed edits:\n%s", out)
	}
}

func TestInstallCopiesRulePacksAndNeverOverwritesAnEditedOne(t *testing.T) {
	e := newEnv(t)
	defer func(f func() (string, error)) { executable = f }(executable)
	executable = func() (string, error) { return "/opt/bin/litty", nil }
	edited := filepath.Join(config.RulesPath(), "codex.rules")
	if err := os.MkdirAll(config.RulesPath(), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(edited, []byte("# mine\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := e.litty("install")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	for _, name := range []string{"claude.rules", "agy.rules", "omp.rules"} {
		if b, err := os.ReadFile(filepath.Join(config.RulesPath(), name)); err != nil || !strings.Contains(string(b), "approval-waiting") {
			t.Errorf("%s not installed: %v", name, err)
		}
		if !strings.Contains(out, "installed "+name) {
			t.Errorf("output does not name %s:\n%s", name, out)
		}
	}
	if b, _ := os.ReadFile(edited); string(b) != "# mine\n" || !strings.Contains(out, "kept codex.rules") {
		t.Fatalf("edited pack: %q\n%s", b, out)
	}
}

func TestInstallRefusesBinaryPathWithSpace(t *testing.T) {
	e := newEnv(t)
	defer func(f func() (string, error)) { executable = f }(executable)
	executable = func() (string, error) { return "/opt/my bin/litty", nil }
	code, _, errOut := e.litty("install")
	if code != 1 || !strings.Contains(errOut, "my bin") {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if _, err := os.Stat(filepath.Join(config.ConfigDir(), "litty.tmux")); err == nil {
		t.Fatal("snippet written despite refusal")
	}
}

func TestInstallReplacesExistingSnippet(t *testing.T) {
	e := newEnv(t)
	defer func(f func() (string, error)) { executable = f }(executable)
	executable = func() (string, error) { return "/opt/bin/litty", nil }
	path := filepath.Join(config.ConfigDir(), "litty.tmux")
	if err := os.WriteFile(path, []byte("old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, errOut := e.litty("install"); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	b, _ := os.ReadFile(path)
	st, _ := os.Stat(path)
	if strings.Contains(string(b), "old") || st.Mode().Perm() != 0o600 {
		t.Fatalf("not replaced: %q mode %v", b, st.Mode().Perm())
	}
}

// The popup and window bodies always exit 0 and log, whatever is wrong.
func TestPopupBodiesExitZero(t *testing.T) {
	e := newEnv(t)
	for _, args := range [][]string{{"warn"}, {"warn", "--plain", "--req", "9"}, {"run-exec"}, {"run-exec", "--req", "9"}, {"run-exec", "--window", "9"}} {
		code, out, errs := e.litty(args...)
		if code != 0 || strings.Contains(errs, "not built") || out != "" {
			t.Errorf("%q: exit %d stdout %q stderr %q", args, code, out, errs)
		}
	}
}

// Every config getter must resolve under LITTY_TEST_ROOT, which TestMain sets,
// so no test can create folders in the real home.
func TestConfigGettersStayInTestRoot(t *testing.T) {
	root := os.Getenv("LITTY_TEST_ROOT")
	if root == "" {
		t.Fatal("LITTY_TEST_ROOT unset: config getters would use the real home")
	}
	for name, p := range map[string]string{
		"ConfigDir": config.ConfigDir(), "RulesDir": config.RulesDir(),
		"RunDir": config.RunDir(), "StateDir": config.StateDir(),
	} {
		if !strings.HasPrefix(p, root+string(filepath.Separator)) {
			t.Errorf("%s = %s, outside %s", name, p, root)
		}
	}
}

// --- daemon --------------------------------------------------------------------

func daemonLog(t *testing.T) string {
	t.Helper()
	b, _ := os.ReadFile(filepath.Join(config.StateDir(), "daemon.log"))
	return string(b)
}

// The path is placed unquoted in tmux command strings: refuse a bad one,
// log why, and print nothing.
func TestDaemonRefusesAnUnsafeBinaryPath(t *testing.T) {
	e := newEnv(t)
	old := executable
	executable = func() (string, error) { return "/opt/with space/litty", nil }
	defer func() { executable = old }()
	code, out, _ := e.litty("daemon")
	if code != 1 || out != "" {
		t.Fatalf("exit %d stdout %q, want 1 and nothing", code, out)
	}
	if !strings.Contains(daemonLog(t), "with space") {
		t.Errorf("daemon.log does not name the path: %q", daemonLog(t))
	}
}

func TestDaemonWithoutAServerExitsOne(t *testing.T) {
	e := newEnv(t)
	t.Setenv("LITTY_FAKE_FAIL", "1")
	if code, out, _ := e.litty("daemon"); code != 1 || out != "" {
		t.Fatalf("exit %d stdout %q, want 1 and nothing", code, out)
	}
	if !strings.Contains(daemonLog(t), "no tmux server") {
		t.Errorf("daemon.log = %q", daemonLog(t))
	}
}

// Another daemon holds the lock: exit 0 and leave the lock file alone.
func TestDaemonExitsZeroWhenAnotherHoldsTheLock(t *testing.T) {
	e := newEnv(t)
	defer e.holdLock()()
	start := time.Now()
	code, out, _ := e.litty("daemon")
	if code != 0 || out != "" {
		t.Fatalf("exit %d stdout %q, want 0 and nothing", code, out)
	}
	if time.Since(start) < 600*time.Millisecond {
		t.Errorf("returned after %v: the lock is retried 5 times, 200 ms apart", time.Since(start))
	}
	if b, _ := os.ReadFile(config.LockPath(fakeSocket)); strings.TrimSpace(string(b)) != fmt.Sprint(os.Getpid()) {
		t.Errorf("lock file = %q, want the holder's pid untouched", b)
	}
}

func TestTestAcceptsAGroupWritableRulesFile(t *testing.T) {
	rulesFile, dir := fixtureDir(t, "sent")
	if err := os.Chmod(rulesFile, 0o664); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{rulesFile, filepath.Dir(rulesFile)} {
		code, out, errs := runCLI("test", target, dir)
		if code != 0 || out != "git approve answer sent\n" {
			t.Fatalf("%s: code %d out %q err %q", target, code, out, errs)
		}
	}
}

func TestTestNoExpectPrintsResultsAndIgnoresTheExpectation(t *testing.T) {
	rulesFile, dir := fixtureDir(t, "refused:not_last")
	for _, args := range [][]string{{"test", "--no-expect", rulesFile, dir}, {"test", rulesFile, dir, "--no-expect"}} {
		code, out, errs := runCLI(args...)
		if code != 0 || out != "git approve answer sent\n" || errs != "" {
			t.Fatalf("%q: code %d out %q err %q", args, code, out, errs)
		}
	}
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "bad.rules"), "rule \"x\" { nope( } -> popup(text=\"a\")\n")
	if code, _, errs := runCLI("test", "--no-expect", filepath.Join(root, "bad.rules"), root); code != 1 || errs == "" {
		t.Fatalf("a rule that does not load: code %d err %q", code, errs)
	}
}
