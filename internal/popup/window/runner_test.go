package window

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/popup/conf"
	"github.com/lukassto/zaslon/internal/popup/look"
	"github.com/lukassto/zaslon/internal/popup/proc"
	"github.com/lukassto/zaslon/internal/popup/sound"
)

type fakeChild struct {
	line      string
	timedOut  bool
	code      int
	ended     bool
	stderr    string
	killed    bool
	finishRun bool
}

func (c *fakeChild) FirstLine(time.Duration) (string, bool) { return c.line, c.timedOut }
func (c *fakeChild) Finish(time.Duration) (int, bool)       { c.finishRun = true; return c.code, c.ended }
func (c *fakeChild) Kill()                                  { c.killed = true }
func (c *fakeChild) StderrText() string                     { return c.stderr }

type fakeHandle struct{}

func (fakeHandle) Poll() (int, bool)              { return 0, true }
func (fakeHandle) Wait(time.Duration) (int, bool) { return 0, true }
func (fakeHandle) ElapsedMS() int                 { return 7 }

type fakePlayer struct {
	started []string
	err     error
}

func (p *fakePlayer) Start(path string, _ float64) (sound.Handle, error) {
	p.started = append(p.started, path)
	return fakeHandle{}, p.err
}

func runnerFor(t *testing.T, child *fakeChild, player *fakePlayer, spawnErr error) (Osascript, *[]string) {
	t.Helper()
	cfg, _ := conf.Load(nil)
	tok, err := look.Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	var spawned []string
	return Osascript{
		Spawn:    func(args []string) (Child, error) { spawned = args; return child, spawnErr },
		Style:    NewStyle(cfg, tok, nil),
		StateDir: t.TempDir(), Program: "/fake/osascript",
		Sound:  func() sound.Plan { return sound.Plan{Name: "x", Path: "/x.wav", Volume: 0.5} },
		Player: player, SoundTool: "/fake/afplay",
		Process: func([]string, time.Duration) (proc.Result, error) {
			return proc.Result{Stdout: "output volume:40, input volume:50, alert volume:100, output muted:false"}, nil
		},
	}, &spawned
}

func TestAnswersMapToButtons(t *testing.T) {
	req := sampleRequest(t, true)
	tests := []struct {
		line, kind string
		minutes    int
	}{{"0", "deny", 0}, {"1", "allow_once", 0}, {"2", "allow_window", 60}, {"3", "allow_project", 60}}
	for _, tc := range tests {
		child := &fakeChild{line: tc.line, ended: true}
		r, spawned := runnerFor(t, child, &fakePlayer{}, nil)
		res := r.Ask(req, 60)
		if res.Reason != ReasonAnswered || res.Answer == nil || res.Answer.Kind != tc.kind {
			t.Fatalf("line %s: %+v", tc.line, res)
		}
		if tc.minutes != 0 && (res.Answer.Minutes == nil || *res.Answer.Minutes != tc.minutes) {
			t.Errorf("minutes = %v", res.Answer.Minutes)
		}
		if (*spawned)[0] != "/fake/osascript" || (*spawned)[1] != "-l" || (*spawned)[2] != "JavaScript" || !strings.HasSuffix((*spawned)[3], ".js") || !strings.Contains((*spawned)[4], `"timeout_marker":"timeout"`) {
			t.Errorf("spawned %v", *spawned)
		}
	}
}

func TestEveryOtherEndFailsClosed(t *testing.T) {
	req := sampleRequest(t, true)
	tests := []struct {
		name   string
		child  *fakeChild
		reason string
	}{
		{"no start in time", &fakeChild{timedOut: true}, ReasonStartTimeout},
		{"the reminder marker", &fakeChild{line: "timeout"}, ReasonTimeoutReminder},
		{"cancel", &fakeChild{line: "cancel", ended: true}, ReasonCancelled},
		{"a script that fails", &fakeChild{line: "1", ended: true, code: 1}, ReasonDialogError},
		{"a script that hangs on exit", &fakeChild{line: "1"}, ReasonDialogError},
		{"garbage", &fakeChild{line: "banana", ended: true}, ReasonDialogError},
		{"an index out of range", &fakeChild{line: "9", ended: true}, ReasonDialogError},
		{"a negative index", &fakeChild{line: "-1", ended: true}, ReasonDialogError},
		{"nothing at all", &fakeChild{line: "", ended: true}, ReasonDialogError},
	}
	for _, tc := range tests {
		r, _ := runnerFor(t, tc.child, &fakePlayer{}, nil)
		res := r.Ask(req, 60)
		if res.Answer != nil || res.Reason != tc.reason {
			t.Errorf("%s: answer %+v reason %q, want none and %q", tc.name, res.Answer, res.Reason, tc.reason)
		}
	}
}

func TestTheTimeoutMarkerWithoutAReminderIsATimeout(t *testing.T) {
	req := sampleRequest(t, true)
	req.Reminder = false
	child := &fakeChild{line: "timeout"}
	r, _ := runnerFor(t, child, &fakePlayer{}, nil)
	res := r.Ask(req, 300)
	if res.Answer != nil || res.Reason != ReasonTimeout || child.killed {
		t.Errorf("answer %+v reason %q killed %v", res.Answer, res.Reason, child.killed)
	}
	req.Reminder = true
	r, _ = runnerFor(t, &fakeChild{line: "timeout"}, &fakePlayer{}, nil)
	if res := r.Ask(req, 300); res.Reason != ReasonTimeoutReminder {
		t.Errorf("reason %q", res.Reason)
	}
}

func TestTimeoutKillsTheScriptButTheReminderIsLeftRunning(t *testing.T) {
	hung := &fakeChild{timedOut: true}
	r, _ := runnerFor(t, hung, &fakePlayer{}, nil)
	r.Ask(sampleRequest(t, true), 60)
	if !hung.killed {
		t.Error("a script that printed nothing was not killed")
	}
	reminder := &fakeChild{line: "timeout"}
	r, _ = runnerFor(t, reminder, &fakePlayer{}, nil)
	res := r.Ask(sampleRequest(t, true), 60)
	if reminder.killed || reminder.finishRun || res.ExitCode == nil {
		t.Errorf("the reminder was touched: killed %v finish %v", reminder.killed, reminder.finishRun)
	}
}

func TestSpawnFailureIsADialogError(t *testing.T) {
	r, _ := runnerFor(t, nil, &fakePlayer{}, errors.New("no such file"))
	res := r.Ask(sampleRequest(t, true), 60)
	if res.Reason != ReasonDialogError || res.Answer != nil {
		t.Errorf("res = %+v", res)
	}
}

func TestSoundStartsWithTheWindowAndIsReported(t *testing.T) {
	player := &fakePlayer{}
	r, _ := runnerFor(t, &fakeChild{line: "0", ended: true}, player, nil)
	res := r.Ask(sampleRequest(t, true), 60)
	if len(player.started) != 1 || player.started[0] != "/x.wav" {
		t.Errorf("player = %v", player.started)
	}
	if res.Sound == nil || !res.Sound.Attempted || res.Sound.SystemOutputVol == nil || *res.Sound.SystemOutputVol != 40 || res.Sound.ExitCode == nil {
		t.Errorf("report = %+v", res.Sound)
	}
	bad := &fakePlayer{err: errors.New("no afplay")}
	r, _ = runnerFor(t, &fakeChild{line: "0", ended: true}, bad, nil)
	res = r.Ask(sampleRequest(t, true), 60)
	if res.Answer == nil || res.Sound.StartError == "" {
		t.Errorf("a sound that cannot start must not stop the answer: %+v", res)
	}
}

func TestStderrKeepsNoRequestTextAndSplitsDiagnostics(t *testing.T) {
	req := sampleRequest(t, true)
	stderr := "boom git push SECRET-PAYLOAD-XYZ here\n" +
		`zaslon-popup: probe {"at_ms":250,"alpha":1,"secret":"no","frame":[1,2,3,4]}` + "\n" +
		`zaslon-popup: learn {"action":"remember","ok":false,"code":"not_valid","ms":5,"text":"no"}` + "\n" +
		`zaslon-popup: learn {"action":"rm -rf","ok":true}` + "\n"
	child := &fakeChild{line: "0", ended: true, stderr: stderr}
	r, _ := runnerFor(t, child, &fakePlayer{}, nil)
	res := r.Ask(req, 60)
	if strings.Contains(res.Stderr, "probe") || !strings.Contains(res.Stderr, "boom") {
		t.Errorf("stderr = %q", res.Stderr)
	}
	inside := res.Window["inside"].([]map[string]any)
	if len(inside) != 1 || inside[0]["at_ms"] != 250.0 || inside[0]["secret"] != nil {
		t.Errorf("probe = %v", inside)
	}
	events := res.Learn["events"].([]map[string]any)
	if len(events) != 1 || events[0]["action"] != "remember" || events[0]["code"] != "not_valid" || events[0]["text"] != nil {
		t.Errorf("learn events = %v", events)
	}
	out := CleanStderr("the "+req.Sentence+" leaked", req, "{}", 300)
	if strings.Contains(out, "sentence") || !strings.Contains(out, redacted) {
		t.Errorf("request text survived: %q", out)
	}
	if got := CleanStderr(strings.Repeat("x ", 500), req, "{}", 20); len([]rune(got)) != 20 {
		t.Errorf("not cut: %d", len([]rune(got)))
	}
}

func TestPayloadHasWhatTheScriptReads(t *testing.T) {
	cfg, _ := conf.Load(nil)
	tok, _ := look.Load(nil)
	guard := &GuardRun{Path: "/bin/zaslon", Env: map[string]string{"PATH": "/bin"}, TimeoutMS: 5000}
	p, err := BuildPayload(sampleRequest(t, true), NewStyle(cfg, tok, guard), 60, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"tokens", "return_answer", "reminder_max_minutes", "probe_ms", "input_log_max", "wait_seconds", "timeout_marker", "dry_run", "learn_run", "buttons", "reason_given", "event_file", "windows_line", "refusal"} {
		if _, ok := p[k]; !ok {
			t.Errorf("payload has no %q", k)
		}
	}
	for _, debug := range []string{"auto_close_ms", "debug_events", "headless", "render_png", "debug_skip"} {
		if _, ok := p[debug]; ok {
			t.Errorf("the hook payload carries the debug field %q", debug)
		}
	}
	q, _ := BuildPayload(sampleRequest(t, true), NewStyle(cfg, tok, nil), 60, false)
	if _, ok := q["learn_run"]; ok {
		t.Error("learn_run is set while learning is off")
	}
}

func TestScriptPathIsContentAddressedAndRepaired(t *testing.T) {
	dir := t.TempDir()
	a, err := ScriptPath(dir)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := ScriptPath(dir)
	if a != b {
		t.Error("the path changed between calls")
	}
	if err := writeFile(a, "tampered"); err != nil {
		t.Fatal(err)
	}
	if _, err := ScriptPath(dir); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, a); got == "tampered" {
		t.Error("a changed script was not restored")
	}
}
