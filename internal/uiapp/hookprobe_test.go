package uiapp

import (
	"context"
	"slices"
	"testing"
	"time"
)

func TestHookLatencyComesFromTheProbeAndIsKept(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	totals := []string{"3.40", "3.10", "4.00", "x", "3.30"}
	i := 0
	r.run.reply = func(c Cmd) (Result, error) {
		if slices.Contains(c.Args, "--timing") {
			out := "load the config: 1.00 ms\ntotal: " + totals[i%len(totals)] + " ms\n"
			if totals[i%len(totals)] == "x" {
				out = "no total here\n"
			}
			i++
			return Result{Stdout: []byte(out)}, nil
		}
		return Result{Stdout: []byte(`{"results":[]}`)}, nil
	}
	h, err := r.b.Health(context.Background())
	if err != nil || h.Latency.Samples != 4 || h.Latency.P50Ms == nil || *h.Latency.P50Ms != 3.3 {
		t.Fatalf("%+v %v", h.Latency, err)
	}
	r.validated(t, "Health", h)
	runs := len(r.run.calls)
	if _, err := r.b.Health(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, c := range r.run.calls[runs:] {
		if slices.Contains(c.Args, "--timing") {
			t.Fatalf("the probe ran again inside the cache time: %v", c.Args)
		}
	}
	r.b.deps.Now = func() time.Time { return now.Add(time.Hour) }
	before := len(r.run.calls)
	if _, err := r.b.Health(context.Background()); err != nil {
		t.Fatal(err)
	}
	probed := 0
	for _, c := range r.run.calls[before:] {
		if slices.Contains(c.Args, "--timing") {
			probed++
		}
	}
	if probed != r.b.cfg.Latency.ProbeRuns {
		t.Fatalf("after the cache time the probe runs %d times, got %d", r.b.cfg.Latency.ProbeRuns, probed)
	}
}
