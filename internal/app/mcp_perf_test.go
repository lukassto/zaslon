package app

import (
	"context"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/secrets"
)

// bestOf returns the fastest of rounds runs of n calls, per call.
func bestOf(rounds, n int, fn func()) time.Duration {
	best := time.Duration(1<<63 - 1)
	for range rounds {
		start := time.Now()
		for range n {
			fn()
		}
		if d := time.Since(start) / time.Duration(n); d < best {
			best = d
		}
	}
	return best
}

// TestMCPGuardCostRatio keeps the guard cheap compared with the same
// evaluator without it. Tools the guard does not care about must stay within a
// small factor of the baseline (the baseline is a fake judge, so the guard is
// the only real work). An MCP call, which reads the pin file and scans the
// input, gets a larger but bounded factor and an absolute ceiling.
func TestMCPGuardCostRatio(t *testing.T) {
	guarded, _ := mcpRig(t, testMCPPolicy)
	plain := newRig(t)
	ctx := context.Background()
	read := input(t, `{"hook_event_name":"PreToolUse","session_id":"s","cwd":"/work/proj","tool_name":"Read","tool_input":{"file_path":"/work/proj/a.go"}}`)
	bash := input(t, `{"hook_event_name":"PreToolUse","session_id":"s","cwd":"/work/proj","tool_name":"Bash","tool_input":{"command":"go test ./... && git status"}}`)
	call := input(t, `{"hook_event_name":"PreToolUse","session_id":"s","cwd":"/work/proj","tool_name":"mcp__github__get_issue","tool_input":{"number":1,"repo":"o/r"}}`)
	guarded.post(t, "mcp__github__get_issue", `{"number":1,"repo":"o/r"}`, `{}`)

	for _, tc := range []struct {
		name  string
		in    func() bool
		ratio float64
	}{
		{"read", func() bool { return guarded.ev.PreToolUse(ctx, read).Verdict == "allow" }, 3},
		{"bash without install words", func() bool { return guarded.ev.PreToolUse(ctx, bash).Verdict == "allow" }, 3},
	} {
		var base time.Duration
		in := read
		if tc.name != "read" {
			in = bash
		}
		base = bestOf(3, 100, func() { plain.ev.PreToolUse(ctx, in) })
		got := bestOf(3, 100, func() { tc.in() })
		if float64(got) > tc.ratio*float64(base)+float64(20*time.Microsecond) {
			t.Errorf("%s: guarded %v per call, baseline %v", tc.name, got, base)
		}
	}
	// The secret scan is the one real cost of an MCP call, so the scan of the
	// same input alone is the baseline: the rest (policy, pins, audit) may add
	// a small factor and a fixed amount.
	scan := bestOf(3, 100, func() { secrets.Redact(`{"number":1,"repo":"o/r"}`) })
	if got := bestOf(3, 100, func() { guarded.ev.PreToolUse(ctx, call) }); float64(got) > 5*float64(scan)+float64(500*time.Microsecond) {
		t.Errorf("mcp call: %v per call, scan alone %v", got, scan)
	}
}
