package notifydigest

import (
	"sort"
	"time"

	"github.com/lukassto/zaslon/internal/approval"
	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/notify"
)

// Input is what a digest is built from.
type Input struct {
	Entries   []audit.Entry
	Approvals []approval.Approval
	// Suggestions is the number of open learn suggestions, counted by the caller.
	Suggestions int
	// End is the end of the period. The period before it has the same length.
	End time.Time
}

// Build counts the verdicts of the period and of the one before it. A period is
// whole calendar days on the clock of End, so a change of the clock for summer
// time moves no entry from one week to the other by an hour. Only "pre" entries
// that were enforced count: a monitored entry only says what would have applied.
func Build(cfg notify.Config, in Input) notify.DigestData {
	days := cfg.Digest.WindowDays
	start := in.End.AddDate(0, 0, -days)
	prevStart := in.End.AddDate(0, 0, -2*days)
	d := notify.DigestData{Days: days}
	rules := map[string]int{}
	for _, e := range in.Entries {
		add(&d, e, window{start, prevStart, in.End}, rules)
	}
	d.TopRules = top(rules, cfg.Digest.TopRules)
	d.NewApprovals, d.ExpiredApprovals = approvals(in.Approvals, start, in.End)
	d.Suggestions = in.Suggestions
	return d
}

// window holds the edges of the period and of the one before it.
type window struct{ start, prevStart, end time.Time }

// add puts one entry into the period it belongs to, if any.
func add(d *notify.DigestData, e audit.Entry, w window, rules map[string]int) {
	if e.Event != "pre" || e.Monitored {
		return
	}
	t, err := time.Parse(time.RFC3339Nano, e.Time)
	if err != nil {
		return
	}
	switch {
	case !t.Before(w.start) && t.Before(w.end):
		count(e, &d.Allow, &d.Ask, &d.Deny)
		countRule(e, rules)
	case !t.Before(w.prevStart) && t.Before(w.start):
		count(e, &d.PrevAllow, &d.PrevAsk, &d.PrevDeny)
	}
}

// countRule counts the rule of an entry that asked or denied.
func countRule(e audit.Entry, rules map[string]int) {
	if (e.Verdict == "ask" || e.Verdict == "deny") && e.Rule != "" {
		rules[e.Rule]++
	}
}

func count(e audit.Entry, allow, ask, deny *int) {
	switch e.Verdict {
	case "allow":
		*allow++
	case "ask":
		*ask++
	case "deny":
		*deny++
	}
}

// top returns the n most frequent rules, ties by name.
func top(m map[string]int, n int) []notify.RuleCount {
	out := make([]notify.RuleCount, 0, len(m))
	for r, c := range m {
		out = append(out, notify.RuleCount{Rule: r, Count: c})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Rule < out[j].Rule
	})
	if len(out) > n {
		out = out[:n]
	}
	return out
}

// approvals counts the approvals created and the ones that ended inside the
// period. A scoped release is an approval too and counts like the others.
func approvals(list []approval.Approval, start, end time.Time) (created, expired int) {
	in := func(t time.Time) bool { return !t.Before(start) && t.Before(end) }
	for _, a := range list {
		if t, err := time.Parse(time.RFC3339, a.Created); err == nil && in(t) {
			created++
		}
		if t, ok := a.ExpiresAt(); ok && in(t) {
			expired++
		}
	}
	return created, expired
}
