package update

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/steps"
	"github.com/lukassto/zaslon/internal/steps/stepstest"
)

func newTestStepView(t *testing.T, rich bool) (*stepView, *bytes.Buffer, *fakeClock) {
	t.Helper()
	look, err := steps.DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	text, err := DefaultCatalogue()
	if err != nil {
		t.Fatal(err)
	}
	clock := &fakeClock{now: time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)}
	var out bytes.Buffer
	return newStepView(&out, text, look, clock, Screen{Rich: rich}), &out, clock
}

func TestStepViewDownloadProgress(t *testing.T) {
	tests := []struct {
		name        string
		done, total int64
		want        string
	}{
		{"known size", 5_100_000, 8_000_000, "  ◜ Download     ███████████░░░░░░░  64%  5.1/8.0 MB"},
		{"finished", 8_000_000, 8_000_000, "  ◜ Download     ██████████████████ 100%  8.0/8.0 MB"},
		{"more than announced", 9_000_000, 8_000_000, "  ◜ Download     ██████████████████ 100%  9.0/8.0 MB"},
		{"unknown size", 2_500_000, 0, "  ◜ Download     2.5 MB"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			sv, out, clock := newTestStepView(t, true)
			sv.Progress(tc.done, tc.total)
			sv.Begin()
			clock.now = clock.now.Add(time.Millisecond)
			sv.End()
			got := strings.Split(stepstest.Screen(out.String()), "\n")[0]
			if got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestStepViewMapsEveryStatus(t *testing.T) {
	sv, out, _ := newTestStepView(t, false)
	sv.Step(Step{Kind: StepDownload, Size: 8_000_000, Elapsed: 1200 * time.Millisecond})
	sv.Step(Step{Kind: StepSignature})
	sv.Step(Step{Kind: StepChecksum})
	sv.Step(Step{Kind: StepAttestation, Status: StepWarn, Reason: "reason.gh_missing"})
	sv.fail()
	want := stepstest.Lines(
		"  [ok]   Downloaded   8.0 MB in 1.2 s",
		"  [ok]   Signature    cosign",
		"  [ok]   Checksum     sha256",
		"  [warn] Attestation  not checked (gh is not installed)",
		"  [fail] Install      failed, the old binary is kept",
	) + "\n"
	if out.String() != want {
		t.Fatalf("got:\n%s\nwant:\n%s", out.String(), want)
	}
	sv.fail() // nothing is running any more, so nothing is written
	if out.String() != want {
		t.Fatalf("a second fail wrote more:\n%s", out.String())
	}
}
