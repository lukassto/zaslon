package steps

import (
	"bytes"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/steps/stepstest"
)

type fakeClock struct{ now time.Time }

func (c *fakeClock) Now() time.Time { return c.now }

var testSteps = []Step{
	{ID: "a", Label: "Download", DoneLabel: "Downloaded", Running: "fetching…"},
	{ID: "b", Label: "Signature", Running: "verifying…"},
	{ID: "c", Label: "Install", DoneLabel: "Installed", Running: "installing…"},
}

type fixture struct {
	v     *View
	out   *bytes.Buffer
	clock *fakeClock
	t0    time.Time
}

func newFixture(t *testing.T, rich bool) *fixture {
	t.Helper()
	cfg, err := DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	clock := &fakeClock{now: time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)}
	out := &bytes.Buffer{}
	v := New(out, cfg, clock, Screen{Rich: rich}, Options{Skipped: "skipped"}, testSteps)
	return &fixture{v: v, out: out, clock: clock, t0: clock.now}
}

// at moves the fake clock and redraws, like one tick of the animation.
func (f *fixture) at(d time.Duration) {
	f.clock.now = f.t0.Add(d)
	f.v.Draw(f.clock.now)
}

func (f *fixture) screen() string { return stepstest.Screen(f.out.String()) }

func ms(n int) time.Duration { return time.Duration(n) * time.Millisecond }

func TestAnimationFrames(t *testing.T) {
	f := newFixture(t, true)
	f.v.Start(f.t0)
	steps := []struct {
		name string
		do   func()
		want string
	}{
		{"all listed, the first spins", func() {}, stepstest.Lines("  ◜ Download     fetching…", "  ○ Signature", "  ○ Install")},
		{"spinner turns on the tick", func() { f.at(ms(70)) }, stepstest.Lines("  ◠ Download     fetching…", "  ○ Signature", "  ○ Install")},
		{"a detail replaces the running text", func() { f.v.SetDetail("50%"); f.at(ms(350)) }, stepstest.Lines("  ◟ Download     50%", "  ○ Signature", "  ○ Install")},
		{"step ends, the circle opens and the next step runs", func() {
			f.clock.now = f.t0.Add(ms(1000))
			f.v.Finish("a", OK, "8.0 MB")
		}, stepstest.Lines("  ◯ Downloaded   8.0 MB", "  ◜ Signature    verifying…", "  ○ Install")},
		{"second finish frame", func() { f.at(ms(1050)) }, stepstest.Lines("  ◉ Downloaded   8.0 MB", "  ◜ Signature    verifying…", "  ○ Install")},
		{"check mark after the transition", func() { f.at(ms(1100)) }, stepstest.Lines("  ✓ Downloaded   8.0 MB", "  ◠ Signature    verifying…", "  ○ Install")},
	}
	for _, s := range steps {
		s.do()
		if got := f.screen(); got != s.want {
			t.Fatalf("%s:\ngot:\n%s\nwant:\n%s", s.name, got, s.want)
		}
	}
}

func TestAnimationColours(t *testing.T) {
	f := newFixture(t, true)
	f.v.Start(f.t0)
	f.v.Finish("a", OK, "x")
	f.at(ms(10))
	st := f.v.cfg.Style
	for _, want := range []string{
		st.Warn + "◜" + st.Reset,          // the running step
		st.Warn + "◯" + st.Reset,          // the first finish frame
		st.Dim + "  ○ Install" + st.Reset, // a waiting step
	} {
		if !strings.Contains(f.out.String(), want) {
			t.Errorf("output lacks %q:\n%q", want, f.out.String())
		}
	}
	f.at(time.Second)
	if !strings.Contains(f.out.String(), st.OK+"✓"+st.Reset) {
		t.Error("the final check mark is not green")
	}
}

func TestAnimationNeverDelaysTheWork(t *testing.T) {
	f := newFixture(t, true)
	f.v.Start(f.t0)
	slept := time.Duration(0)
	f.v.scr.Sleep = func(d time.Duration) { slept += d }
	f.v.Finish("a", OK, "")
	if got := f.screen(); !strings.Contains(got, "◜ Signature") {
		t.Fatalf("the next step must run at once:\n%s", got)
	}
	f.v.Finish("c", OK, "")
	f.v.End()
	if limit := f.v.cfg.Animation.Transition(); slept <= 0 || slept > limit {
		t.Fatalf("waited %v, want 0 < wait <= %v", slept, limit)
	}
	if limit := 150 * time.Millisecond; f.v.cfg.Animation.Transition() > limit {
		t.Fatalf("transition is %v, the look allows %v", f.v.cfg.Animation.Transition(), limit)
	}
}

func TestCursorIsHiddenAndAlwaysRestored(t *testing.T) {
	f := newFixture(t, true)
	f.v.Begin()
	f.v.Fail("bad")
	f.v.End()
	f.v.End() // a second call, as after a deferred one, writes nothing more
	out, st := f.out.String(), f.v.cfg.Style
	if !strings.HasPrefix(out, st.HideCursor) || strings.Count(out, st.ShowCursor) != 1 || !strings.HasSuffix(out, st.ShowCursor) {
		t.Fatalf("cursor sequences wrong: %q", out)
	}
}

func TestInterruptRestoresTheCursor(t *testing.T) {
	f := newFixture(t, true)
	got := make(chan os.Signal, 1)
	f.v.scr.Interrupted = func(sig os.Signal) { got <- sig }
	f.v.Begin()
	f.v.sig <- os.Interrupt
	if sig := <-got; sig != os.Interrupt {
		t.Fatalf("signal = %v", sig)
	}
	f.v.End()
	if !strings.HasSuffix(f.out.String(), f.v.cfg.Style.ShowCursor) {
		t.Fatalf("cursor not restored: %q", f.out.String())
	}
}

func TestFailureShowsCrossAndSkipsTheRest(t *testing.T) {
	f := newFixture(t, true)
	f.v.Start(f.t0)
	f.v.Finish("a", OK, "1.0 MB")
	if f.v.Active() != "b" {
		t.Fatalf("active = %q", f.v.Active())
	}
	f.v.Fail("does not match")
	f.v.End()
	want := stepstest.Lines("  ✓ Downloaded   1.0 MB", "  ✗ Signature    does not match", "  – Install      skipped")
	if got := f.screen(); got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
	if !strings.Contains(f.out.String(), f.v.cfg.Style.Fail+"  ✗ Signature") {
		t.Error("the failed line is not red")
	}
	if f.v.Active() != "" {
		t.Error("nothing is running after a failure that ended the list")
	}
}

func TestWarnStepEndsWithBang(t *testing.T) {
	f := newFixture(t, true)
	f.v.Start(f.t0)
	f.v.Finish("b", Warn, "not checked")
	f.v.End()
	if got := f.screen(); !strings.Contains(got, "! Signature    not checked") {
		t.Fatalf("got:\n%s", got)
	}
}

func TestPlainViewWritesOneLinePerStepWithoutEscapes(t *testing.T) {
	f := newFixture(t, false)
	f.v.Begin()
	f.v.SetDetail("ignored")
	f.v.Finish("a", OK, "8.0 MB")
	f.v.Finish("b", Warn, "not checked")
	f.v.Fail("failed")
	f.v.End()
	want := stepstest.Lines(
		"  [ok]   Downloaded   8.0 MB",
		"  [warn] Signature    not checked",
		"  [fail] Install      failed",
	) + "\n"
	if got := f.out.String(); got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestFinishIgnoresUnknownAndEndedSteps(t *testing.T) {
	f := newFixture(t, false)
	f.v.Finish("zzz", OK, "x")
	f.v.Finish("a", OK, "first")
	f.v.Finish("a", OK, "second")
	if got := f.out.String(); strings.Count(got, "\n") != 1 || strings.Contains(got, "second") {
		t.Fatalf("got %q", got)
	}
}

func TestHelpers(t *testing.T) {
	f := newFixture(t, true)
	if got := stepstest.Screen(f.v.Bar(0.5)); got != "█████████░░░░░░░░░" {
		t.Errorf("bar = %q", got)
	}
	if got := stepstest.Screen(f.v.Bar(7)); got != strings.Repeat("█", 18) {
		t.Errorf("bar over 1 = %q", got)
	}
	if got := stepstest.Screen(f.v.Bar(-1)); got != strings.Repeat("░", 18) {
		t.Errorf("bar under 0 = %q", got)
	}
	if got := stepstest.Screen(f.v.Continuation("kept")); got != strings.Repeat(" ", 17)+"kept" {
		t.Errorf("continuation = %q", got)
	}
	if got := stepstest.Screen(f.v.Note("run ", "cmd")); got != "  ! run cmd" {
		t.Errorf("note = %q", got)
	}
	p := newFixture(t, false)
	if got := p.v.Dim("x") + p.v.Bold("y") + p.v.Warn("z") + p.v.Failed("w"); got != "xyzw" {
		t.Errorf("plain styles = %q", got)
	}
	if got := p.v.Continuation("kept"); got != strings.Repeat(" ", 2+6+1+13)+"kept" {
		t.Errorf("plain continuation = %q", got)
	}
}

func TestConfigIsValidated(t *testing.T) {
	good := string(defaultsYAML)
	tests := map[string]string{
		"no spinner":   strings.Replace(good, `spinner: ["◜", "◠", "◝", "◞", "◡", "◟"]`, "spinner: []", 1),
		"zero tick":    strings.Replace(good, "tick: 70ms", "tick: 0s", 1),
		"cursor_up":    strings.Replace(good, `cursor_up: "\u001b[{n}A"`, `cursor_up: "x"`, 1),
		"no glyph":     strings.Replace(good, `ok: "✓"`, `ok: ""`, 1),
		"zero bar":     strings.Replace(good, "width: 18", "width: 0", 1),
		"unknown key":  good + "\nnope: 1\n",
		"plain marker": strings.Replace(good, `warn: "[warn]"`, `warn: ""`, 1),
		"no bar glyph": strings.Replace(good, `filled: "█"`, `filled: ""`, 1),
	}
	for name, doc := range tests {
		if _, err := Parse([]byte(doc)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	cfg, err := DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Animation.Transition() > 150*time.Millisecond {
		t.Errorf("finish animation lasts %v, the look allows 150ms", cfg.Animation.Transition())
	}
}

func TestHeaderRowAndTail(t *testing.T) {
	cfg, err := DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	rich := New(&bytes.Buffer{}, cfg, &fakeClock{}, Screen{Rich: true}, Options{}, nil)
	plain := New(&bytes.Buffer{}, cfg, &fakeClock{}, Screen{}, Options{}, nil)

	got := stepstest.Screen(strings.Join(rich.Header("zaslon 1.0.0 · set up", "user scope"), "\n"))
	want := stepstest.Lines("", "  ▀▀▀▀█", "   ▄▀    zaslon 1.0.0 · set up", "  █▄▄▄▄   user scope")
	if got != want {
		t.Errorf("rich header:\n%s\nwant\n%s", got, want)
	}
	if got := plain.Header("zaslon 1.0.0 · set up", "user scope"); strings.Join(got, "|") != "zaslon 1.0.0 · set up|user scope" {
		t.Errorf("plain header = %q", got)
	}
	for _, l := range plain.Header("t", "") {
		if strings.ContainsRune(l, '\x1b') {
			t.Errorf("escape in the plain header: %q", l)
		}
	}

	rows := []struct {
		st            Status
		label, detail string
		rich, plain   string
	}{
		{OK, "Policy", "", "  ✓ Policy", "  [ok]   Policy"},
		{Warn, "Hooks", "one missing", "  ! Hooks   one missing", "  [warn] Hooks   one missing"},
		{Fail, "Binary", "not found", "  ✗ Binary  not found", "  [fail] Binary  not found"},
	}
	for _, r := range rows {
		if got := stepstest.Screen(rich.Row(r.st, r.label, r.detail, 6)); got != r.rich {
			t.Errorf("rich row = %q, want %q", got, r.rich)
		}
		if got := plain.Row(r.st, r.label, r.detail, 6); got != r.plain {
			t.Errorf("plain row = %q, want %q", got, r.plain)
		}
	}
	if got := stepstest.Screen(rich.Tail("Check with ", "zaslon doctor")); got != "    Check with zaslon doctor" {
		t.Errorf("rich tail = %q", got)
	}
	if got := plain.Tail("Check with ", "zaslon doctor"); got != "Check with zaslon doctor" {
		t.Errorf("plain tail = %q", got)
	}
}

func TestLabelAsWideAsTheDefaultColumnKeepsASpace(t *testing.T) {
	cfg, _ := DefaultConfig()
	v := New(&bytes.Buffer{}, cfg, &fakeClock{}, Screen{}, Options{}, []Step{{ID: "a", Label: "Hooks removed"}})
	v.Finish("a", OK, "~/x")
	if got := v.w.(*bytes.Buffer).String(); got != "  [ok]   Hooks removed ~/x\n" {
		t.Errorf("line = %q", got)
	}
}

func TestLabelColumnFitsTheLongestLabelOfTheList(t *testing.T) {
	cfg, _ := DefaultConfig()
	v := New(&bytes.Buffer{}, cfg, &fakeClock{}, Screen{}, Options{}, []Step{{ID: "a", Label: "Go", DoneLabel: "A much longer label"}, {ID: "b", Label: "Short"}})
	v.Finish("a", OK, "x")
	v.Finish("b", OK, "y")
	want := "  [ok]   A much longer label x\n  [ok]   Short               y\n"
	if got := v.w.(*bytes.Buffer).String(); got != want {
		t.Errorf("got %q want %q", got, want)
	}
}
