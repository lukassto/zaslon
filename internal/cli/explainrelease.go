package cli

import (
	"github.com/lukassto/zaslon/internal/app"
	"github.com/lukassto/zaslon/internal/config"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/taint"
)

// explainRelease says when an active scoped release would lower the ask that
// was just explained, and which one. It asks the same code the hook asks, with
// the clock, the working directory (--cwd) and the session (--session) of the
// explain call. A session release matches only with --session.
func (c explainCmd) explainRelease(cfg config.Config, judge app.Judge, call policy.Call, d policy.Decision, st taint.State) {
	if d.Verdict != policy.Ask {
		return
	}
	a := c.hookApprovals(cfg)
	if a == nil || a.Source == nil {
		return
	}
	list, err := a.Source.List()
	if err != nil {
		return
	}
	if found, ok := a.Release(judge, list, call, d, st); ok {
		c.printf(c.Out, "cli.explain.release", "id", found.ID, "scope", found.Release.Scope(), "what", releaseWhat(*found.Release), "expires", found.Expires, "rule", d.RuleID)
	}
}
