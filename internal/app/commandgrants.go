package app

import (
	"time"

	"github.com/lukassto/zaslon/internal/approval"
	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/grant"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/slashpath"
	"github.com/lukassto/zaslon/internal/taint"
)

// CommandGrants lowers an ask about a shell command to an allow for a command
// grant of the owner. It is only built while the owner's switch
// grant.commands_enabled is on, and it checks the switch again. It is the
// narrowest lowering the guard has: it never acts on a deny, a locked rule, a
// rule that [approval.Config.ReleaseEligible] refuses (the guard's own rules,
// credentials and secrets, the engine's answers), a tainted session, a
// subagent, a call that may reach the guard, a call that taint or provenance
// held back, or a call outside the project of the grant.
type CommandGrants struct {
	// Enabled is the owner's switch. False means the grants are not even read.
	Enabled bool
	Config  grant.Config
	// Rules holds the exclusion lists shared with approvals and releases.
	Rules  approval.Config
	Source GrantSource
	Shaper *approval.Shaper
	Now    func() time.Time
	// OnUse is told of every use, with the grant id and a hash of the command.
	// It must not change the answer.
	OnUse func(GrantUse)
	// OnError receives the reason the grants could not be read.
	OnError func(error)
}

// commandGrantResult is what [Evaluator.applyCommandGrant] found out.
type commandGrantResult struct {
	// ID is the id of the grant that lowered the verdict, or "".
	ID string
}

// applyCommandGrant lowers an ask to an allow when an active command grant
// covers the call. Any doubt leaves the ask in place.
func (e *Evaluator) applyCommandGrant(call policy.Call, d policy.Decision, st taint.State, lowered bool) (policy.Decision, commandGrantResult) {
	cg := e.d.CommandGrants
	if cg == nil || !cg.eligible(e, call, d, st, lowered) {
		return d, commandGrantResult{}
	}
	list, err := cg.Source.List()
	if err != nil {
		if cg.OnError != nil {
			cg.OnError(err)
		}
		return d, commandGrantResult{}
	}
	if !hasCommandGrant(list) {
		return d, commandGrantResult{}
	}
	q := grant.CommandQuery{Rule: d.RuleID, Project: call.ProjectDir, Command: call.Command}
	if shape, ok := cg.Shaper.Shape(approval.Call{Tool: call.Tool, Command: call.Command}); ok {
		q.Shape = shape
	}
	g, ok := cg.Config.MatchCommand(list, q, cg.Now())
	if !ok {
		return d, commandGrantResult{}
	}
	if cg.OnUse != nil {
		cg.OnUse(GrantUse{Grant: g.ID, Rule: d.RuleID, PathSHA256: audit.HashInput([]byte(call.Command))})
	}
	d.Verdict = policy.Allow
	return d, commandGrantResult{ID: g.ID}
}

// eligible says that a call is of the kind a command grant may lower, before
// the grants are read.
func (cg *CommandGrants) eligible(e *Evaluator, call policy.Call, d policy.Decision, st taint.State, lowered bool) bool {
	if !cg.ready() || lowered || !cg.lowerable(d, st, call) || !e.tools.shell(call.Tool) || call.Command == "" {
		return false
	}
	if !slashpath.Rooted(call.ProjectDir) || (call.Cwd != "" && !slashpath.Inside(call.Cwd, call.ProjectDir)) {
		return false
	}
	// A judge that cannot report a footprint cannot say that the call stays away
	// from the guard, so nothing is lowered.
	f, ok := footprintOf(e.d.Judge, call)
	return ok && !cg.Rules.TouchesGuard(f)
}

// ready says that the switch is on and every part is there.
func (cg *CommandGrants) ready() bool {
	return cg.Enabled && cg.Source != nil && cg.Shaper != nil && cg.Now != nil
}

// lowerable says that the verdict, the rule and the session allow a lowering.
func (cg *CommandGrants) lowerable(d policy.Decision, st taint.State, call policy.Call) bool {
	if d.Verdict != policy.Ask || d.Locked || st.Tainted || call.Subagent() || heldByTaint(d) {
		return false
	}
	return cg.Rules.ReleaseEligible(d.RuleID)
}

func hasCommandGrant(list []grant.Grant) bool {
	for _, g := range list {
		if g.IsCommand() {
			return true
		}
	}
	return false
}
