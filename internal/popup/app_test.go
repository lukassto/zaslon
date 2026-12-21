//go:build !windows

// The popup runs on macOS. Its runtime tests need a POSIX host (/bin/sh, flock,
// executable scripts); on Windows the popup refuses to run, see store/sys_other.go.

package popup

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/popup/present"
	"github.com/lukassto/zaslon/internal/popup/proc"
	"github.com/lukassto/zaslon/internal/popup/sound"
	"github.com/lukassto/zaslon/internal/popup/window"
)

type fakeRunner struct {
	calls  []present.Request
	result window.Result
	waits  []int
}

func (f *fakeRunner) Ask(req present.Request, wait int) window.Result {
	f.calls = append(f.calls, req)
	f.waits = append(f.waits, wait)
	return f.result
}

func answer(kind string, minutes int) window.Result {
	zero := 0
	a := &window.Answer{Kind: kind}
	if minutes > 0 {
		a.Minutes = &minutes
	}
	return window.Result{Answer: a, Reason: window.ReasonAnswered, ButtonIndex: &zero, ExitCode: &zero}
}

type rig struct {
	t       *testing.T
	env     Env
	runner  *fakeRunner
	out     *bytes.Buffer
	errs    *bytes.Buffer
	project string
	clock   *time.Time
}

func newRig(t *testing.T) *rig {
	t.Helper()
	root, _ := filepath.EvalSymlinks(t.TempDir())
	project := filepath.Join(root, "demo")
	if err := os.MkdirAll(filepath.Join(project, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	r := &rig{t: t, runner: &fakeRunner{result: answer("allow_once", 0)}, out: &bytes.Buffer{}, errs: &bytes.Buffer{}, project: project, clock: &now}
	r.env = Env{
		Getenv: func(k string) string { return map[string]string{"TERM_PROGRAM": "vscode", "PATH": "/bin"}[k] },
		Now:    func() time.Time { return *r.clock }, Home: root, StateDir: filepath.Join(root, "state"),
		Stdout: r.out, Stderr: r.errs, Runner: r.runner,
		Process: func([]string, time.Duration) (proc.Result, error) { return proc.Result{}, nil },
	}
	return r
}

func (r *rig) hook(tool, input string) string {
	r.t.Helper()
	return r.hookRaw(`{"hook_event_name":"PermissionRequest","session_id":"s-1","cwd":` + jsonString(r.project) + `,"tool_name":"` + tool + `","tool_input":` + input + `}`)
}

func jsonString(s string) string { b, _ := json.Marshal(s); return string(b) }

func (r *rig) hookRaw(raw string) string {
	r.t.Helper()
	r.out.Reset()
	r.errs.Reset()
	r.env.Stdin = strings.NewReader(raw)
	app, err := New(r.env)
	if err != nil {
		r.t.Fatal(err)
	}
	if code := app.Run([]string{"hook"}); code != ExitOK {
		r.t.Fatalf("exit code %d, the hook must always exit 0", code)
	}
	return strings.TrimSpace(r.out.String())
}

func (r *rig) lastRun() map[string]any {
	r.t.Helper()
	rec, ok := readRun(r.env.StateDir)
	if !ok {
		r.t.Fatal("no last-run.json")
	}
	return rec
}

func readRun(dir string) (map[string]any, bool) {
	raw, err := os.ReadFile(filepath.Join(dir, "last-run.json"))
	if err != nil {
		return nil, false
	}
	var out map[string]any
	return out, json.Unmarshal(raw, &out) == nil
}

func behavior(t *testing.T, out string) (string, string) {
	t.Helper()
	var doc struct {
		Out struct {
			Name     string `json:"hookEventName"`
			Decision struct {
				Behavior, Message string
			} `json:"decision"`
		} `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil || doc.Out.Name != "PermissionRequest" {
		t.Fatalf("output %q: %v", out, err)
	}
	return doc.Out.Decision.Behavior, doc.Out.Decision.Message
}

func TestAllowOnceAndDeny(t *testing.T) {
	r := newRig(t)
	out := r.hook("Bash", `{"command":"git push origin main"}`)
	if b, _ := behavior(t, out); b != "allow" {
		t.Errorf("behavior %s", b)
	}
	if rec := r.lastRun(); rec["reason"] != "answered" || rec["button_index"] != 0.0 {
		t.Errorf("last run = %v", rec)
	}
	if len(r.runner.calls) != 1 || r.runner.waits[0] != 300 {
		t.Errorf("calls %d waits %v", len(r.runner.calls), r.runner.waits)
	}
	req := r.runner.calls[0]
	if req.Sentence != "Push to the remote" || req.ReminderTitle != "Waiting in VS Code" || req.EventFile == "" || req.EventSince == 0 {
		t.Errorf("request = %+v", req)
	}
	r.runner.result = answer("deny", 0)
	b, msg := behavior(t, r.hook("Bash", `{"command":"git push"}`))
	if b != "deny" || !strings.Contains(msg, "denied this request") {
		t.Errorf("deny = %s %q", b, msg)
	}
	if strings.Contains(r.errs.String(), "no answer") {
		t.Errorf("an answered run warned: %s", r.errs.String())
	}
}

func TestEveryNonAnswerPrintsNothingAndSaysWhy(t *testing.T) {
	r := newRig(t)
	reasons := []string{window.ReasonTimeout, window.ReasonTimeoutReminder, window.ReasonCancelled, window.ReasonDialogError}
	for _, reason := range reasons {
		r.runner.result = window.Result{Reason: reason}
		if out := r.hook("Bash", `{"command":"ls"}`); out != "" {
			t.Errorf("%s printed %q", reason, out)
		}
		if rec := r.lastRun(); rec["reason"] != reason {
			t.Errorf("last run reason %v, want %s", rec["reason"], reason)
		}
		if !strings.Contains(r.errs.String(), reason) {
			t.Errorf("%s: no warning on stderr: %q", reason, r.errs.String())
		}
	}
}

func TestBadInputAndBadConfigFailClosed(t *testing.T) {
	r := newRig(t)
	for _, raw := range []string{"", "not json", `{"hook_event_name":"PreToolUse","tool_name":"Bash"}`, `{"hook_event_name":"PermissionRequest"}`} {
		if out := r.hookRaw(raw); out != "" {
			t.Errorf("input %q printed %q", raw, out)
		}
		if r.lastRun()["reason"] != "parse_error" {
			t.Errorf("input %q: reason %v", raw, r.lastRun()["reason"])
		}
	}
	if len(r.runner.calls) != 0 {
		t.Error("the window was asked about unusable input")
	}
	if err := os.MkdirAll(r.env.StateDir, 0o700); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(r.env.StateDir, "config.toml"), []byte("[popup]\nreturn_answer = \"always\"\n"), 0o600)
	if out := r.hook("Bash", `{"command":"ls"}`); out != "" || r.lastRun()["reason"] != "error" {
		t.Errorf("invalid config: out %q reason %v", out, r.lastRun()["reason"])
	}
	_ = os.WriteFile(filepath.Join(r.env.StateDir, "config.toml"), nil, 0o600)
	_ = os.WriteFile(filepath.Join(r.env.StateDir, "tokens.toml"), []byte("[nonsense]\nx = 1\n"), 0o600)
	if out := r.hook("Bash", `{"command":"ls"}`); out != "" {
		t.Errorf("invalid tokens printed %q", out)
	}
}

func TestAPanicInTheWindowLayerFailsClosed(t *testing.T) {
	r := newRig(t)
	r.env.Runner = panicRunner{}
	if out := r.hook("Bash", `{"command":"ls"}`); out != "" {
		t.Errorf("printed %q", out)
	}
}

type panicRunner struct{}

func (panicRunner) Ask(present.Request, int) window.Result { panic("boom") }

func TestOneHourPermissionCoversTheSameShapeOnly(t *testing.T) {
	r := newRig(t)
	r.runner.result = answer("allow_window", 60)
	r.hook("Bash", `{"command":"git push origin main"}`)
	r.runner.calls = nil
	for _, cmd := range []string{"git push origin other", "git push --tags"} {
		if b, _ := behavior(t, r.hook("Bash", `{"command":"`+cmd+`"}`)); b != "allow" {
			t.Errorf("%q: %s", cmd, b)
		}
		if r.lastRun()["reason"] != "window_allowed" {
			t.Errorf("reason %v", r.lastRun()["reason"])
		}
	}
	if len(r.runner.calls) != 0 {
		t.Error("the window opened while the permission was active")
	}
	r.hook("Bash", `{"command":"git pull"}`)
	r.hook("Bash", `{"command":"git push --force"}`)
	r.hook("Bash", `{"command":"git push && rm x"}`)
	if len(r.runner.calls) != 3 {
		t.Errorf("another shape or a flagged variant was covered: %d window calls", len(r.runner.calls))
	}
	*r.clock = r.clock.Add(61 * time.Minute)
	r.runner.calls = nil
	r.hook("Bash", `{"command":"git push origin main"}`)
	if len(r.runner.calls) != 1 {
		t.Error("an expired permission still answered")
	}
}

func TestProjectPermissionCoversEverythingAndNotifies(t *testing.T) {
	r := newRig(t)
	var notes []string
	r.env.Process = func(args []string, _ time.Duration) (proc.Result, error) {
		notes = append(notes, strings.Join(args, " "))
		return proc.Result{}, nil
	}
	r.runner.result = answer("allow_project", 60)
	r.hook("Bash", `{"command":"ls | wc"}`)
	r.runner.calls = nil
	for _, tool := range []struct{ name, input string }{{"Bash", `{"command":"rm -rf x"}`}, {"WebFetch", `{}`}, {"mcp__a__b", `{}`}} {
		if b, _ := behavior(t, r.hook(tool.name, tool.input)); b != "allow" {
			t.Errorf("%s: %s", tool.name, b)
		}
	}
	if len(r.runner.calls) != 0 {
		t.Error("the window opened under a project permission")
	}
	if len(notes) != 3 || !strings.Contains(notes[0], "all requests in demo") || !strings.Contains(notes[0], "zaslon popup windows revoke-all") {
		t.Errorf("notifications = %q", notes)
	}
	other := r.project + "-other"
	_ = os.MkdirAll(filepath.Join(other, ".git"), 0o755)
	r.project = other
	r.hook("Bash", `{"command":"ls"}`)
	if len(r.runner.calls) != 1 {
		t.Error("the permission leaked into another project")
	}
}

func TestWindowsCommands(t *testing.T) {
	r := newRig(t)
	r.runner.result = answer("allow_window", 60)
	r.hook("Bash", `{"command":"git push"}`)
	run := func(args ...string) (int, string) {
		r.out.Reset()
		app, _ := New(r.env)
		code := app.Run(append([]string{"windows"}, args...))
		return code, r.out.String()
	}
	code, out := run("list")
	if code != 0 || !strings.Contains(out, "shape") || !strings.Contains(out, "Bash git push") || !strings.Contains(out, "60 min left") {
		t.Fatalf("list: %d %q", code, out)
	}
	id := strings.Fields(out)[0]
	if code, out := run("revoke", "00000000"); code != ExitUsage || !strings.Contains(out, "No window with id") {
		t.Errorf("revoke unknown: %d %q", code, out)
	}
	if code, out := run("revoke", id); code != 0 || !strings.Contains(out, "Revoked window") {
		t.Errorf("revoke: %d %q", code, out)
	}
	r.hook("Bash", `{"command":"git push"}`)
	if code, out := run("revoke-all"); code != 0 || !strings.Contains(out, "Revoked 1 window(s).") {
		t.Errorf("revoke-all: %d %q", code, out)
	}
	if _, out := run("list"); !strings.Contains(out, "No active windows.") {
		t.Errorf("list after: %q", out)
	}
	if code, _ := run("bogus"); code != ExitUsage {
		t.Error("usage")
	}
}

func TestLearnRowOffAndOn(t *testing.T) {
	suggestion := `{"schema":1,"match":{"id":"abcd1234","rule":"r","shape":"git push","project":"/p","tool":"Bash","runs":3,"distinct_days":3,"suggested_lifetime_seconds":1209600}}`
	asked := 0
	matcher := func([]byte) (int, []byte, error) { asked++; return 0, []byte(suggestion), nil }

	r := newRig(t)
	r.env.Matcher = matcher
	r.hook("Bash", `{"command":"git push"}`)
	if asked != 0 || r.runner.calls[0].Learn != nil {
		t.Error("the guard was asked while learning is off")
	}
	if rec := r.lastRun(); rec["learn"] != nil {
		t.Errorf("learn state while off: %v", rec["learn"])
	}

	if err := os.WriteFile(filepath.Join(r.env.StateDir, "config.toml"), []byte("[learn]\nenabled = true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	r.hook("Bash", `{"command":"git push"}`)
	row := r.runner.calls[1].Learn
	if asked != 1 || row == nil || row.ID != "abcd1234" || !strings.Contains(row.Text, "3 times on 3 days") {
		t.Fatalf("asked %d row %+v", asked, row)
	}
	if rec := r.lastRun(); rec["learn"].(map[string]any)["state"] != "offered" {
		t.Errorf("learn = %v", rec["learn"])
	}

	r.hookRaw(`{"hook_event_name":"PermissionRequest","session_id":"s","agent_id":"sub-1","cwd":` + jsonString(r.project) + `,"tool_name":"Bash","tool_input":{"command":"git push"}}`)
	if asked != 1 || r.runner.calls[2].Learn != nil {
		t.Error("a subagent was offered a suggestion")
	}
	if rec := r.lastRun(); rec["learn"].(map[string]any)["state"] != "suppressed" {
		t.Errorf("learn = %v", rec["learn"])
	}

	for name, bad := range map[string]func([]byte) (int, []byte, error){
		"broken": func([]byte) (int, []byte, error) { return 0, []byte("x"), nil },
		"slow":   func([]byte) (int, []byte, error) { time.Sleep(time.Second); return 0, []byte(suggestion), nil },
	} {
		r.env.Matcher = bad
		_ = os.WriteFile(filepath.Join(r.env.StateDir, "config.toml"), []byte("[learn]\nenabled = true\nmatch_timeout_ms = 20\n"), 0o600)
		r.hook("Bash", `{"command":"git push"}`)
		if r.runner.calls[len(r.runner.calls)-1].Learn != nil {
			t.Errorf("%s guard still showed a row", name)
		}
	}
}

func TestEventCommandWritesOnlyTheSession(t *testing.T) {
	r := newRig(t)
	r.env.Stdin = strings.NewReader(`{"session_id":"abc","tool_input":{"command":"SECRET"}}`)
	app, _ := New(r.env)
	if app.Run([]string{"event"}) != ExitOK || r.out.Len() != 0 {
		t.Error("event printed or failed")
	}
	entries, err := os.ReadDir(filepath.Join(r.env.StateDir, "events"))
	if err != nil || len(entries) != 1 {
		t.Fatalf("events: %v %v", entries, err)
	}
	raw, _ := os.ReadFile(filepath.Join(r.env.StateDir, "events", entries[0].Name()))
	if strings.Contains(string(raw), "SECRET") || !strings.Contains(string(raw), `"abc"`) {
		t.Errorf("event file = %s", raw)
	}
	r.env.Stdin = strings.NewReader("garbage")
	app, _ = New(r.env)
	if app.Run([]string{"event"}) != ExitOK {
		t.Error("garbage input must still exit 0")
	}
}

func TestUsage(t *testing.T) {
	r := newRig(t)
	app, _ := New(r.env)
	for _, args := range [][]string{nil, {"nope"}, {"hook", "extra"}, {"doctor", "--live"}} {
		if code := app.Run(args); code != ExitUsage {
			t.Errorf("%v: exit %d", args, code)
		}
	}
	if !strings.Contains(r.errs.String(), "zaslon popup (hook | event | doctor [--sound]") {
		t.Errorf("usage text = %q", r.errs.String())
	}
}

type recordingPlayer struct{ played []string }

func (p *recordingPlayer) Start(path string, _ float64) (sound.Handle, error) {
	p.played = append(p.played, path)
	return doneHandle{}, nil
}

type doneHandle struct{}

func (doneHandle) Poll() (int, bool)              { return 0, true }
func (doneHandle) Wait(time.Duration) (int, bool) { return 0, true }
func (doneHandle) ElapsedMS() int                 { return 12 }

func TestDoctorSoundPlaysOnceWithoutTheGapRule(t *testing.T) {
	r := newRig(t)
	player := &recordingPlayer{}
	r.env.Player = player
	r.env.Process = func([]string, time.Duration) (proc.Result, error) {
		return proc.Result{Stdout: "output volume:50, input volume:50, alert volume:100, output muted:false"}, nil
	}
	for i := 0; i < 2; i++ {
		r.out.Reset()
		app, _ := New(r.env)
		if code := app.Run([]string{"doctor", "--sound"}); code != ExitOK {
			t.Fatalf("exit %d: %s", code, r.out.String())
		}
	}
	if len(player.played) != 2 || filepath.Base(player.played[0]) != "klar.wav" {
		t.Errorf("played %v", player.played)
	}
	if !strings.Contains(r.out.String(), "ok    sound played") || !strings.Contains(r.out.String(), "system output volume 50, muted false") {
		t.Errorf("output = %s", r.out.String())
	}
}

func TestDoctorReportsAMutedSystemAsAFailure(t *testing.T) {
	r := newRig(t)
	r.env.Player = &recordingPlayer{}
	r.env.Process = func([]string, time.Duration) (proc.Result, error) {
		return proc.Result{Stdout: "output volume:50, output muted:true"}, nil
	}
	app, _ := New(r.env)
	if code := app.Run([]string{"doctor", "--sound"}); code != ExitFailure || !strings.Contains(r.out.String(), "FAIL  sound played") {
		t.Errorf("exit %d: %s", code, r.out.String())
	}
}

func TestDoctorChecksWithAFakeOsascript(t *testing.T) {
	r := newRig(t)
	fake := filepath.Join(t.TempDir(), "osascript")
	if err := os.WriteFile(fake, []byte("#!/bin/sh\necho dry\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	r.env.Osascript = fake
	var args [][]string
	r.env.Process = func(a []string, _ time.Duration) (proc.Result, error) {
		args = append(args, a)
		return proc.Result{Stdout: "dry\n"}, nil
	}
	app, _ := New(r.env)
	code := app.Run([]string{"doctor"})
	out := r.out.String()
	for _, want := range []string{"ok    configuration: valid", "ok    dialog.js dry run", "ok    learning: off", "ok    sound: sounds/klar.wav: file readable", "ok    mark:", "ok    event hook:", "All checks passed."} {
		if !strings.Contains(out, want) {
			t.Errorf("doctor output lacks %q:\n%s", want, out)
		}
	}
	if code != ExitOK || len(args) != 1 || args[0][1] != "-l" || !strings.Contains(args[0][4], `"dry_run":true`) {
		t.Errorf("exit %d, dry run args %v", code, args)
	}
	r.env.Osascript = "/no/such/osascript"
	r.out.Reset()
	app, _ = New(r.env)
	if code := app.Run([]string{"doctor"}); code != ExitFailure || !strings.Contains(r.out.String(), "FAIL  osascript: not found") {
		t.Errorf("missing osascript: exit %d %s", code, r.out.String())
	}
}

func TestDoctorFailsOnABrokenScriptAndBadConfig(t *testing.T) {
	r := newRig(t)
	fake := filepath.Join(t.TempDir(), "osascript")
	_ = os.WriteFile(fake, []byte("#!/bin/sh\n"), 0o700)
	r.env.Osascript = fake
	r.env.Process = func([]string, time.Duration) (proc.Result, error) {
		return proc.Result{Code: 1, Stderr: "self test: click on deny"}, nil
	}
	_ = os.MkdirAll(r.env.StateDir, 0o700)
	_ = os.WriteFile(filepath.Join(r.env.StateDir, "config.toml"), []byte("[popup]\nwait_seconds = 9999\n"), 0o600)
	app, _ := New(r.env)
	code := app.Run([]string{"doctor"})
	out := r.out.String()
	if code != ExitFailure || !strings.Contains(out, "FAIL  configuration:") || !strings.Contains(out, "FAIL  dialog.js dry run: exit 1: self test: click on deny") {
		t.Errorf("exit %d\n%s", code, out)
	}
}

func TestRender(t *testing.T) {
	if Render(Outcome{Behavior: Fallback}) != "" {
		t.Error("fallback printed")
	}
	if got := Render(Outcome{Behavior: Allow, Message: "ignored"}); got != `{"hookSpecificOutput":{"hookEventName":"PermissionRequest","decision":{"behavior":"allow"}}}` {
		t.Errorf("allow = %s", got)
	}
	if got := Render(Outcome{Behavior: Deny, Message: "no"}); !strings.Contains(got, `"behavior":"deny","message":"no"`) {
		t.Errorf("deny = %s", got)
	}
}

func (r *rig) setEnv(env map[string]string) {
	r.env.Getenv = func(k string) string { return env[k] }
}

func TestHostActionIsPreparedByTheHookFromItsEnvironment(t *testing.T) {
	tests := []struct {
		name   string
		env    map[string]string
		config string
		title  string
		kind   string // empty: no action
		label  string
		close  string
	}{
		{"vscode", map[string]string{"TERM_PROGRAM": "vscode", "HOME": "/Users/x"}, "", "Waiting in VS Code", "session", "Open session", "Close"},
		{"ghostty", map[string]string{"TERM_PROGRAM": "ghostty"}, "", "Waiting in Ghostty", "app", "Open Ghostty", "Close"},
		{"cursor", map[string]string{"TERM_PROGRAM": "vscode", "__CFBundleIdentifier": "com.todesktop.230313mzl4w4u92"}, "", "Waiting in Cursor", "app", "Open Cursor", "Close"},
		{"unknown host", map[string]string{"TERM_PROGRAM": "unheard"}, "", "Waiting in Claude Code", "", "", "OK"},
		{"open_session off", map[string]string{"TERM_PROGRAM": "vscode"}, "[popup]\nopen_session = false\n", "Waiting in VS Code", "", "", "OK"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := newRig(t)
			env := map[string]string{"CLAUDE_PROJECT_DIR": r.project}
			for k, v := range tc.env {
				env[k] = v
			}
			r.setEnv(env)
			if tc.config != "" {
				if err := os.MkdirAll(r.env.StateDir, 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(r.env.StateDir, "config.toml"), []byte(tc.config), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			r.hook("Bash", `{"command":"git push"}`)
			req := r.runner.calls[0]
			if req.ReminderTitle != tc.title || req.CloseLabel != tc.close || req.OpenLabel != tc.label {
				t.Errorf("title %q close %q open %q", req.ReminderTitle, req.CloseLabel, req.OpenLabel)
			}
			if tc.kind == "" {
				if req.Open != nil {
					t.Errorf("action %+v", req.Open)
				}
				return
			}
			if req.Open == nil || req.Open.Kind != tc.kind {
				t.Fatalf("action %+v", req.Open)
			}
			for _, step := range req.Open.Steps {
				if !strings.HasPrefix(step[0], "/") {
					t.Errorf("program %q", step[0])
				}
			}
			if tc.name == "vscode" {
				last := req.Open.Steps[len(req.Open.Steps)-1]
				if last[1] != "vscode://anthropic.claude-code/open?session=s-1" || req.Open.Env["HOME"] != "/Users/x" {
					t.Errorf("last step %q env %v", last, req.Open.Env)
				}
			}
		})
	}
}

func TestHostileSessionAndCwdNeverReachTheAction(t *testing.T) {
	r := newRig(t)
	raw := `{"hook_event_name":"PermissionRequest","session_id":"s-1\nopen -a Calculator","cwd":"/tmp/x\n--bad","tool_name":"Bash","tool_input":{"command":"git push"}}`
	r.hookRaw(raw)
	req := r.runner.calls[0]
	if req.Open == nil || req.Open.Kind != "app" {
		t.Fatalf("action %+v", req.Open)
	}
	for _, step := range req.Open.Steps {
		for _, arg := range step {
			if strings.ContainsAny(arg, "\n") || strings.Contains(arg, "Calculator") || strings.Contains(arg, "--bad") {
				t.Errorf("hostile value in %q", step)
			}
		}
	}
}

// The reminder raises the window of the session's folder, and the header names it, even when
// the call ran in another folder.
func TestReminderOpensTheSessionFolderWhenTheCallRunsElsewhere(t *testing.T) {
	r := newRig(t)
	session, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	r.setEnv(map[string]string{"TERM_PROGRAM": "vscode", "CLAUDE_PROJECT_DIR": session})
	r.hook("Bash", `{"command":"git push"}`)
	req := r.runner.calls[0]
	if req.Open == nil || len(req.Open.Steps) == 0 || req.Open.Steps[0][len(req.Open.Steps[0])-1] != session {
		t.Fatalf("action %+v, want the session folder %s", req.Open, session)
	}
	if req.Project != filepath.Base(session) || !strings.Contains(req.PathFull, "\n") {
		t.Errorf("header %q, tooltip %q", req.Project, req.PathFull)
	}
}

func TestReminderRaisesOnlyTheAppWhenNoSessionFolderIsKnown(t *testing.T) {
	r := newRig(t)
	r.setEnv(map[string]string{"TERM_PROGRAM": "vscode"})
	r.hook("Bash", `{"command":"git push"}`)
	req := r.runner.calls[0]
	for _, step := range req.Open.Steps {
		for _, arg := range step {
			if arg == r.project {
				t.Errorf("the call's folder reached a program: %v", step)
			}
		}
	}
}
