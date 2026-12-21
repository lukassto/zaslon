package cli

import (
	"errors"
	"io"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/config"
	"github.com/lukassto/zaslon/internal/migrate"
	"github.com/lukassto/zaslon/internal/notices"
	"github.com/lukassto/zaslon/internal/update"
)

const v0Config = "# mine\npreset: strict\nhook:\n  timeout: 3s\n"

// answerTTY makes the controlling terminal answer with text.
func answerTTY(h *harness, text string) {
	h.env.Tty = func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader(text)), nil }
}

func TestMigrateCheckReportsAndWritesNothing(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a POSIX host (slash paths, mode bits, GOOS linux)")
	}
	h := newHarness(t)
	h.setConfig(v0Config)
	if code := h.run("migrate", "--check"); code != ExitFail {
		t.Fatalf("code = %d", code)
	}
	h.mustContain("out", h.out.String(), "format version 0", "writes 1")
	h.mustContain("err", h.errb.String(), "1 file(s) need the upgrade")
	if string(h.fs.files[h.configFile()]) != v0Config || h.fs.writes != 0 {
		t.Error("--check wrote a file")
	}
}

func TestMigrateDryRunShowsADiff(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a POSIX host (slash paths, mode bits, GOOS linux)")
	}
	h := newHarness(t)
	h.setConfig(v0Config)
	if code := h.run("migrate", "--dry-run"); code != ExitOK {
		t.Fatalf("code = %d: %s", code, h.errb)
	}
	h.mustContain("out", h.out.String(), "+version: 1", "--- ", "(migrated)", "Dry run, nothing was written")
	if string(h.fs.files[h.configFile()]) != v0Config || h.fs.writes != 0 {
		t.Error("--dry-run wrote a file")
	}
}

func TestMigrateWritesBackupAndMigratedFile(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a POSIX host (slash paths, mode bits, GOOS linux)")
	}
	h := newHarness(t)
	h.setConfig(v0Config)
	answerTTY(h, "y\n")
	if code := h.run("migrate"); code != ExitOK {
		t.Fatalf("code = %d: %s", code, h.errb)
	}
	backup := h.configFile() + ".bak-20261201T120000Z"
	if string(h.fs.files[backup]) != v0Config {
		t.Errorf("backup = %q", h.fs.files[backup])
	}
	got := string(h.fs.files[h.configFile()])
	if !strings.Contains(got, "version: 1") || !strings.Contains(got, "# mine") {
		t.Errorf("file = %q", got)
	}
	if err := config.CheckFile(h.configFile(), []byte(got)); err != nil {
		t.Errorf("the migrated file does not load: %v", err)
	}
	h.mustContain("out", h.out.String(), "Backup of the old file", "now has format version 1")
	// the second run has nothing to do
	if code := h.run("migrate"); code != ExitOK || !strings.Contains(h.out.String(), "nothing to do") {
		t.Errorf("second run: %d\n%s", code, h.out)
	}
}

func TestMigrateNeedsAPersonOnTheTerminal(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a POSIX host (slash paths, mode bits, GOOS linux)")
	}
	cases := map[string]func(h *harness){
		"declined":   func(h *harness) { answerTTY(h, "n\n") },
		"no answer":  func(h *harness) { answerTTY(h, "") },
		"no tty":     func(h *harness) { h.env.Tty = nil },
		"tty fails":  func(h *harness) { h.env.Tty = func() (io.ReadCloser, error) { return nil, errBoom } },
		"stdin only": func(h *harness) { h.env.Tty = nil; h.stdin("y\n") },
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := newHarness(t)
			h.setConfig(v0Config)
			setup(h)
			if code := h.run("migrate"); code != ExitFail {
				t.Fatalf("code = %d", code)
			}
			if string(h.fs.files[h.configFile()]) != v0Config || h.fs.writes != 0 {
				t.Error("a file was written without a confirmation")
			}
		})
	}
}

func TestMigrateRefusesInAnAgentSession(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.setConfig(v0Config)
	answerTTY(h, "y\n")
	h.vars["CLAUDECODE"] = "1"
	for _, args := range [][]string{{"migrate"}, {"migrate", "--check"}, {"migrate", "--dry-run"}} {
		if code := h.run(args...); code != ExitFail {
			t.Errorf("%v: code = %d", args, code)
		}
		h.mustContain("err", h.errb.String(), "CLAUDECODE")
	}
	if h.fs.writes != 0 {
		t.Error("an agent session wrote a file")
	}
}

func TestMigrateRefusesANewerFileAndNamesIt(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a POSIX host (slash paths, mode bits, GOOS linux)")
	}
	h := newHarness(t)
	h.setConfig("version: 7\npreset: strict\n")
	answerTTY(h, "y\n")
	if code := h.run("migrate"); code != ExitFail {
		t.Fatalf("code = %d", code)
	}
	h.mustContain("err", h.errb.String(), h.configFile(), "version 7", "reads up to version 1")
	if h.fs.writes != 0 {
		t.Error("a newer file was rewritten")
	}
}

func TestMigrateLeavesAnInvalidFileAlone(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a POSIX host (slash paths, mode bits, GOOS linux)")
	}
	h := newHarness(t)
	h.setConfig("preset: nope\n")
	answerTTY(h, "y\n")
	if code := h.run("migrate"); code != ExitFail {
		t.Fatalf("code = %d", code)
	}
	h.mustContain("err", h.errb.String(), "preset")
	if h.fs.writes != 0 {
		t.Error("an invalid file was rewritten")
	}
}

func TestMigrateCurrentAndMissingFiles(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a POSIX host (slash paths, mode bits, GOOS linux)")
	}
	h := newHarness(t)
	if code := h.run("migrate"); code != ExitOK {
		t.Fatalf("no files: %d", code)
	}
	h.mustContain("out", h.out.String(), "does not exist")
	h.setConfig("version: 1\n")
	h.fs.files[h.env.Platform.ConfigDir+"/zaslon/policy.yml"] = []byte("version: 1\nrules: []\n")
	if code := h.run("migrate", "--check"); code != ExitOK {
		t.Fatalf("current files: %d\n%s", code, h.errb)
	}
	h.mustContain("out", h.out.String(), "format version 1, nothing to do")
}

func TestMigrateReportsABrokenPolicyFile(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a POSIX host (slash paths, mode bits, GOOS linux)")
	}
	h := newHarness(t)
	h.fs.files[h.env.Platform.ConfigDir+"/zaslon/policy.yml"] = []byte("rules: []\n")
	if code := h.run("migrate", "--check"); code != ExitFail {
		t.Fatalf("code = %d", code)
	}
	h.mustContain("err", h.errb.String(), "user policy", "policy.yml")
}

func TestMigrateUsageAndWriteFailures(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a POSIX host (slash paths, mode bits, GOOS linux)")
	}
	h := newHarness(t)
	if code := h.run("migrate", "extra"); code != ExitUsage {
		t.Errorf("stray argument: %d", code)
	}
	if code := h.run("migrate", "-h"); code != ExitOK {
		t.Errorf("help: %d", code)
	}
	h.setConfig(v0Config)
	answerTTY(h, "yes\n")
	h.fs.werr = errBoom
	if code := h.run("migrate"); code != ExitFail {
		t.Errorf("write failure: %d", code)
	}
	h.fs.werr = nil
	h.fs.files = map[string][]byte{}
	h.setConfig(v0Config)
	h.env.Platform.Cwd = ""
	if got := (migrateCmd{shared: shared{Env: h.env}}).targets(config.Config{}); len(got) != 2 {
		t.Errorf("targets without a project dir: %d", len(got))
	}
}

func TestMigrateWarnsThatAProjectPolicyNeedsANewPin(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	answerTTY(h, "y\n")
	c := migrateCmd{shared: shared{Env: h.env}}
	it := migrateItem{
		migrateTarget: migrateTarget{name: "project policy", path: "/p/.zaslon/policy.yml", pinned: true},
		old:           []byte("a"), out: []byte("b"), rep: migrate.Report{From: 1, To: 2},
	}
	if err := c.rewrite(it); err != nil {
		t.Fatal(err)
	}
	h.mustContain("out", h.out.String(), "zaslon trust /p/.zaslon/policy.yml")
}

func TestNewerConfigFailsTheHookClosed(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a POSIX host (slash paths, mode bits, GOOS linux)")
	}
	h := newHarness(t)
	h.setConfig("version: 9\n")
	h.stdin(`{"hook_event_name":"PreToolUse","session_id":"s","tool_name":"Bash","tool_input":{"command":"ls"}}`)
	h.run("hook", "pre")
	h.mustContain("out", h.out.String(), `"permissionDecision":"ask"`)
	h.mustContain("err", h.errb.String(), h.configFile(), "version 9", "reads up to version 1")
	if h.engines != 0 {
		t.Error("the engine was built from a config of an unknown format")
	}
}

func TestV0ConfigWorksInTheHookAndIsNotRewritten(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	delete(h.vars, "ZASLON_STATE_DIR") // the harness would merge it into the file under test
	h.setConfig(v0Config)
	h.stdin(`{"hook_event_name":"PreToolUse","session_id":"s","tool_name":"Bash","tool_input":{"command":"ls"}}`)
	h.run("hook", "pre")
	if h.engines != 1 || h.fs.writes != 0 || string(h.fs.files[h.configFile()]) != v0Config {
		t.Errorf("engines %d writes %d", h.engines, h.fs.writes)
	}
}

func TestConfigSetStampsAnOldFile(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a POSIX host (slash paths, mode bits, GOOS linux)")
	}
	h := newHarness(t)
	h.setConfig(v0Config)
	if code := h.run("config", "set", "notify.bell", "true"); code != ExitOK {
		t.Fatalf("code = %d: %s", code, h.errb)
	}
	if got := string(h.fs.files[h.configFile()]); !strings.Contains(got, "version: 1") || !strings.Contains(got, "bell: true") {
		t.Errorf("file = %q", got)
	}
	h.setConfig("version: 4\n")
	if code := h.run("config", "set", "notify.bell", "true"); code != ExitFail {
		t.Fatalf("a newer file was edited: %d", code)
	}
}

func TestLicensesPrintsTheEmbeddedNotices(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	if code := h.run("licenses"); code != ExitOK || h.out.String() != notices.Text() {
		t.Fatalf("code %d, %d bytes", code, h.out.Len())
	}
	if code := h.run("licenses", "-h"); code != ExitOK || !strings.Contains(h.out.String(), "usage: zaslon licenses") {
		t.Errorf("help: %d", code)
	}
	if code := h.run("licenses", "x"); code != ExitUsage {
		t.Errorf("stray argument: %d", code)
	}
	h.env.Out = errWriter{}
	if code := Run(t.Context(), h.env, []string{"licenses"}); code != ExitFail {
		t.Errorf("write failure: %d", code)
	}
}

func TestUpdateIsWiredAndPassesFlagsThrough(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	if code := h.run("update", "--help"); code != ExitOK || !strings.Contains(h.out.String(), "--skip-attestation") {
		t.Fatalf("help: %d\n%s", code, h.out)
	}
	if code := h.run("update", "--bogus"); code != ExitUsage {
		t.Errorf("a bad flag is a usage error: %d\n%s", code, h.errb)
	}
	if code := h.run("update", "stray"); code != ExitUsage {
		t.Errorf("a stray argument is a usage error: %d", code)
	}
}

func TestUpdateRefusesInAnAgentSession(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.vars["CLAUDECODE"] = "1"
	if code := h.run("update", "--check"); code != ExitFail {
		t.Fatalf("code = %d", code)
	}
	h.mustContain("err", h.errb.String(), "CLAUDECODE")
}

func TestUpdateNeedsToKnowItsBinary(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.env.Platform.Binary = ""
	if code := h.run("update", "--check"); code != ExitFail {
		t.Fatalf("code = %d", code)
	}
	h.mustContain("err", h.errb.String(), "where the running binary is")
}

func TestUpdateSettingsMapOnlyWhatAPersonSet(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a POSIX host (slash paths, mode bits, GOOS linux)")
	}
	h := newHarness(t)
	c := updateCmd{shared: shared{Env: h.env}}
	base, err := update.DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	res := func(yaml string) config.Resolved {
		h.setConfig(yaml)
		r, err := c.resolve(nil)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	got, err := c.applySettings(base, res(""))
	if err != nil || got.Repository != base.Repository || got.Timeouts.Request != base.Timeouts.Request {
		t.Fatalf("defaults changed the update config: %+v %v", got.Repository, err)
	}
	got, err = c.applySettings(base, res("update:\n  url: https://api.github.com/repos/acme/tool/releases/latest\n  timeout: 9s\n"))
	if err != nil || got.Repository != "acme/tool" || got.APIBaseURL != "https://api.github.com" || got.Timeouts.Request.Seconds() != 9 {
		t.Fatalf("settings not mapped: %+v %v", got, err)
	}
	if _, err := c.applySettings(base, res("update:\n  url: https://api.github.com/somewhere/else\n")); err == nil {
		t.Error("an url that is not a latest-release address was accepted")
	}
}

func TestUpdateFailureNeverReportsSuccess(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	c := updateCmd{shared: shared{Env: h.env}}
	if code := c.updateFailure(errors.New("x")); code != ExitFail {
		t.Errorf("code = %d", code)
	}
}

func TestMigrateLooksAtPolicyDirectoriesAndParentPolicies(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a POSIX host (slash paths, mode bits, GOOS linux)")
	}
	h := newHarness(t)
	home := h.env.Platform.Home
	dir := filepath.Join(h.root, "rules.d")
	project := filepath.Join(h.root, "project", "repo")
	h.setConfig("version: 1\npolicy:\n  dirs: [" + dir + "]\n  ancestors: true\n  ancestor_ceiling: " + filepath.Join(h.root, "project") + "\n")
	h.env.Platform.Cwd = project
	cur := []byte("version: 1\nrules: []\n")
	h.fs.files[filepath.Join(dir, "a.yml")] = cur
	h.fs.files[filepath.Join(dir, "b.txt")] = cur
	h.fs.files[filepath.Join(h.root, "project", ".zaslon", "policy.yml")] = cur
	h.fs.files[filepath.Join(home, ".zaslon", "policy.yml")] = cur // above the ceiling
	if code := h.run("migrate", "--check"); code != ExitOK {
		t.Fatalf("code = %d: %s", code, h.errb)
	}
	out := h.out.String()
	h.mustContain("out", out, filepath.Join(dir, "a.yml"), filepath.Join(h.root, "project", ".zaslon", "policy.yml"))
	if strings.Contains(out, "b.txt") || strings.Contains(out, filepath.Join(home, ".zaslon")) {
		t.Errorf("a file outside the lookup was listed: %s", out)
	}
}
