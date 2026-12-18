//go:build !windows

// The popup runs on macOS. Its runtime tests need a POSIX host (/bin/sh, flock,
// executable scripts); on Windows the popup refuses to run, see store/sys_other.go.

// Package e2e runs the real zaslon binary as the popup hook. It is built with
// the zaslon_e2e tag, which lets the macOS tools be replaced by fake
// executables through ZASLON_POPUP_OSASCRIPT and ZASLON_POPUP_AFPLAY, so no
// window opens, no sound plays and no input event is created. One test builds
// the normal binary and proves that it ignores those variables. What these
// tests prove is the whole path: hook JSON on stdin,
// the decision, the state files, and what Claude Code gets on stdout.
package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

const fakeOsascript = `#!/bin/sh
# Fake osascript. A call with -e is a notification or the volume reading.
d="$FAKE_DIR"
if [ "$1" = "-e" ]; then
  case "$2" in
    "get volume settings") echo "output volume:50, input volume:50, alert volume:100, output muted:false" ;;
    *) echo "$@" >> "$d/notifications" ;;
  esac
  exit 0
fi
# The window script: osascript -l JavaScript SCRIPT PAYLOAD
printf '%s' "$4" > "$d/payload.json"
cp "$3" "$d/script-used.js"
echo run >> "$d/window-runs"
cat "$d/answer" 2>/dev/null
exit "$(cat "$d/exit" 2>/dev/null || echo 0)"
`

const fakeAfplay = `#!/bin/sh
echo "$@" >> "$FAKE_DIR/afplay.log"
`

var (
	buildMu sync.Mutex
	builds  = map[string]string{} // tags to binary path
)

// zaslon builds the binary with the e2e seam.
func zaslon(t *testing.T) string { t.Helper(); return build(t, "zaslon_e2e") }

// build compiles cmd/zaslon with the given tags (none for a release build) once per tag set.
func build(t *testing.T, tags string) string {
	t.Helper()
	buildMu.Lock()
	defer buildMu.Unlock()
	if bin, ok := builds[tags]; ok {
		return bin
	}
	dir, err := os.MkdirTemp("", "zaslon-popup-e2e-")
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "zaslon")
	args := []string{"build", "-o", bin}
	if tags != "" {
		args = append(args, "-tags", tags)
	}
	cmd := exec.CommandContext(context.Background(), "go", append(args, "./cmd/zaslon")...)
	cmd.Dir = filepath.Join("..", "..", "..")
	if out, berr := cmd.CombinedOutput(); berr != nil {
		t.Fatalf("build: %v\n%s", berr, out)
	}
	builds[tags] = bin
	return bin
}

type rig struct {
	t       *testing.T
	bin     string
	dir     string // FAKE_DIR: what the fakes record and answer
	state   string
	project string
	env     []string
}

func newRig(t *testing.T) *rig {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	r := &rig{t: t, bin: zaslon(t), dir: filepath.Join(base, "fake"), state: filepath.Join(base, "state"), project: filepath.Join(base, "demo")}
	for _, d := range []string{r.dir, filepath.Join(r.project, ".git"), filepath.Join(base, "zhome"), filepath.Join(base, "home")} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	r.script("osascript", fakeOsascript)
	r.script("afplay", fakeAfplay)
	r.env = []string{
		"PATH=/usr/bin:/bin", "HOME=" + filepath.Join(base, "home"), "ZASLON_HOME=" + filepath.Join(base, "zhome"),
		"ZASLON_POPUP_HOME=" + r.state, "ZASLON_POPUP_OSASCRIPT=" + filepath.Join(r.dir, "osascript"),
		"ZASLON_POPUP_AFPLAY=" + filepath.Join(r.dir, "afplay"), "FAKE_DIR=" + r.dir, "TERM_PROGRAM=vscode",
	}
	return r
}

func (r *rig) script(name, body string) {
	r.t.Helper()
	if err := os.WriteFile(filepath.Join(r.dir, name), []byte(body), 0o700); err != nil {
		r.t.Fatal(err)
	}
}

func (r *rig) set(name, content string) {
	r.t.Helper()
	if err := os.WriteFile(filepath.Join(r.dir, name), []byte(content), 0o600); err != nil {
		r.t.Fatal(err)
	}
}

func (r *rig) config(content string) {
	r.t.Helper()
	if err := os.MkdirAll(r.state, 0o700); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(r.state, "config.toml"), []byte(content), 0o600); err != nil {
		r.t.Fatal(err)
	}
}

func hookJSON(project, command string) string {
	in, _ := json.Marshal(map[string]any{"command": command})
	cwd, _ := json.Marshal(project)
	return `{"hook_event_name":"PermissionRequest","session_id":"e2e-session","cwd":` + string(cwd) + `,"tool_name":"Bash","tool_input":` + string(in) + `}`
}

// run starts `zaslon popup args...` with stdin and returns stdout, stderr and the exit code.
func (r *rig) run(stdin string, args ...string) (stdout, stderr string, code int) {
	r.t.Helper()
	cmd := exec.CommandContext(context.Background(), r.bin, append([]string{"popup"}, args...)...)
	cmd.Env = r.env
	cmd.Stdin = strings.NewReader(stdin)
	var out, errBuf bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errBuf
	if err := cmd.Start(); err != nil {
		r.t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { _ = cmd.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(60 * time.Second):
		_ = cmd.Process.Kill()
		r.t.Fatal("the popup command did not end")
	}
	return strings.TrimSpace(out.String()), errBuf.String(), cmd.ProcessState.ExitCode()
}

func (r *rig) hook(command string) (stdout, stderr string) {
	r.t.Helper()
	stdout, stderr, code := r.run(hookJSON(r.project, command), "hook")
	if code != 0 {
		r.t.Fatalf("the hook exited %d, it must always exit 0: %s", code, stderr)
	}
	return stdout, stderr
}

// afplayLog waits briefly for the fake player: the hook starts it detached
// and may end before the fake has written its line.
func (r *rig) afplayLog() []byte {
	var raw []byte
	for range 100 {
		raw, _ = os.ReadFile(filepath.Join(r.dir, "afplay.log"))
		if len(raw) > 0 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	return raw
}

func (r *rig) windowRuns() int {
	raw, _ := os.ReadFile(filepath.Join(r.dir, "window-runs"))
	return strings.Count(string(raw), "run")
}

func (r *rig) lastRun() map[string]any {
	r.t.Helper()
	raw, err := os.ReadFile(filepath.Join(r.state, "last-run.json"))
	if err != nil {
		r.t.Fatalf("no last-run.json: %v", err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		r.t.Fatal(err)
	}
	return out
}

func (r *rig) payload() map[string]any {
	r.t.Helper()
	raw, err := os.ReadFile(filepath.Join(r.dir, "payload.json"))
	if err != nil {
		r.t.Fatalf("the window script was not started: %v", err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		r.t.Fatalf("the payload is not JSON: %v", err)
	}
	return out
}

func decision(t *testing.T, stdout string) (behavior, message string) {
	t.Helper()
	var doc struct {
		Out struct {
			Name     string `json:"hookEventName"`
			Decision struct {
				Behavior string `json:"behavior"`
				Message  string `json:"message"`
			} `json:"decision"`
		} `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil || doc.Out.Name != "PermissionRequest" {
		t.Fatalf("stdout %q is not a PermissionRequest decision: %v", stdout, err)
	}
	return doc.Out.Decision.Behavior, doc.Out.Decision.Message
}

func TestAllowOnce(t *testing.T) {
	r := newRig(t)
	r.set("answer", "1\n")
	stdout, _ := r.hook("git push origin main # reason: ship the fix")
	if b, _ := decision(t, stdout); b != "allow" {
		t.Errorf("behavior %q", b)
	}
	p := r.payload()
	if p["sentence"] != "Push to the remote" || p["reason"] != "“ship the fix”" || p["body"] != "git push origin main" || p["dry_run"] != false {
		t.Errorf("payload sentence %v reason %v body %v dry_run %v", p["sentence"], p["reason"], p["body"], p["dry_run"])
	}
	if p["reminder_title"] != "Waiting in VS Code" || p["wait_seconds"] != 300.0 || p["timeout_marker"] != "timeout" || p["return_answer"] != "none" {
		t.Errorf("payload: %v", p)
	}
	rec := r.lastRun()
	if rec["reason"] != "answered" || rec["button_index"] != 1.0 || rec["osascript_exit_code"] != 0.0 {
		t.Errorf("last run = %v", rec)
	}
	snd := rec["sound"].(map[string]any)
	log := r.afplayLog()
	if snd["attempted"] != true || !strings.HasPrefix(string(log), "-v 0.5 ") || !strings.HasSuffix(strings.TrimSpace(string(log)), "klar.wav") {
		t.Errorf("sound %v, afplay log %q", snd, log)
	}
	used, _ := os.ReadFile(filepath.Join(r.dir, "script-used.js"))
	if !strings.Contains(string(used), "function run(argv)") {
		t.Error("the window script was not handed to osascript")
	}
}

func TestDeny(t *testing.T) {
	r := newRig(t)
	r.set("answer", "0\n")
	stdout, _ := r.hook("git push")
	b, msg := decision(t, stdout)
	if b != "deny" || !strings.Contains(msg, "Do not retry the same action") {
		t.Errorf("behavior %q message %q", b, msg)
	}
	if r.lastRun()["reason"] != "answered" {
		t.Errorf("last run = %v", r.lastRun())
	}
}

func TestTimeoutMarkerBecomesTheReminderAndAnswersNothing(t *testing.T) {
	r := newRig(t)
	r.set("answer", "timeout\n")
	stdout, stderr := r.hook("git push")
	if stdout != "" {
		t.Errorf("a reminder printed %q", stdout)
	}
	if r.lastRun()["reason"] != "timeout_reminder" || !strings.Contains(stderr, "timeout_reminder") {
		t.Errorf("last run %v stderr %q", r.lastRun(), stderr)
	}
	// The request only names its event files; the event hook writes them.
	p := r.payload()
	if p["event_file"] == "" || p["call_event_file"] == "" || p["event_since"] == 0.0 {
		t.Errorf("the reminder has no event files: %v %v", p["event_file"], p["call_event_file"])
	}
	if _, err := os.Stat(filepath.Join(r.state, "events")); err == nil {
		t.Error("a request wrote an event file: it would end the reminders of its parallel requests")
	}
}

func TestOneHourPermission(t *testing.T) {
	r := newRig(t)
	r.set("answer", "2\n")
	stdout, _ := r.hook("git push origin main")
	if b, _ := decision(t, stdout); b != "allow" {
		t.Fatalf("behavior %q", b)
	}
	buttons := r.payload()["buttons"].([]any)
	third := buttons[2].(map[string]any)
	if third["kind"] != "allow_window" || third["label"] != "Allow git push for 1 hour" || third["minutes"] != 60.0 {
		t.Fatalf("button = %v", third)
	}
	if r.windowRuns() != 1 {
		t.Fatalf("window runs %d", r.windowRuns())
	}
	for _, cmd := range []string{"git push origin other", "git push --tags"} {
		out, _ := r.hook(cmd)
		if b, _ := decision(t, out); b != "allow" {
			t.Errorf("%q: %q", cmd, b)
		}
	}
	if r.windowRuns() != 1 || r.lastRun()["reason"] != "window_allowed" {
		t.Errorf("a window opened under the permission: runs %d last %v", r.windowRuns(), r.lastRun()["reason"])
	}
	r.set("answer", "garbage\n")
	if out, _ := r.hook("git pull"); out != "" || r.windowRuns() != 2 {
		t.Errorf("another command was covered: %q runs %d", out, r.windowRuns())
	}
	list, _, code := r.run("", "windows", "list")
	if code != 0 || !strings.Contains(list, "Bash git push") {
		t.Errorf("windows list: %d %q", code, list)
	}
	if out, _, code := r.run("", "windows", "revoke-all"); code != 0 || !strings.Contains(out, "Revoked 1 window(s).") {
		t.Errorf("revoke-all: %d %q", code, out)
	}
	if out, _ := r.hook("git push origin main"); out != "" || r.windowRuns() != 3 {
		t.Errorf("a revoked permission still answered: %q runs %d", out, r.windowRuns())
	}
}

func TestLearnRowOff(t *testing.T) {
	r := newRig(t)
	r.set("answer", "1\n")
	r.hook("git push")
	p := r.payload()
	if p["learn"] != nil || p["learn_run"] != nil {
		t.Errorf("learning is off but the payload has learn %v learn_run %v", p["learn"], p["learn_run"])
	}
	if r.lastRun()["learn"] != nil {
		t.Errorf("learn state while off: %v", r.lastRun()["learn"])
	}
}

func TestLearnRowOn(t *testing.T) {
	r := newRig(t)
	r.config("[learn]\nenabled = true\nmatch_timeout_ms = 2000\n")
	r.set("answer", "1\n")
	stdout, _ := r.hook("git push")
	if b, _ := decision(t, stdout); b != "allow" {
		t.Errorf("behavior %q", b)
	}
	learn, ok := r.lastRun()["learn"].(map[string]any)
	if !ok || learn["state"] != "no_match" {
		t.Fatalf("the in-process guard did not answer no_match on an empty log: %v", r.lastRun()["learn"])
	}
	p := r.payload()
	run, ok := p["learn_run"].(map[string]any)
	if !ok || run["path"] != r.bin || run["timeout_ms"] != 5000.0 {
		t.Errorf("learn_run = %v", p["learn_run"])
	}
	env, _ := run["env"].(map[string]any)
	if env["PATH"] == nil || env["TERM_PROGRAM"] != nil || env["FAKE_DIR"] != nil {
		t.Errorf("the guard env is not the allow list: %v", env)
	}
	if p["learn"] != nil {
		t.Errorf("a row without a suggestion: %v", p["learn"])
	}
}

func TestABrokenWindowScriptFailsClosed(t *testing.T) {
	cases := map[string]func(r *rig){
		"the script fails without output":              func(r *rig) { r.set("answer", ""); r.set("exit", "1") },
		"the script prints an answer and then fails":   func(r *rig) { r.set("answer", "1\n"); r.set("exit", "1") },
		"the script prints garbage":                    func(r *rig) { r.set("answer", "allow everything\n") },
		"the script prints an index that is no button": func(r *rig) { r.set("answer", "99\n") },
		"the script prints nothing and succeeds":       func(r *rig) { r.set("answer", "") },
		"osascript is not there":                       func(r *rig) { r.env = append(r.env, "ZASLON_POPUP_OSASCRIPT=/no/such/osascript") },
		"the window is cancelled":                      func(r *rig) { r.set("answer", "cancel\n") },
		"the window crashes with a signal":             func(r *rig) { r.script("osascript", "#!/bin/sh\nkill -SEGV $$\n") },
	}
	for name, setup := range cases {
		r := newRig(t)
		setup(r)
		stdout, stderr := r.hook("git push")
		if stdout != "" {
			t.Errorf("%s: printed %q, it must print nothing so Claude Code asks itself", name, stdout)
		}
		if reason := r.lastRun()["reason"]; reason == "answered" || reason == "window_allowed" {
			t.Errorf("%s: last run says %v", name, reason)
		}
		if !strings.Contains(stderr, "zaslon popup:") {
			t.Errorf("%s: no explanation on stderr: %q", name, stderr)
		}
	}
}

func TestBrokenInputAndStateFailClosed(t *testing.T) {
	r := newRig(t)
	for _, in := range []string{"", "nonsense", `{"hook_event_name":"PreToolUse","tool_name":"Bash"}`} {
		if out, _, code := r.run(in, "hook"); out != "" || code != 0 {
			t.Errorf("input %q: stdout %q exit %d", in, out, code)
		}
	}
	r.config("[popup]\nwait_seconds = 100000\n")
	r.set("answer", "1\n")
	if out, _ := r.hook("ls"); out != "" || r.windowRuns() != 0 {
		t.Errorf("an invalid configuration still opened a window or answered: %q", out)
	}
}

func TestTamperedWindowStateIsIgnored(t *testing.T) {
	r := newRig(t)
	r.set("answer", "garbage\n")
	if err := os.MkdirAll(r.state, 0o700); err != nil {
		t.Fatal(err)
	}
	bogus := `{"version":2,"windows":[{"id":"abcdef01","project":"` + r.project + `","tool":"*","shape":"*","created":1,"expires":99999999999,"kind":"project"}]}`
	if err := os.WriteFile(filepath.Join(r.state, "windows.json"), []byte(bogus), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, _ := r.hook("rm -rf x"); out != "" || r.windowRuns() != 1 {
		t.Errorf("a planted permission far in the future answered: %q runs %d", out, r.windowRuns())
	}
}

func TestEventCommandAndDoctor(t *testing.T) {
	r := newRig(t)
	if out, _, code := r.run(`{"session_id":"abc"}`, "event"); out != "" || code != 0 {
		t.Errorf("event: %q %d", out, code)
	}
	r.script("osascript", "#!/bin/sh\nif [ \"$1\" = \"-e\" ]; then echo 'output volume:50, output muted:false'; exit 0; fi\necho dry\n")
	out, _, code := r.run("", "doctor")
	if code != 0 || !strings.Contains(out, "ok    event hook: 1 session file(s)") || !strings.Contains(out, "ok    dialog.js dry run") || !strings.Contains(out, "All checks passed.") {
		t.Errorf("doctor: %d\n%s", code, out)
	}
	out, _, code = r.run("", "doctor", "--sound")
	log := r.afplayLog()
	if code != 0 || !strings.Contains(out, "ok    sound played") || !strings.Contains(string(log), "-v 0.5") {
		t.Errorf("doctor --sound: %d\n%s\nafplay: %s", code, out, log)
	}
	if _, errText, code := r.run("", "doctor", "--live"); code != 2 || !strings.Contains(errText, "usage: zaslon popup") {
		t.Errorf("doctor --live: %d %q", code, errText)
	}
}

func TestTheRealStateIsNeverTouched(t *testing.T) {
	r := newRig(t)
	r.set("answer", "1\n")
	r.hook("git push")
	home := filepath.Join(filepath.Dir(r.dir), "home")
	entries, _ := os.ReadDir(home)
	if len(entries) != 0 {
		t.Errorf("the popup wrote into HOME: %v", entries)
	}
	info, err := os.Stat(r.state)
	if err != nil || info.Mode().Perm() != 0o700 {
		t.Errorf("state dir: %v %v", info, err)
	}
}

// A release build ignores the three seam variables: the doctor of a normal
// binary must not start the fake program nor create the state directory the
// variable names. The doctor runs offline and opens no window.
func TestANormalBuildIgnoresTheTestSeam(t *testing.T) {
	r := newRig(t)
	r.bin = build(t, "")
	fakeState := filepath.Join(filepath.Dir(r.dir), "fake-state")
	r.env = append(r.env, "ZASLON_POPUP_HOME="+fakeState)
	r.run("", "doctor")
	for _, name := range []string{"payload.json", "window-runs", "notifications"} {
		if _, err := os.Stat(filepath.Join(r.dir, name)); err == nil {
			t.Errorf("the fake osascript was started (%s exists)", name)
		}
	}
	if _, err := os.Stat(fakeState); err == nil {
		t.Error("ZASLON_POPUP_HOME moved the state directory")
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(r.dir), "zhome", "popup")); err != nil {
		t.Errorf("the normal state directory was not used: %v", err)
	}
}
