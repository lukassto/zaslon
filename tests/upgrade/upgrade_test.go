// Package upgrade proves that files written by earlier versions of Zaslon
// still work with this build. The testdata directory has one folder per past
// format version, filled from real output of the build that wrote that
// version (see the README of each folder).
package upgrade

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/config"
	"github.com/lukassto/zaslon/internal/migrate"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/testproc"
	"github.com/lukassto/zaslon/internal/trust"
)

const (
	configPath  = "/cfg/zaslon/config.yml"
	freshID     = "fresh-session"
	taintedID   = "s1"
	pastVersion = "v0"
	runLimit    = 30 * time.Second
)

// format is a versioned file format and the fixture each past version needs.
type format struct {
	name            string
	oldest, current int
	file            string
}

// formats lists every versioned file format. When a format raises its version,
// the folder of the old version must get a real file, otherwise
// TestEveryPastVersionHasAFixture fails.
func formats() []format {
	return []format{
		{"config", config.Format().Oldest, config.FormatVersion, "config.yml"},
		{"user policy", policy.FileFormat().Oldest, policy.FormatVersion, "policy.user.yml"},
		{"project policy", policy.FileFormat().Oldest, policy.FormatVersion, "policy.project.yml"},
		{"trust store", trust.FormatVersion, trust.FormatVersion, "state/trust.json"},
	}
}

func TestEveryPastVersionHasAFixture(t *testing.T) {
	for _, f := range formats() {
		for v := f.oldest; v < f.current; v++ {
			p := filepath.Join("testdata", fmt.Sprintf("v%d", v), f.file)
			if _, err := os.Stat(p); err != nil {
				t.Errorf("%s is at version %d and reads version %d, but %s is missing: %v", f.name, f.current, v, p, err)
			}
		}
	}
	for name, fm := range map[string]migrate.Format{"config": config.Format(), "policy": policy.FileFormat()} {
		if err := fm.Validate(); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	return readFrom(t, pastVersion, name)
}

func readFrom(t *testing.T, folder, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", folder, name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

type memFS map[string][]byte

func (m memFS) ReadFile(name string) ([]byte, error) {
	if d, ok := m[name]; ok {
		return d, nil
	}
	return nil, fs.ErrNotExist
}

func (m memFS) WriteFile(name string, data []byte, _ fs.FileMode) error {
	m[name] = data
	return nil
}

func resolve(t *testing.T, data []byte) config.Resolved {
	t.Helper()
	r, err := config.Resolve(config.Sources{FS: memFS{configPath: data}, Path: configPath})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func rows(r config.Resolved) string {
	var b strings.Builder
	for _, row := range r.Rows() {
		fmt.Fprintf(&b, "%s = %s  [%s]\n", row.Key, row.Value, row.Origin)
	}
	return b.String()
}

// The golden lists were printed by the build that wrote the fixtures.
func TestConfigV0LoadsToTheSameValuesAsTheOldBuild(t *testing.T) {
	for _, name := range []string{"config", "config_commented"} {
		t.Run(name, func(t *testing.T) {
			want := string(readFixture(t, name+".list.txt"))
			got := rows(resolve(t, readFixture(t, name+".yml")))
			if got != want {
				t.Errorf("effective config differs from the old build:\ngot:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}

func TestConfigMigrationKeepsEveryValueAndComment(t *testing.T) {
	for _, name := range []string{"config", "config_commented"} {
		t.Run(name, func(t *testing.T) {
			data := readFixture(t, name+".yml")
			migrated, rep, err := config.Format().UpgradeBytes(configPath, data)
			if err != nil || !rep.Changed() || rep.From != 0 || rep.To != config.FormatVersion {
				t.Fatalf("report %+v, err %v", rep, err)
			}
			before, after := resolve(t, data), resolve(t, migrated)
			if !reflect.DeepEqual(before.Config, after.Config) || !reflect.DeepEqual(before.Origins, after.Origins) {
				t.Errorf("migration changed the effective config:\n%s\n%s", rows(before), rows(after))
			}
			for _, line := range strings.Split(string(data), "\n") {
				if _, c, ok := strings.Cut(line, "#"); ok && !strings.Contains(string(migrated), strings.TrimSpace(c)) {
					t.Errorf("comment lost: %q", line)
				}
			}
			if !strings.Contains(string(migrated), "version: 1") {
				t.Error("no version stamp")
			}
		})
	}
}

func TestFixturePoliciesHaveTheirVersionAndNeedNoStep(t *testing.T) {
	for _, name := range []string{"policy.user.yml", "policy.project.yml"} {
		data := readFixture(t, name)
		out, rep, err := policy.FileFormat().UpgradeBytes(name, data)
		if err != nil || rep.Changed() || !bytes.Equal(out, data) {
			t.Errorf("%s: report %+v, err %v", name, rep, err)
		}
	}
	var pins struct {
		V     int               `json:"v"`
		Files map[string]string `json:"files"`
	}
	if err := json.Unmarshal(readFixture(t, "state/trust.json"), &pins); err != nil || pins.V != trust.FormatVersion {
		t.Errorf("trust fixture: %+v %v", pins, err)
	}
}

// world is a state directory, a project and the files of one run.
type world struct {
	t       *testing.T
	bin     string
	dir     string
	state   string
	project string
	config  string
	// userPolicyPath is the default place of the user policy file.
	userPolicyPath string
}

func newWorld(t *testing.T, bin string, cfg []byte) *world {
	t.Helper()
	return newWorldFrom(t, bin, pastVersion, cfg)
}

// newWorldFrom is newWorld for the files of any fixture folder: the state, the
// project policy and the user policy are read from it.
func newWorldFrom(t *testing.T, bin, folder string, cfg []byte) *world {
	t.Helper()
	w := &world{t: t, bin: bin, dir: t.TempDir()}
	// The hook reads no ZASLON_* variable, so the files lie where an
	// installation keeps them. The config directory is asked from the same
	// function the binary uses, with the same variables.
	t.Setenv("HOME", filepath.Join(w.dir, "home"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(w.dir, "xdg-config"))
	t.Setenv("APPDATA", filepath.Join(w.dir, "xdg-config")) // os.UserConfigDir reads %AppData% on Windows
	cfgDir, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	w.state = filepath.Join(w.dir, "xdg-state", "zaslon")
	w.project = filepath.Join(w.dir, "project")
	w.config = filepath.Join(cfgDir, "zaslon", "config.yml")
	w.userPolicyPath = filepath.Join(cfgDir, "zaslon", "policy.yml")
	for _, d := range []string{w.state, filepath.Dir(w.config), filepath.Join(w.project, ".zaslon"), filepath.Join(w.dir, "home")} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := os.ReadDir(filepath.Join("testdata", folder, "state"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		w.write(filepath.Join(w.state, e.Name()), readFrom(t, folder, "state/"+e.Name()))
	}
	w.write(filepath.Join(w.project, ".zaslon", "policy.yml"), readFrom(t, folder, "policy.project.yml"))
	w.write(w.userPolicy(), readFrom(t, folder, "policy.user.yml"))
	w.write(w.config, cfg)
	return w
}

func (w *world) userPolicy() string { return w.userPolicyPath }

func (w *world) write(path string, data []byte) {
	w.t.Helper()
	if err := os.WriteFile(path, data, 0o600); err != nil {
		w.t.Fatal(err)
	}
}

// run starts the binary with a clean environment: no agent variable and no
// setting of the machine that runs the test.
func (w *world) run(stdin string, args ...string) (stdout, stderr string, code int) {
	w.t.Helper()
	ctx, cancel := context.WithTimeout(w.t.Context(), runLimit)
	defer cancel()
	cmd := exec.CommandContext(ctx, w.bin, args...)
	testproc.Isolate(cmd)
	cmd.Env = []string{
		"PATH=" + os.Getenv("PATH"), "HOME=" + filepath.Join(w.dir, "home"),
		"XDG_CONFIG_HOME=" + filepath.Join(w.dir, "xdg-config"), "XDG_STATE_HOME=" + filepath.Join(w.dir, "xdg-state"),
		"USERPROFILE=" + filepath.Join(w.dir, "home"), "APPDATA=" + filepath.Join(w.dir, "xdg-config"), "LOCALAPPDATA=" + filepath.Join(w.dir, "xdg-state"), "SYSTEMROOT=" + os.Getenv("SYSTEMROOT"),
		"CLAUDE_PROJECT_DIR=" + w.project,
	}
	cmd.Stdin = strings.NewReader(stdin)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		var ee *exec.ExitError
		if !errors.As(err, &ee) {
			w.t.Fatal(err)
		}
		code = ee.ExitCode()
	}
	return out.String(), errb.String(), code
}

type answer struct{ verdict, rule string }

// pre asks the hook about one shell command and returns the verdict and rule.
func (w *world) pre(session, command string) (answer, string) {
	w.t.Helper()
	in, err := json.Marshal(map[string]any{
		"hook_event_name": "PreToolUse", "session_id": session, "cwd": "/work",
		"tool_name": "Bash", "tool_input": map[string]string{"command": command},
	})
	if err != nil {
		w.t.Fatal(err)
	}
	out, errText, _ := w.run(string(in), "hook", "pre")
	if strings.TrimSpace(out) == "" {
		return answer{"allow", ""}, errText
	}
	var resp struct {
		Out struct {
			Decision string `json:"permissionDecision"`
			Reason   string `json:"permissionDecisionReason"`
		} `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal([]byte(out), &resp); err != nil {
		w.t.Fatalf("hook output is not JSON: %q", out)
	}
	rule := ""
	if _, after, ok := strings.Cut(resp.Out.Reason, "["); ok {
		rule, _, _ = strings.Cut(after, "]")
	}
	return answer{resp.Out.Decision, rule}, errText
}

type expectation struct {
	Session string `json:"session"`
	Command string `json:"command"`
	Verdict string `json:"verdict"`
	Rule    string `json:"rule"`
}

func expectations(t *testing.T) []expectation {
	t.Helper()
	var list []expectation
	if err := json.Unmarshal(readFixture(t, "expected.json"), &list); err != nil || len(list) == 0 {
		t.Fatalf("expected.json: %v", err)
	}
	return list
}

func sessionID(label string) string {
	if label == "tainted" {
		return taintedID
	}
	return freshID
}

// The old build's verdicts are the reference. The same files must give the
// same verdicts as they are, and after the config was migrated.
func TestVerdictsOfAnOldInstallationAreUnchangedByTheUpgrade(t *testing.T) {
	bin := currentBinary(t)
	old := readFixture(t, "config.yml")
	migrated, _, err := config.Format().UpgradeBytes(configPath, old)
	if err != nil {
		t.Fatal(err)
	}
	for name, cfg := range map[string][]byte{"old config in memory": old, "migrated config": migrated} {
		t.Run(name, func(t *testing.T) {
			for _, e := range expectations(t) {
				w := newWorld(t, bin, cfg) // a fresh state per call: no run depends on another
				got, errText := w.pre(sessionID(e.Session), e.Command)
				if got != (answer{e.Verdict, e.Rule}) {
					t.Errorf("%s %q: got %+v, the old build said %s %s\nstderr: %s", e.Session, e.Command, got, e.Verdict, e.Rule, errText)
				}
			}
		})
	}
}

func TestTheHookDoesNotRewriteAnOldConfig(t *testing.T) {
	w := newWorld(t, currentBinary(t), readFixture(t, "config.yml"))
	w.pre(freshID, "ls")
	if got, _ := os.ReadFile(w.config); !bytes.Equal(got, readFixture(t, "config.yml")) {
		t.Errorf("the hook rewrote the config file:\n%s", got)
	}
}

func readLines(t *testing.T, path string) []string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimRight(string(b), "\n"), "\n")
}

// An audit log and a state directory of the old build keep working: the chain
// verifies before and after the new build appended to it.
func TestAuditLogOfTheOldFormatVerifiesAndGrows(t *testing.T) {
	w := newWorld(t, currentBinary(t), readFixture(t, "config.yml"))
	before := readLines(t, filepath.Join(w.state, "audit.jsonl"))
	out, _, code := w.run("", "audit", "verify")
	if code != 0 || !strings.Contains(out, "entries: 7") || !strings.Contains(out, "status: ok") {
		t.Fatalf("the old chain does not verify (%d):\n%s", code, out)
	}
	if got, _ := w.pre(freshID, "make test"); got.verdict != "allow" {
		t.Fatalf("verdict %+v", got)
	}
	if got, _ := w.pre(taintedID, "make deploy"); got.verdict != "ask" {
		t.Fatalf("verdict %+v", got)
	}
	after := readLines(t, filepath.Join(w.state, "audit.jsonl"))
	if len(after) != len(before)+2 || !reflect.DeepEqual(after[:len(before)], before) {
		t.Fatalf("the old lines were changed or the new ones were not appended: %d -> %d", len(before), len(after))
	}
	out, _, code = w.run("", "audit", "verify")
	if code != 0 || !strings.Contains(out, "entries: 9") || !strings.Contains(out, "status: ok") {
		t.Fatalf("the grown chain does not verify (%d):\n%s", code, out)
	}
}

func TestEveryOldAuditLineDeclaresItsVersion(t *testing.T) {
	for i, line := range readLines(t, filepath.Join("testdata", pastVersion, "state", "audit.jsonl")) {
		var e struct {
			V int `json:"v"`
		}
		if err := json.Unmarshal([]byte(line), &e); err != nil || e.V != 1 {
			t.Errorf("line %d: %v %+v", i+1, err, e)
		}
	}
}

// Formats of the future are refused, never guessed at: the hook asks, and the
// message names the file, its version and what this build reads.
func TestNewerFormatsFailClosed(t *testing.T) {
	bin := currentBinary(t)
	t.Run("config", func(t *testing.T) {
		w := newWorld(t, bin, []byte("version: 2\npreset: strict\n"))
		got, errText := w.pre(freshID, "ls")
		mustAsk(t, got, errText, w.config, "version 2", "up to version 1")
	})
	t.Run("user policy", func(t *testing.T) {
		w := newWorld(t, bin, readFixture(t, "config.yml"))
		newer := strings.Replace(string(readFixture(t, "policy.user.yml")), "version: 1", "version: 2", 1)
		w.write(w.userPolicy(), []byte(newer))
		got, errText := w.pre(freshID, "ls")
		mustAsk(t, got, errText, "policy.yml", "version 2", "up to version 1")
	})
	t.Run("trust store", func(t *testing.T) {
		w := newWorld(t, bin, readFixture(t, "config.yml"))
		w.write(filepath.Join(w.state, "trust.json"), []byte(`{"v":2,"files":{}}`))
		// the project policy is no longer pinned, so its rule must not apply
		if got, _ := w.pre(freshID, "make deploy"); got.rule == "project.no-make-deploy" {
			t.Errorf("a trust store of an unknown format pinned a project policy: %+v", got)
		}
	})
	t.Run("audit entry", func(t *testing.T) {
		w := newWorld(t, bin, readFixture(t, "config.yml"))
		path := filepath.Join(w.state, "audit.jsonl")
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		w.write(path, bytes.Replace(b, []byte(`"v":1`), []byte(`"v":2`), 1))
		out, _, code := w.run("", "audit", "verify")
		if code == 0 || !strings.Contains(out, "newer than the version 1 this build reads") {
			t.Errorf("verify (%d):\n%s", code, out)
		}
	})
}

func mustAsk(t *testing.T, got answer, errText string, want ...string) {
	t.Helper()
	if got.verdict != "ask" {
		t.Errorf("answer %+v, want ask", got)
	}
	for _, w := range want {
		if !strings.Contains(errText, w) {
			t.Errorf("stderr lacks %q:\n%s", w, errText)
		}
	}
}
