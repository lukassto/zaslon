package update

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/steps/stepstest"
)

// envRenderDir names a directory to write real renderings of the update into,
// for a person to look at. Without it the test does nothing.
const envRenderDir = "UPDATE_RENDER_DIR"

func TestWriteRenderings(t *testing.T) {
	dir := os.Getenv(envRenderDir)
	if dir == "" || runtime.GOOS == "windows" {
		t.Skip(envRenderDir + " is not set")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	setup := func(f *fixture) {
		f.current = "0.3.1"
		f.apiSize, f.version = 8_000_000, "0.4.0"
		f.publish()
		f.notes = renderNotes
		f.clock.step = 600 * time.Millisecond
		f.look.Animation.Tick = time.Hour
		home, _ := filepath.EvalSymlinks(f.dir)
		f.screen.Home = home
		withDoctor(f, doctorReply{out: report("a=ok")}, doctorReply{out: report("a=ok", "host.sandbox=warn"), code: 1})
	}
	f := newFixture(t, linux)
	setup(f)
	out, err := f.run("--yes")
	if err != nil {
		t.Fatalf("plain run: %v\n%s", err, out)
	}
	write("plain.txt", out)

	f = newFixture(t, linux)
	setup(f)
	f.screen.Rich = true
	out, err = f.run("--yes")
	if err != nil {
		t.Fatalf("rich run: %v\n%s", err, out)
	}
	write("tty.txt", stepstest.Screen(out)+"\n")

	f = newFixture(t, linux)
	setup(f)
	f.screen.Width = 60
	out, err = f.run("--notes")
	if err != nil {
		t.Fatalf("notes: %v\n%s", err, out)
	}
	write("notes.txt", out)
	write("frames.txt", renderFrames(t))
}

const renderNotes = `## [0.4.0](https://github.com/lukassto/zaslon/compare/v0.3.1...v0.4.0) (2026-12-20)

### Features

* **popup:** show the reason of an ask beside the command ([#41](https://github.com/lukassto/zaslon/issues/41)) ([a1b2c3d](https://github.com/lukassto/zaslon/commit/a1b2c3d4))
* **cli:** calm update output with a progress bar and notes on request ([#44](https://github.com/lukassto/zaslon/issues/44)) ([b2c3d4e](https://github.com/lukassto/zaslon/commit/b2c3d4e5))
* **rules:** a rule pack for terraform state commands that is long enough to be cut at the width of a narrow terminal ([#45](https://github.com/lukassto/zaslon/issues/45))

### Bug Fixes

* **hook:** keep the verdict when the host closes stdin early ([#42](https://github.com/lukassto/zaslon/issues/42)) ([c3d4e5f](https://github.com/lukassto/zaslon/commit/c3d4e5f6))
`

// renderFrames captures intermediate frames of the live step list at fixed
// times of a fake clock, the way a terminal would show them (final screen of
// each moment, without escape sequences).
func renderFrames(t *testing.T) string {
	t.Helper()
	var b strings.Builder
	moments := func(title string, fail bool) {
		sv, out, clock := newTestStepView(t, true)
		t0 := clock.now
		sv.Start(t0)
		frame := func(label string, at time.Duration) {
			clock.now = t0.Add(at)
			sv.Draw(clock.now)
			text := stepstest.Screen(out.String())
			rows := strings.Split(text, "\n")
			n := len(stepOrder())
			fmt.Fprintf(&b, "%s (%d ms)\n%s\n\n", label, at.Milliseconds(), strings.Join(rows[max(len(rows)-n, 0):], "\n"))
		}
		fmt.Fprintf(&b, "=== %s ===\n\n", title)
		frame("start, the download runs", 0)
		sv.Progress(2_000_000, 8_000_000)
		frame("download at 25 percent", 700*time.Millisecond)
		sv.Progress(5_100_000, 8_000_000)
		frame("download at 64 percent", 1_050*time.Millisecond)
		clock.now = t0.Add(1_700 * time.Millisecond)
		sv.Step(Step{Kind: StepDownload, Size: 8_000_000, Elapsed: 1_700 * time.Millisecond})
		frame("download ends, the circle opens, the signature runs", 1_700*time.Millisecond)
		frame("50 ms later, the circle fills", 1_750*time.Millisecond)
		frame("100 ms later, the check mark", 1_800*time.Millisecond)
		if fail {
			clock.now = t0.Add(2_400 * time.Millisecond)
			sv.fail()
			frame("the signature does not match, the rest is skipped", 2_400*time.Millisecond)
			return
		}
		clock.now = t0.Add(2_400 * time.Millisecond)
		sv.Step(Step{Kind: StepSignature})
		frame("signature ends, the checksum runs", 2_400*time.Millisecond)
		clock.now = t0.Add(3_000 * time.Millisecond)
		sv.Step(Step{Kind: StepChecksum})
		sv.Step(Step{Kind: StepAttestation, Status: StepWarn, Reason: "reason.gh_missing"})
		frame("the attestation was not run, it ends with a note", 3_020*time.Millisecond)
	}
	moments("a good run", false)
	moments("a failed signature", true)
	return b.String()
}
