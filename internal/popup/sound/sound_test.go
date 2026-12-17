//go:build !windows

// The popup runs on macOS. Its runtime tests need a POSIX host (/bin/sh, flock,
// executable scripts); on Windows the popup refuses to run, see store/sys_other.go.

package sound

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/popup/assets"
	"github.com/lukassto/zaslon/internal/popup/look"
	"github.com/lukassto/zaslon/internal/popup/proc"
)

type clock struct{ now float64 }

func (c *clock) read() float64 { return c.now }

func planner(t *testing.T, s look.Sound) (Planner, *clock, string) {
	t.Helper()
	dir := t.TempDir()
	sys := t.TempDir()
	if err := os.WriteFile(filepath.Join(sys, "Ping.aiff"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	c := &clock{now: 5000}
	return Planner{Dir: dir, Sound: s, Clock: c.read, SystemSounds: sys}, c, sys
}

func klar() look.Sound {
	return look.Sound{Files: []string{assets.SoundDefault}, Volume: 0.5, MinGapSeconds: 20}
}

func TestFirstPopupPlaysThePackagedSound(t *testing.T) {
	p, _, _ := planner(t, klar())
	plan := p.Next(false)
	if !plan.Plays() || plan.Volume != 0.5 || filepath.Base(plan.Path) != "klar.wav" {
		t.Fatalf("plan = %+v", plan)
	}
	if raw, err := os.ReadFile(plan.Path); err != nil || string(raw) != string(assets.KlarWAV) {
		t.Errorf("the packaged sound was not written intact: %v", err)
	}
}

func TestGapRuleSilencesABurstAndStillCountsSilentPopups(t *testing.T) {
	p, c, _ := planner(t, klar())
	p.Next(false)
	c.now += 10
	if plan := p.Next(false); plan.Skipped != SkipGap || plan.SinceLast == nil || *plan.SinceLast != 10 {
		t.Errorf("second popup: %+v", plan)
	}
	c.now += 15 // 15 s after the silent one: still within the gap, because silent popups count
	if plan := p.Next(false); plan.Skipped != SkipGap {
		t.Errorf("third popup: %+v", plan)
	}
	c.now += 21
	if plan := p.Next(false); !plan.Plays() {
		t.Errorf("after the gap: %+v", plan)
	}
	c.now += 1
	if plan := p.Next(true); !plan.Plays() {
		t.Errorf("ignoreGap: %+v", plan)
	}
}

func TestRotationAdvancesOnlyWhenPlayed(t *testing.T) {
	s := look.Sound{Files: []string{"Ping", assets.SoundDefault}, Volume: 1, MinGapSeconds: 0, Rotate: true}
	p, _, _ := planner(t, s)
	first, second, third := p.Next(false), p.Next(false), p.Next(false)
	if first.Name != "Ping" || second.Name != assets.SoundDefault || third.Name != "Ping" {
		t.Errorf("rotation: %s %s %s", first.Name, second.Name, third.Name)
	}
	if filepath.Base(first.Path) != "Ping.aiff" {
		t.Errorf("a system sound name must resolve to its aiff file: %s", first.Path)
	}
}

func TestReasonsForSilence(t *testing.T) {
	tests := []struct {
		name string
		s    look.Sound
		want string
	}{
		{"empty list", look.Sound{Volume: 1}, SkipSilent},
		{"empty name", look.Sound{Files: []string{""}, Volume: 1}, SkipSilent},
		{"missing file", look.Sound{Files: []string{"/no/such/file.wav"}, Volume: 1}, SkipMissing},
		{"unknown system name", look.Sound{Files: []string{"NoSuchSound"}, Volume: 1}, SkipMissing},
		{"volume zero", look.Sound{Files: []string{assets.SoundDefault}, Volume: 0}, SkipVolume},
	}
	for _, tc := range tests {
		p, _, _ := planner(t, tc.s)
		if got := p.Next(false).Skipped; got != tc.want {
			t.Errorf("%s: skipped %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestIsFileName(t *testing.T) {
	for name, want := range map[string]bool{"": false, "Ping": false, "Ping.aiff": true, "sounds/x": true, "/abs/x": true, "x.WAV": true, "x.txt": false} {
		if IsFileName(name) != want {
			t.Errorf("IsFileName(%q) != %v", name, want)
		}
	}
}

func fakeTool(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "tool")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestAfplayRunsTheToolWithVolumeAndPath(t *testing.T) {
	out := filepath.Join(t.TempDir(), "args")
	tool := fakeTool(t, `echo "$@" > `+out)
	h, err := Afplay{Program: tool, Now: time.Now}.Start("/tmp/a.wav", 0.5)
	if err != nil {
		t.Fatal(err)
	}
	code, ended := h.Wait(5 * time.Second)
	if !ended || code != 0 {
		t.Fatalf("wait = %d %v", code, ended)
	}
	if raw, _ := os.ReadFile(out); string(raw) != "-v 0.5 /tmp/a.wav\n" {
		t.Errorf("args = %q", raw)
	}
	if _, err := (Afplay{Program: "/no/such/afplay", Now: time.Now}).Start("/x", 1); err == nil {
		t.Error("a missing tool did not fail")
	}
	failing := fakeTool(t, "exit 3")
	h, _ = Afplay{Program: failing, Now: time.Now}.Start("/x", 1)
	if code, ended := h.Wait(5 * time.Second); !ended || code != 3 {
		t.Errorf("exit code = %d %v", code, ended)
	}
}

func TestAfplayThatHangsIsKilledAfterTheWait(t *testing.T) {
	h, err := Afplay{Program: fakeTool(t, "sleep 30"), Now: time.Now}.Start("/x", 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, ended := h.Wait(100 * time.Millisecond); ended {
		t.Error("a sleeping player reported an end")
	}
}

func TestStartReportsAFailureToStartAndSkips(t *testing.T) {
	_, report := Start(Plan{Skipped: SkipGap}, nil, "/afplay")
	if report.Attempted || report.Skipped != SkipGap {
		t.Errorf("report = %+v", report)
	}
	h, report := Start(Plan{Name: "x", Path: "/x", Volume: 1}, Afplay{Program: "/no/such/afplay", Now: time.Now}, "/afplay")
	if h != nil || report.StartError == "" {
		t.Errorf("report = %+v", report)
	}
}

func TestReadSystemVolume(t *testing.T) {
	run := func(out string, code int) proc.Runner {
		return func([]string, time.Duration) (proc.Result, error) { return proc.Result{Code: code, Stdout: out}, nil }
	}
	r := &Report{}
	ReadSystemVolume(r, run("output volume:35, input volume:50, alert volume:100, output muted:true", 0), "osa", time.Second)
	if r.SystemOutputVol == nil || *r.SystemOutputVol != 35 || r.SystemMuted == nil || !*r.SystemMuted || !r.Muted() {
		t.Errorf("report = %+v", r)
	}
	r = &Report{}
	ReadSystemVolume(r, run("output volume:missing value, output muted:missing value", 0), "osa", time.Second)
	if r.SystemOutputVol != nil || r.SystemMuted != nil {
		t.Errorf("missing values were read: %+v", r)
	}
	r = &Report{}
	ReadSystemVolume(r, run("output volume:35", 1), "osa", time.Second)
	if r.SystemOutputVol != nil {
		t.Error("a failing tool was read")
	}
}
