package uiapp

import (
	"context"
	"slices"
	"testing"

	"github.com/lukassto/zaslon/internal/uiapi"
)

func TestTryRulePassesTheCommandAfterTheEndOfFlags(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.run.reply = func(c Cmd) (Result, error) {
		if slices.Contains(c.Args, "explain") {
			return Result{Stdout: []byte(`{"schema":1,"verdict":"ask","rule":"x","reason":"r","message":""}`)}, nil
		}
		return Result{Stdout: []byte(`{"results":[]}`)}, nil
	}
	for _, cmd := range []string{"--json", "--cwd /x", "-rf build"} {
		r.run.calls = nil
		if _, err := r.b.TryRule(context.Background(), uiapi.RuleTryRequest{Text: draftOK, Command: cmd}); err != nil {
			t.Fatal(err)
		}
		seen := 0
		for _, c := range r.run.calls {
			if !slices.Contains(c.Args, "explain") {
				continue
			}
			seen++
			n := len(c.Args)
			if n < 2 || c.Args[n-2] != "--" || c.Args[n-1] != cmd {
				t.Errorf("%q: arguments %v do not end with -- and the command", cmd, c.Args)
			}
		}
		if seen == 0 {
			t.Fatalf("%q: explain was not run", cmd)
		}
	}
}
