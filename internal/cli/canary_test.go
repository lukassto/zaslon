package cli

import (
	"crypto/rand"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/app"
	"github.com/lukassto/zaslon/internal/canary"
	"github.com/lukassto/zaslon/internal/canary/osdisk"
	"github.com/lukassto/zaslon/internal/doctor"
)

// canaryHarness is a harness with a real decoy registry in the temporary state
// directory. The terminal answers with the given text.
func canaryHarness(t *testing.T, answer string) *harness {
	t.Helper()
	h := newHarness(t)
	h.env.Canary = canary.Deps{FS: osdisk.Disk{}, Now: time.Now, Rand: rand.Reader}
	h.env.Tty = func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader(answer)), nil }
	return h
}

// withTerminal gives the harness a terminal whose person confirms. --yes does
// not skip the terminal, see confirmWeakening.
func (h *harness) withTerminal() {
	h.env.Tty = func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader("y\n")), nil }
}

func (h *harness) plantYes(args ...string) int {
	h.withTerminal()
	return h.run(append([]string{"canary", "plant", "--yes", "--dir", filepath.Join(h.root, "project")}, args...)...)
}

func TestCanaryPlantListCheckRemove(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a POSIX host (slash paths, mode bits, GOOS linux)")
	}
	h := canaryHarness(t, "")
	if code := h.plantYes("--kind", "api-key"); code != ExitOK {
		t.Fatalf("plant: %d %s", code, h.errb)
	}
	planted := h.out.String()
	h.mustContain("plant", planted, "Planted the decoy cn_", "(api-key)", "canary:", "version control", "/.api_key")
	path := filepath.Join(h.root, "project", ".api_key")
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	value := strings.TrimSpace(string(body))
	h.mustNotContain("plant", planted+h.errb.String(), value)

	if code := h.run("canary", "list"); code != ExitOK {
		t.Fatalf("list: %d", code)
	}
	listed := h.out.String()
	h.mustContain("list", listed, "api-key", path, "canary:")
	h.mustNotContain("list", listed, value)
	id := strings.Fields(listed)[0]

	if code := h.run("canary", "check", path); code != ExitOK {
		t.Errorf("check of the decoy: %d", code)
	}
	h.mustContain("check", h.out.String(), id, "reference canary:")
	if code := h.run("canary", "check", "other.txt"); code != ExitFail {
		t.Errorf("check of another file: %d", code)
	}
	h.mustContain("check", h.out.String(), "is not a registered decoy")

	if code := h.run("canary", "remove", id, "--yes"); code != ExitOK {
		t.Fatalf("remove: %d %s", code, h.errb)
	}
	h.mustContain("remove", h.out.String(), "Removed the decoy "+id, "and its file")
	if _, err := os.Stat(path); err == nil {
		t.Error("the file is still there")
	}
	h.run("canary", "list")
	h.mustContain("list", h.out.String(), "No decoys are planted.")
}

func TestCanaryRemoveOutcomes(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		prepare func(path string)
		want    string
	}{
		"missing": {func(p string) { _ = os.Remove(p) }, "was already gone"},
		"changed": {func(p string) { _ = os.WriteFile(p, []byte("mine"), 0o600) }, "changed since it was planted"},
	} {
		t.Run(name, func(t *testing.T) {
			h := canaryHarness(t, "")
			h.plantYes("--kind", "api-key")
			tc.prepare(filepath.Join(h.root, "project", ".api_key"))
			h.run("canary", "list")
			id := strings.Fields(h.out.String())[0]
			h.withTerminal()
			if code := h.run("canary", "remove", id, "--yes"); code != ExitOK {
				t.Fatalf("remove: %d %s", code, h.errb)
			}
			h.mustContain("remove", h.out.String(), tc.want)
		})
	}
	h := canaryHarness(t, "")
	if code := h.run("canary", "remove", "cn_aaaaaaaaaa", "--yes"); code != ExitFail {
		t.Errorf("unknown id: %d", code)
	}
	if code := h.run("canary", "remove", "bad id", "--yes"); code != ExitFail {
		t.Errorf("malformed id: %d", code)
	}
}

func TestCanaryRefusesAgentSessions(t *testing.T) {
	t.Parallel()
	h := canaryHarness(t, "y")
	h.vars["CLAUDECODE"] = "1"
	for _, args := range [][]string{{"plant", "--yes"}, {"list"}, {"check", "x"}, {"remove", "cn_aaaaaaaaaa", "--yes"}} {
		if code := h.run(append([]string{"canary"}, args...)...); code != ExitFail {
			t.Errorf("%v: exit %d", args, code)
		}
		h.mustContain("stderr", h.errb.String(), "refuses to run in an agent session")
	}
	if entries, _ := os.ReadDir(filepath.Join(h.root, "project")); len(entries) != 0 {
		t.Errorf("an agent session planted something: %v", entries)
	}
}

func TestCanaryRefusesCredentialDirectories(t *testing.T) {
	t.Parallel()
	for _, dir := range []string{".aws", ".ssh", ".kube", ".docker", ".ssh/sub", ".AWS"} {
		t.Run(dir, func(t *testing.T) {
			h := canaryHarness(t, "")
			target := filepath.Join(h.root, "home", dir)
			if err := os.MkdirAll(target, 0o700); err != nil {
				t.Fatal(err)
			}
			if code := h.run("canary", "plant", "--yes", "--dir", target); code != ExitFail {
				t.Fatalf("exit %d", code)
			}
			h.mustContain("stderr", h.errb.String(), "credential directory")
			if entries, _ := os.ReadDir(target); len(entries) != 0 {
				t.Errorf("written into %s: %v", dir, entries)
			}
		})
	}
	h := canaryHarness(t, "")
	h.env.Platform.Home = ""
	if code := h.plantYes(); code != ExitFail {
		t.Errorf("unknown home: %d", code)
	}
	h.mustContain("stderr", h.errb.String(), "home directory is unknown")
}

func TestCanaryPlantConfirmation(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		answer string
		tty    bool
		code   int
		want   string
	}{
		"yes":       {"y\n", true, ExitOK, "Planted"},
		"long yes":  {"YES\n", true, ExitOK, "Planted"},
		"no":        {"n\n", true, ExitFail, "Aborted"},
		"empty":     {"", true, ExitFail, "Aborted"},
		"no tty":    {"", false, ExitFail, "no terminal to ask on"},
		"no answer": {"maybe\n", true, ExitFail, "Aborted"},
	} {
		t.Run(name, func(t *testing.T) {
			h := canaryHarness(t, tc.answer)
			if !tc.tty {
				h.env.Tty = nil
			}
			code := h.run("canary", "plant", "--kind", "api-key", "--dir", filepath.Join(h.root, "project"))
			if code != tc.code {
				t.Fatalf("exit %d, stderr %s", code, h.errb)
			}
			h.mustContain("output", h.out.String()+h.errb.String(), tc.want)
		})
	}
	h := canaryHarness(t, "")
	h.env.Tty = func() (io.ReadCloser, error) { return nil, errors.New("no terminal") }
	if code := h.run("canary", "plant", "--dir", filepath.Join(h.root, "project")); code != ExitFail {
		t.Errorf("a failing terminal: %d", code)
	}
	h.mustContain("stderr", h.errb.String(), "no terminal to ask on")
	if code := h.run("canary", "remove", "cn_aaaaaaaaaa"); code != ExitFail {
		t.Errorf("remove without answer: %d", code)
	}
}

func TestCanaryStdinCannotAnswer(t *testing.T) {
	t.Parallel()
	h := canaryHarness(t, "")
	h.env.Tty = nil
	h.stdin("y\n")
	if code := h.run("canary", "plant", "--dir", filepath.Join(h.root, "project")); code != ExitFail {
		t.Errorf("a piped yes must not confirm: %d", code)
	}
}

func TestCanaryUsageAndErrors(t *testing.T) {
	t.Parallel()
	h := canaryHarness(t, "")
	tests := []struct {
		args []string
		code int
	}{
		{[]string{"canary"}, ExitUsage},
		{[]string{"canary", "bogus"}, ExitUsage},
		{[]string{"canary", "-h"}, ExitOK},
		{[]string{"canary", "plant", "extra"}, ExitUsage},
		{[]string{"canary", "plant", "--bogus"}, ExitUsage},
		{[]string{"canary", "plant", "--yes", "--kind", "nope"}, ExitUsage},
		{[]string{"canary", "list", "extra"}, ExitUsage},
		{[]string{"canary", "check"}, ExitUsage},
		{[]string{"canary", "remove"}, ExitUsage},
		{[]string{"canary", "plant", "--yes", "--dir", filepath.Join(h.root, "missing")}, ExitFail},
		{[]string{"canary", "plant", "--yes", "--name", "../x", "--dir", filepath.Join(h.root, "project")}, ExitFail},
	}
	for _, tt := range tests {
		if code := h.run(tt.args...); code != tt.code {
			t.Errorf("%v: exit %d, want %d (%s)", tt.args, code, tt.code, h.errb)
		}
	}
	h.run("canary", "-h")
	h.mustContain("usage", h.out.String(), "zaslon canary plant", "never a value")
}

func TestCanaryWithoutRegistryInThisBinary(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	for _, args := range [][]string{{"plant", "--yes"}, {"list"}, {"check", "x"}, {"remove", "cn_aaaaaaaaaa", "--yes"}} {
		if code := h.run(append([]string{"canary"}, args...)...); code != ExitFail {
			t.Errorf("%v: %d", args, code)
		}
		h.mustContain("stderr", h.errb.String(), "no decoy registry")
	}
	if h.openCanaryForTest() != nil {
		t.Error("no registry, no adapter")
	}
}

func (h *harness) openCanaryForTest() *app.Canary {
	res, err := shared{Env: h.env}.resolve(nil)
	if err != nil {
		h.t.Fatal(err)
	}
	return shared{Env: h.env}.openCanary(res.Config)
}

func TestCanaryListShowsADamagedRegistry(t *testing.T) {
	t.Parallel()
	h := canaryHarness(t, "")
	h.plantYes("--kind", "api-key")
	records, _ := filepath.Glob(filepath.Join(h.root, "state", "canary", "*.json"))
	if len(records) != 1 {
		t.Fatalf("records = %v", records)
	}
	if err := os.WriteFile(records[0], []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code := h.run("canary", "list"); code != ExitFail {
		t.Errorf("list of a damaged registry: %d", code)
	}
	h.mustContain("stderr", h.errb.String(), "registry is damaged")
	h.run("canary", "check", filepath.Join(h.root, "project", ".api_key"))
	h.mustContain("stderr", h.errb.String(), "registry is damaged")
}

func TestHookGivesPolicyAndEvaluatorTheSameRegistry(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a POSIX host (slash paths, mode bits, GOOS linux)")
	}
	h := canaryHarness(t, "")
	var got EngineInput
	h.env.Engine = func(in EngineInput) (app.Judge, error) { got = in; return h.judge, nil }
	h.plantYes("--kind", "api-key")
	h.stdin(`{"hook_event_name":"PreToolUse","session_id":"s","cwd":"` + h.root + `","tool_name":"Bash","tool_input":{"command":"ls"}}`)
	if code := h.run("hook", "pre"); code != ExitOK {
		t.Fatalf("hook: %d %s", code, h.errb)
	}
	if got.Canary == nil {
		t.Fatal("the engine got no registry")
	}
	if _, ok := got.Canary.Check(filepath.Join(h.root, "project", ".api_key")); !ok {
		t.Error("the registry does not know the decoy")
	}
	h2 := newHarness(t)
	var got2 EngineInput
	h2.env.Engine = func(in EngineInput) (app.Judge, error) { got2 = in; return h2.judge, nil }
	h2.stdin(`{"hook_event_name":"PreToolUse","session_id":"s","cwd":"` + h2.root + `","tool_name":"Bash","tool_input":{"command":"ls"}}`)
	h2.run("hook", "pre")
	if got2.Canary != nil {
		t.Error("a binary without a registry must pass a nil interface")
	}
}

func TestDoctorCanaryCheck(t *testing.T) {
	t.Parallel()
	h := canaryHarness(t, "")
	res, err := shared{Env: h.env}.resolve(nil)
	if err != nil {
		t.Fatal(err)
	}
	d := doctorCmd{shared: shared{Env: h.env}}
	if got := d.canaryChecks(res.Config); len(got) != 0 {
		t.Fatalf("no registry, yet %d checks", len(got))
	}
	h.plantYes("--kind", "api-key")
	checks := d.canaryChecks(res.Config)
	if len(checks) != 1 || checks[0].ID != "zaslon.canary" {
		t.Fatalf("checks = %+v", checks)
	}
	if r := checks[0].Run(t.Context()); r.Status != doctor.OK || !strings.Contains(r.Detail, "1 decoy") {
		t.Errorf("healthy: %+v", r)
	}
	records, _ := filepath.Glob(filepath.Join(h.root, "state", "canary", "*.json"))
	if err := os.WriteFile(records[0], []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	r := checks[0].Run(t.Context())
	if r.Status != doctor.Warn || r.Fix == "" {
		t.Errorf("corrupt: %+v", r)
	}
	if got := d.canaryChecks(res.Config); len(got) != 1 {
		t.Error("a damaged registry still counts as a registry")
	}
	plain := doctorCmd{shared: shared{Env: newHarness(t).env}}
	if got := plain.canaryChecks(res.Config); got != nil {
		t.Error("no registry support, no check")
	}
}

func TestWithWarning(t *testing.T) {
	t.Parallel()
	answer := []byte(`{"hookSpecificOutput":{"hookEventName":"PostToolUse","updatedToolOutput":{"stdout":"x"}}}` + "\n")
	got := string(withWarning(answer, "careful"))
	for _, want := range []string{`"updatedToolOutput":{"stdout":"x"}`, `"additionalContext":"careful"`, `"systemMessage":"careful"`} {
		if !strings.Contains(got, want) {
			t.Errorf("lacks %s: %s", want, got)
		}
	}
	for _, bad := range []string{"not json", `{}`} {
		if string(withWarning([]byte(bad), "w")) != bad {
			t.Errorf("%q must stay unchanged", bad)
		}
	}
}

func TestWithin(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		dir, base string
		want      bool
	}{
		{"/h/.aws", "/h/.aws", true},
		{"/h/.aws/x", "/h/.aws", true},
		{"/h/.AWS/x", "/h/.aws", true},
		{"/h/.awsx", "/h/.aws", false},
		{"/h", "/h/.aws", false},
		{"/other", "/h/.aws", false},
	} {
		if got := within(tt.dir, tt.base); got != tt.want {
			t.Errorf("within(%s, %s) = %v", tt.dir, tt.base, got)
		}
	}
}
