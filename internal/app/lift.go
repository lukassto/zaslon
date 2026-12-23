package app

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/lukassto/zaslon/internal/hook"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/taint"
)

// maxLiftSessionID bounds the session id that is written into the command of
// the hint. A host id is a UUID or a short token.
const maxLiftSessionID = 128

// heldByTaint reports whether the taint of the session, or a secret that the
// session read, is why the call got an ask or a deny. Only those answers carry
// the hint that tells the owner how to lift the taint.
func heldByTaint(d policy.Decision) bool {
	if d.Verdict != policy.Ask && d.Verdict != policy.Deny {
		return false
	}
	switch d.RuleID {
	case ruleProvenance, ruleSessionSecretEgress, ruleFingerprintUnavailable:
		return true
	}
	return slices.ContainsFunc(d.Trace, func(s policy.Step) bool {
		return s.Matched && s.RuleID == policy.RuleTaintGate
	})
}

// liftText is the line for the agent that names the exact command the owner
// runs in their own terminal. The agent cannot run it: the self-protection
// rule `zaslon-taint-clear` denies `zaslon taint clear` inside a session. A
// session id that could not be typed safely gives the command without an id,
// which asks the owner on the terminal.
//
// A call that the owner can release alone names that command first, with the
// short id, and the clear command second as the broad option.
func (e *Evaluator) liftText(session, releaseID string) string {
	if !safeSessionID(session) {
		if releaseID != "" {
			return e.d.Msg.Text("app.lift.hint_release_pick", "id", releaseID)
		}
		return e.d.Msg.Text("app.lift.hint_pick")
	}
	if releaseID != "" {
		return e.d.Msg.Text("app.lift.hint_release", "id", releaseID, "session", session)
	}
	return e.d.Msg.Text("app.lift.hint", "session", session)
}

// safeSessionID reports whether id can stand in a shell command word without
// quoting: letters, digits and . _ : - only, and not starting with a dash.
func safeSessionID(id string) bool {
	if id == "" || len(id) > maxLiftSessionID || id[0] == '-' {
		return false
	}
	for _, r := range id {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '_', r == ':', r == '-':
		default:
			return false
		}
	}
	return true
}

// blocked records that a call of the session was held back by its taint, so
// the owner can find the session in `zaslon taint list`. A failure is reported
// and never changes the verdict.
func (e *Evaluator) blocked(session string) {
	e.report(e.d.Taint.Block(session))
}

// projectMark tells the taint store which project the session works in.
func (e *Evaluator) projectMark(in hook.Input) []taint.MarkOption {
	dir := e.d.Call.ProjectDir
	if dir == "" {
		dir = in.Cwd
	}
	name := filepath.Base(strings.TrimRight(dir, `/\`))
	if dir == "" || name == "." || name == string(filepath.Separator) || name == "" {
		return nil
	}
	return []taint.MarkOption{taint.WithProject(name)}
}
