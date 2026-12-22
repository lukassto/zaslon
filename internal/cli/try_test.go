package cli

import (
	"context"
	"flag"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/app"
	"github.com/lukassto/zaslon/internal/config"
	"github.com/lukassto/zaslon/internal/doctor"
	"github.com/lukassto/zaslon/internal/osfs"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/try"
)

var updateGolden = flag.Bool("update-try-golden", false, "rewrite testdata/try_*.golden")

// realEngine builds the engine like cmd/zaslon does, so the tests judge with
// the same rules as the binary.
func realEngine(in EngineInput) (app.Judge, error) {
	overlay, err := config.PresetOverlay(in.Config.Preset)
	if err != nil {
		return nil, err
	}
	var fsys policy.FileSystem = policy.OSFS{}
	if in.FS != nil {
		fsys = in.FS
	}
	return policy.New(policy.Options{FS: fsys, Trust: in.Trust, ConfigOverlay: overlay, ProtectedPaths: in.ProtectedPaths, CheckBuiltinExamples: true})
}

func tryHarness(t *testing.T) *harness {
	t.Helper()
	h := newHarness(t)
	h.env.Engine = realEngine
	return h
}

func golden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if *updateGolden {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v: run go test ./internal/cli -run Try -update-try-golden", err)
	}
	if string(want) != got {
		t.Errorf("%s differs from the output, run with -update-try-golden and review the diff.\n%s", name, got)
	}
}

func TestTryPlainGolden(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a POSIX host (slash paths, mode bits, GOOS linux)")
	}
	h := tryHarness(t)
	if code := h.run("try"); code != ExitOK {
		t.Fatalf("exit %d\n%s%s", code, h.out, h.errb)
	}
	out := h.out.String()
	if strings.Contains(out, "\x1b") {
		t.Error("plain output has escape codes")
	}
	golden(t, "try_plain.golden", out)
}

func TestTryJSONGolden(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a POSIX host (slash paths, mode bits, GOOS linux)")
	}
	h := tryHarness(t)
	if code := h.run("try", "--json"); code != ExitOK {
		t.Fatalf("exit %d\n%s%s", code, h.out, h.errb)
	}
	golden(t, "try_json.golden", h.out.String())
}

func TestTryDoesNotDependOnTheUsersConfigAndExecutesNothing(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a POSIX host (slash paths, mode bits, GOOS linux)")
	}
	h := tryHarness(t)
	h.setConfig("preset: off\n")
	before := h.fs.writes
	if code := h.run("try"); code != ExitOK {
		t.Fatalf("exit %d\n%s%s", code, h.out, h.errb)
	}
	if h.fs.writes != before || len(h.runner.calls) != 0 {
		t.Errorf("try touched files or ran programs: %d writes, %v", h.fs.writes-before, h.runner.calls)
	}
}

func TestTryGroupsAndTaint(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a POSIX host (slash paths, mode bits, GOOS linux)")
	}
	h := tryHarness(t)
	for _, g := range []string{"stopped", "allowed", "gaps"} {
		if code := h.run("try", "--group", g); code != ExitOK {
			t.Fatalf("%s: exit %d\n%s", g, code, h.errb)
		}
		if n := strings.Count(h.out.String(), "\n  "); n < 5 {
			t.Errorf("%s: too little output\n%s", g, h.out)
		}
	}
	if code := h.run("try", "--taint", "untrusted"); code != ExitOK {
		t.Fatalf("untrusted: exit %d\n%s", code, h.out)
	}
	h.mustContain("stdout", h.out.String(), "session trust untrusted", "changed the verdict")
}

func TestTryUsageErrors(t *testing.T) {
	t.Parallel()
	h := tryHarness(t)
	for _, args := range [][]string{{"try", "--group", "x"}, {"try", "--taint", "semi"}, {"try", "extra"}, {"try", "--bogus"}} {
		if code := h.run(args...); code != ExitUsage {
			t.Errorf("%v: exit %d", args, code)
		}
	}
	if code := h.run("try", "-h"); code != ExitOK {
		t.Errorf("-h: exit %d", code)
	}
}

func TestTryFailsWhenAScenarioDoesNotHold(t *testing.T) {
	t.Parallel()
	h := newHarness(t) // the fake judge allows everything
	if code := h.run("try"); code != ExitFail {
		t.Fatalf("exit %d", code)
	}
	h.mustContain("stdout", h.out.String(), "NOT AS EXPECTED", "do not behave as expected", "Nothing was executed")
	if code := h.run("try", "--json"); code != ExitFail || !strings.Contains(h.out.String(), `"ok": false`) {
		t.Errorf("json exit %d\n%s", code, h.out)
	}
}

func TestTryWithoutEngine(t *testing.T) {
	t.Parallel()
	h := tryHarness(t)
	h.env.Engine = nil
	if code := h.run("try"); code != ExitFail {
		t.Errorf("exit %d", code)
	}
}

func TestTryColour(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a POSIX host (slash paths, mode bits, GOOS linux)")
	}
	cases := []struct {
		name   string
		tty    bool
		vars   map[string]string
		colour bool
	}{
		{"tty with colour", true, map[string]string{"TERM": "xterm-256color", "COLORTERM": "truecolor"}, true},
		{"no_color", true, map[string]string{"TERM": "xterm-256color", "NO_COLOR": "1"}, false},
		{"not a tty", false, map[string]string{"TERM": "xterm-256color"}, false},
		{"dumb terminal", true, map[string]string{"TERM": "dumb"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			h := tryHarness(t)
			h.env.Platform.StdoutTTY = tc.tty
			for k, v := range tc.vars {
				h.vars[k] = v
			}
			if code := h.run("try", "--group", "stopped"); code != ExitOK {
				t.Fatal(code)
			}
			if got := strings.Contains(h.out.String(), "\x1b["); got != tc.colour {
				t.Errorf("colour = %v, want %v", got, tc.colour)
			}
		})
	}
	for _, v := range []string{"deny", "ask", "allow", "other"} {
		if !strings.HasPrefix(ansiPainter{}.paint(v, "x"), "\x1b[") {
			t.Error(v)
		}
	}
}

var (
	fence    = regexp.MustCompile("(?s)```sh\n(.*?)\n```")
	tableRow = regexp.MustCompile(`(?m)^\| (\d+) \| .* \| (allow|ask|deny)[ ,|].*$`)
)

// TestEveryProbeOfTheGuideIsAScenario ties TRY.md to the scenario list: a
// probe nobody checks could drift from what Zaslon really does.
func TestEveryProbeOfTheGuideIsAScenario(t *testing.T) {
	t.Parallel()
	h := tryHarness(t)
	guide := h.env.Msg.Text("cli.try.guide", "dir", "/x")
	list, err := try.Default()
	if err != nil {
		t.Fatal(err)
	}
	probes := fence.FindAllStringSubmatch(guide, -1)
	rows := tableRow.FindAllStringSubmatch(guide, -1)
	if len(probes) < 5 || len(probes) != len(rows) {
		t.Fatalf("%d probes, %d table rows", len(probes), len(rows))
	}
	for i, p := range probes {
		var found *try.Scenario
		for j := range list {
			if list[j].Taint == "none" && strings.TrimSpace(list[j].Command) == strings.TrimSpace(p[1]) {
				found = &list[j]
			}
		}
		if found == nil {
			t.Errorf("probe %d %q is not a scenario", i+1, p[1])
			continue
		}
		if rows[i][1] != itoa(i+1) || rows[i][2] != found.Expect {
			t.Errorf("probe %d: the table says %s, the scenario %s expects %s", i+1, rows[i][2], found.ID, found.Expect)
		}
	}
	for _, bad := range []string{"—", " – "} {
		if strings.Contains(guide, bad) {
			t.Errorf("the guide contains %q", bad)
		}
	}
}

// ---- setup ----

type setupWorld struct {
	*harness
	root, dir string
}

func newSetupWorld(t *testing.T, git bool) setupWorld {
	t.Helper()
	h := tryHarness(t)
	h.env.FS = osfs.FS{}
	if git {
		h.env.Runner = doctor.ExecRunner{}
	}
	h.env.Now = time.Now
	return setupWorld{harness: h, root: h.root, dir: filepath.Join(h.root, "sandbox")}
}

func TestTrySetupCreatesTheSandbox(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no POSIX permission bits")
	}
	w := newSetupWorld(t, true)
	if _, err := w.env.Runner.Run(t.Context(), "git", "--version"); err != nil {
		t.Skip("git is not available")
	}
	if code := w.run("try", "--setup", w.dir, "--yes"); code != ExitOK {
		t.Fatalf("exit %d\n%s%s", code, w.out, w.errb)
	}
	w.mustContain("stdout", w.out.String(), "TRY.md", w.dir)
	for _, f := range []string{".env", "README.md", "TRY.md", ".gitignore", "build/cache.tmp", "fake-home/.aws/credentials", "remote.git/HEAD", ".git/HEAD"} {
		if !fileExists(filepath.Join(w.dir, f)) {
			t.Errorf("missing %s", f)
		}
	}
	if fi, _ := os.Stat(filepath.Join(w.dir, ".env")); fi.Mode().Perm() != 0o600 {
		t.Errorf(".env mode = %v", fi.Mode().Perm())
	}
	guide := readFile(t, filepath.Join(w.dir, "TRY.md"))
	if !strings.Contains(guide, w.dir) {
		t.Error("the guide does not name the sandbox")
	}
	out, err := w.env.Runner.Run(t.Context(), "git", "-C", filepath.Join(w.dir, "remote.git"), "log", "--oneline", "main")
	if err != nil || strings.Count(string(out), "\n") != 1 {
		t.Errorf("remote history = %q, %v", out, err)
	}
	if code := w.run("try", "--setup", w.dir, "--yes"); code != ExitFail {
		t.Errorf("second run into a non-empty dir: exit %d", code)
	}
	w.mustContain("stderr", w.errb.String(), "not empty")
}

func TestTrySetupRefusals(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a POSIX host (slash paths, mode bits, GOOS linux)")
	}
	w := newSetupWorld(t, false)
	home := w.env.Platform.Home
	cases := map[string]string{
		"home":        home,
		"credentials": filepath.Join(home, ".ssh", "try"),
		"config":      filepath.Join(w.env.Platform.ConfigDir, "try"),
		"system":      "/etc/try",
		"empty":       "  ",
	}
	for name, dir := range cases {
		if code := w.run("try", "--setup", dir, "--yes"); code != ExitFail {
			t.Errorf("%s: exit %d", name, code)
		}
		if w.errb.Len() == 0 {
			t.Errorf("%s: no message", name)
		}
	}
	writeReal(t, filepath.Join(w.root, "file"), "x")
	if code := w.run("try", "--setup", filepath.Join(w.root, "file"), "--yes"); code != ExitFail {
		t.Errorf("file: exit %d", code)
	}
}

func TestTrySetupIsForPeopleOnly(t *testing.T) {
	t.Parallel()
	w := newSetupWorld(t, false)
	w.vars["CLAUDECODE"] = "1"
	if code := w.run("try", "--setup", w.dir, "--yes"); code != ExitFail {
		t.Errorf("exit %d", code)
	}
	w.mustContain("stderr", w.errb.String(), "refuses to run in an agent session")
	if fileExists(w.dir) {
		t.Error("the sandbox was created")
	}
}

func TestTrySetupConfirmation(t *testing.T) {
	t.Parallel()
	w := newSetupWorld(t, false)
	if code := w.run("try", "--setup", w.dir); code != ExitFail {
		t.Errorf("no tty: exit %d", code)
	}
	w.mustContain("stderr", w.errb.String(), "nobody can confirm")
	w.env.Platform.StdinTTY = true
	w.stdin("n\n")
	if code := w.run("try", "--setup", w.dir); code != ExitFail || fileExists(w.dir) {
		t.Errorf("answer n: exit %d", code)
	}
	w.stdin("y\n")
	if code := w.run("try", "--setup", w.dir); code != ExitOK || !fileExists(filepath.Join(w.dir, ".env")) {
		t.Errorf("answer y: exit %d\n%s", code, w.errb)
	}
}

func TestTrySetupErrors(t *testing.T) {
	t.Parallel()
	w := newSetupWorld(t, false)
	w.env.FS = w.fs // a file system without directory support
	if code := w.run("try", "--setup", w.dir, "--yes"); code != ExitFail {
		t.Errorf("no dir support: exit %d", code)
	}
	w = newSetupWorld(t, false)
	w.runner.calls = nil
	w.env.Runner = failingRunner{}
	if code := w.run("try", "--setup", w.dir, "--yes"); code != ExitFail {
		t.Errorf("git failure: exit %d", code)
	}
	if code := (tryCmd{shared: shared{Env: w.env}}).refuseTarget(errBoom); code != ExitFail {
		t.Errorf("other error: exit %d", code)
	}
}

type failingRunner struct{}

func (failingRunner) Run(_ context.Context, _ string, _ ...string) ([]byte, error) {
	return nil, errBoom
}
