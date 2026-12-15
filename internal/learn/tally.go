package learn

import (
	"sort"
	"time"

	"github.com/lukassto/zaslon/internal/approval"
	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/toolclass"
)

// Group is the evidence for one pattern: asks of one rule with one shape in
// one project.
type Group struct {
	Rule, Shape, Project string
	// Asked counts the asks, Ran the asks that were followed by a run.
	Asked, Ran int
	// Days are the distinct UTC days (YYYY-MM-DD) of the runs, sorted.
	Days []string
	// Tainted is true when any ask of the group came from a tainted session.
	Tainted     bool
	First, Last time.Time
}

type key struct{ rule, shape, project string }

// runKey pairs a pre entry with its post entry. The session is part of it, so
// two sessions cannot borrow each other's runs.
type runKey struct{ session, toolUse string }

// Tally groups the asks of the log. Guard rules are left out here (the ask of an unlisted tool is evidence for a classification, not a guard rule), so no later
// step can propose them. Monitored entries are left out, they were not asked, and so are redirected ones: the person saw the rewritten command, not the original.
func Tally(entries []audit.Entry, cfg Config, ac approval.Config, now time.Time) []Group {
	ran := map[runKey]bool{}
	for _, e := range entries {
		if e.Event == "post" && e.ToolUse != "" {
			ran[runKey{e.Session, e.ToolUse}] = true
		}
	}
	tl := tally{groups: map[key]*Group{}, days: map[key]map[string]bool{}}
	cutoff := now.AddDate(0, 0, -cfg.WindowDays)
	for _, e := range entries {
		if t, ok := askTime(e, cutoff, ac); ok {
			tl.add(e, t, e.ToolUse != "" && ran[runKey{e.Session, e.ToolUse}])
		}
	}
	return tl.result()
}

// askTime returns the time of an entry that counts as an ask of the window.
func askTime(e audit.Entry, cutoff time.Time, ac approval.Config) (time.Time, bool) {
	if !countsAsAsk(e, ac) {
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339Nano, e.Time)
	return t, err == nil && !t.Before(cutoff)
}

// countsAsAsk says whether an entry is an ask that can become evidence, apart
// from its age.
func countsAsAsk(e audit.Entry, ac approval.Config) bool {
	return e.Event == "pre" && e.Verdict == "ask" && !e.Monitored && e.Rewrite == "" && e.Shape != "" && e.Project != "" && (ac.Eligible(e.Rule) || e.Rule == toolclass.RuleUnknownTool)
}

// tally collects the groups while the log is walked.
type tally struct {
	groups map[key]*Group
	days   map[key]map[string]bool
}

func (tl *tally) add(e audit.Entry, t time.Time, ran bool) {
	k := key{e.Rule, e.Shape, e.Project}
	g := tl.groups[k]
	if g == nil {
		g = &Group{Rule: e.Rule, Shape: e.Shape, Project: e.Project, First: t, Last: t}
		tl.groups[k], tl.days[k] = g, map[string]bool{}
	}
	g.Asked++
	g.Tainted = g.Tainted || e.Tainted
	if ran {
		g.Ran++
		tl.days[k][t.UTC().Format(time.DateOnly)] = true
	}
	if t.Before(g.First) {
		g.First = t
	}
	if t.After(g.Last) {
		g.Last = t
	}
}

// result returns the groups, the most run first.
func (tl *tally) result() []Group {
	out := make([]Group, 0, len(tl.groups))
	for k, g := range tl.groups {
		for d := range tl.days[k] {
			g.Days = append(g.Days, d)
		}
		sort.Strings(g.Days)
		out = append(out, *g)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Ran != out[j].Ran {
			return out[i].Ran > out[j].Ran
		}
		return out[i].Rule+out[i].Shape+out[i].Project < out[j].Rule+out[j].Shape+out[j].Project
	})
	return out
}
