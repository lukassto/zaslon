package cli

import (
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/app"
)

func TestDoctorTimingPrintsPhases(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.env.Engine = func(in EngineInput) (app.Judge, error) {
		in.Timing("tables")
		in.Timing("built-in rules")
		return h.judge, nil
	}
	if code := h.run("doctor", "--timing"); code != ExitOK {
		t.Fatalf("exit %d, stderr %q", code, h.errb.String())
	}
	h.mustContain("stdout", h.out.String(), "load the config: ", "tables: ", "built-in rules: ", "first verdict: ", "total: ")
	if strings.Contains(h.out.String(), "ok ") && strings.Contains(h.out.String(), "FAIL") {
		t.Error("--timing must not run the checks")
	}
}
