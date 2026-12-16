package uiapp

import (
	"context"
	"regexp"
	"strconv"
	"time"
)

// timingTotal reads the total line of `zaslon doctor --timing`.
var timingTotal = regexp.MustCompile(`total: ([0-9]+(?:\.[0-9]+)?) ms`)

// probeHook measures how long the guard takes from start-up to its first
// verdict, by running `zaslon doctor --timing` a few times. The hook writes no
// timing of its own, and a figure of the real thing beats an empty field. The
// samples are kept for the configured time, so opening the Overview does not
// start a run each time. A run that fails adds no sample.
func (b *Backend) probeHook(ctx context.Context) []float64 {
	b.probe.mu.Lock()
	defer b.probe.mu.Unlock()
	now := b.deps.Now()
	if b.probe.samples != nil && now.Sub(b.probe.at) < time.Duration(b.cfg.Latency.CacheSeconds)*time.Second {
		return b.probe.samples
	}
	samples := []float64{}
	for range b.cfg.Latency.ProbeRuns {
		res, err := b.run(ctx, Cmd{Args: []string{"doctor", "--timing"}})
		if err != nil || res.Exit != 0 {
			continue
		}
		if m := timingTotal.FindSubmatch(res.Stdout); m != nil {
			if v, err := strconv.ParseFloat(string(m[1]), 64); err == nil {
				samples = append(samples, v)
			}
		}
	}
	// Nothing measured is not kept: the next call tries again.
	if len(samples) > 0 {
		b.probe.at, b.probe.samples = now, samples
	}
	return samples
}
