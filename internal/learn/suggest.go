package learn

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"

	"github.com/lukassto/zaslon/internal/approval"
)

// Suggestion is a proposed approval with the evidence behind it.
type Suggestion struct {
	ID      string
	Scope   approval.Scope
	Shape   string
	Project string
	// Ran is the number of runs after an ask, Days the number of distinct days.
	Ran, Days   int
	First, Last time.Time
	// TTL is the proposed lifetime, the default of the approval config.
	TTL time.Duration
	// Learned is the lifetime of a learned approval made from it, the default
	// of [approval.Config.LearnedExpiry].
	Learned time.Duration
}

// Held is a pattern that ran after an ask but lacks evidence.
type Held struct {
	Rule, Shape, Project string
	Ran, Days            int
	// Reason is "count", "days" or "tainted".
	Reason string
}

// Result is the outcome of [Suggest].
type Result struct {
	Suggestions []Suggestion
	Held        []Held
}

// Hold reasons.
const (
	HeldCount   = "count"
	HeldDays    = "days"
	HeldTainted = "tainted"
)

// SuggestionID is the stable id of a pattern, so `learn --apply ID` finds it again.
func SuggestionID(rule, shape, project string, n int) string {
	sum := sha256.Sum256([]byte(strings.Join([]string{rule, shape, project}, "\x00")))
	return hex.EncodeToString(sum[:])[:n]
}

// Suggest turns the groups of one project set into suggestions. A pattern
// needs [Config.MinCount] runs on [Config.MinDistinctDays] distinct days and
// no ask from a tainted session. The scope is the exact rule, never the pack:
// a wider scope is a decision for the person.
func Suggest(groups []Group, cfg Config, ac approval.Config) Result {
	var res Result
	for _, g := range groups {
		if g.Ran == 0 {
			continue
		}
		reason := ""
		switch {
		case g.Tainted:
			reason = HeldTainted
		case g.Ran < cfg.MinCount:
			reason = HeldCount
		case len(g.Days) < cfg.MinDistinctDays:
			reason = HeldDays
		}
		if reason != "" {
			res.Held = append(res.Held, Held{g.Rule, g.Shape, g.Project, g.Ran, len(g.Days), reason})
			continue
		}
		if len(res.Suggestions) >= cfg.MaxSuggestions {
			continue
		}
		res.Suggestions = append(res.Suggestions, Suggestion{
			ID:    SuggestionID(g.Rule, g.Shape, g.Project, cfg.IDLength),
			Scope: approval.Scope{Kind: approval.KindRule, Value: g.Rule},
			Shape: g.Shape, Project: g.Project, Ran: g.Ran, Days: len(g.Days),
			First: g.First, Last: g.Last, TTL: ac.Expiry.Default, Learned: ac.LearnedExpiry.Default,
		})
	}
	return res
}
