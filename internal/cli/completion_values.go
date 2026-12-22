package cli

import (
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/taint"
)

// maxSessions caps the sessions that completion offers: the newest ones are
// the ones a person wants to clear.
const maxSessions = 20

// The value lists below fail quiet: a broken or missing store gives no
// candidates, never an error on the terminal in the middle of a line.

// sessionCandidates are the short ids of the taint sessions, newest first.
// The short form is enough because commands take the first digits of a hash.
func (c completeCmd) sessionCandidates() []candidate {
	res, err := c.resolve(nil)
	if err != nil {
		return nil
	}
	dir, err := c.stateDir(res.Config)
	if err != nil {
		return nil
	}
	store, err := taint.Open(dir, taint.WithDecay(res.Config.TaintDecay()))
	if err != nil {
		return nil
	}
	entries, err := store.List()
	if err != nil {
		return nil
	}
	var out []candidate
	for _, e := range entries {
		if len(e.ID) < shortID || len(out) == maxSessions {
			continue
		}
		out = append(out, candidate{e.ID[:shortID], humanDuration(max(c.Now().Sub(e.Modified), 0)) + " " + projectLabel(e)})
	}
	return out
}

// grantCandidates are the ids of the grants that are still active.
func (c completeCmd) grantCandidates() []candidate {
	cfg := c.guardConfig()
	gc, err := c.grantConfig()
	if err != nil {
		return nil
	}
	store, err := c.grantStore(cfg, gc)
	if err != nil {
		return nil
	}
	list, err := store.List()
	if err != nil {
		return nil
	}
	now := c.Now()
	var out []candidate
	for _, g := range list {
		if g.Active(now) {
			out = append(out, candidate{g.ID, c.tilde(g.Scope.Dir)})
		}
	}
	return out
}

// ruleCandidates are the ids of the built-in rules.
func ruleCandidates() []candidate {
	ids, err := policy.BuiltinRuleIDs()
	if err != nil {
		return nil
	}
	out := make([]candidate, 0, len(ids))
	for _, id := range ids {
		out = append(out, candidate{Value: id})
	}
	return out
}
