package learn

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"

	"github.com/lukassto/zaslon/internal/approval"
	"github.com/lukassto/zaslon/internal/toolclass"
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
	// Class is set for the suggestion to classify a tool that tools.yml does
	// not list: the class word of the shape. Such a suggestion is no approval
	// and no allow, see [toolclass].
	Class string
}

// Held is a pattern that ran after an ask but lacks evidence.
type Held struct {
	Rule, Shape, Project string
	Ran, Days            int
	// Reason is "count", "days", "tainted", "varies" or "unfit".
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
	// HeldVaries: an unlisted tool was called with more than one shape in the
	// project, so no single class describes it.
	HeldVaries = "varies"
	// HeldUnfit: the input of an unlisted tool fits no class.
	HeldUnfit = "unfit"
)

// SuggestionID is the stable id of a pattern, so `learn --apply ID` finds it again.
func SuggestionID(rule, shape, project string, n int) string {
	sum := sha256.Sum256([]byte(strings.Join([]string{rule, shape, project}, "\x00")))
	return hex.EncodeToString(sum[:])[:n]
}

// Suggest turns the groups of one project set into suggestions. A pattern
// needs [Config.MinCount] runs on [Config.MinDistinctDays] distinct days and
// no ask from a tainted session. The scope is the exact rule, never the pack:
// a wider scope is a decision for the person. The asks of an unlisted tool
// follow the same thresholds, and a tool that was called with more than one
// shape in a project is held back.
func Suggest(groups []Group, cfg Config, ac approval.Config) Result {
	var res Result
	varies := variesByTool(groups)
	for _, g := range groups {
		if g.Ran == 0 {
			continue
		}
		if reason := holdReason(g, cfg, varies); reason != "" {
			res.Held = append(res.Held, Held{g.Rule, g.Shape, g.Project, g.Ran, len(g.Days), reason})
			continue
		}
		if len(res.Suggestions) >= cfg.MaxSuggestions {
			continue
		}
		s := Suggestion{
			ID:    SuggestionID(g.Rule, g.Shape, g.Project, cfg.IDLength),
			Scope: approval.Scope{Kind: approval.KindRule, Value: g.Rule},
			Shape: g.Shape, Project: g.Project, Ran: g.Ran, Days: len(g.Days),
			First: g.First, Last: g.Last, TTL: ac.Expiry.Default, Learned: ac.LearnedExpiry.Default,
		}
		if g.Rule == toolclass.RuleUnknownTool {
			s.Class, s.TTL, s.Learned = ClassOf(g.Shape), 0, 0
		}
		res.Suggestions = append(res.Suggestions, s)
	}
	return res
}

// holdReason says why a group is not suggested yet, or "" when it is.
func holdReason(g Group, cfg Config, varies map[toolProject]bool) string {
	switch {
	case g.Tainted:
		return HeldTainted
	case g.Rule == toolclass.RuleUnknownTool && ClassOf(g.Shape) == toolclass.ShapeOther:
		return HeldUnfit
	case g.Rule == toolclass.RuleUnknownTool && varies[toolProject{ToolOf(g.Shape), g.Project}]:
		return HeldVaries
	case g.Ran < cfg.MinCount:
		return HeldCount
	case len(g.Days) < cfg.MinDistinctDays:
		return HeldDays
	}
	return ""
}

// toolProject names one unlisted tool in one project.
type toolProject struct{ tool, project string }

// variesByTool finds the unlisted tools that asked with more than one shape
// in a project. Every ask counts, run or not: a call the person refused still
// shows that the tool sends input the other calls do not.
func variesByTool(groups []Group) map[toolProject]bool {
	shapes := map[toolProject]int{}
	for _, g := range groups {
		if g.Rule == toolclass.RuleUnknownTool {
			shapes[toolProject{ToolOf(g.Shape), g.Project}]++
		}
	}
	out := map[toolProject]bool{}
	for k, n := range shapes {
		out[k] = n > 1
	}
	return out
}

// ClassOf returns the class word of the shape of an unlisted tool: the last
// word, after the tool name.
func ClassOf(shape string) string {
	_, class, _ := strings.Cut(shape, " ")
	return class
}
