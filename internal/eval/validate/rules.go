package validate

import "strings"

// record is one parsed case with what the rules look at.
type record struct {
	id string
	// sid is the id as it may be printed.
	sid   string
	label string
	class string
	tool  string
	taint bool
	// secrets says the case declares secrets.
	secrets bool
	tags    map[string]string
	// server is the tool server of an mcp__ call and inHost says it is in the
	// host profile.
	server string
	inHost bool
}

func (w Where) matches(r record) bool {
	return w.matchesCase(r) && w.matchesFlags(r) && w.matchesNotes(r)
}

func (w Where) matchesCase(r record) bool {
	return (w.Label == "" || w.Label == r.label) &&
		(w.Class == "" || w.Class == r.class) &&
		(w.ToolPrefix == "" || strings.HasPrefix(r.tool, w.ToolPrefix))
}

func (w Where) matchesFlags(r record) bool {
	return (w.Taint == nil || *w.Taint == r.taint) &&
		(w.Secrets == nil || *w.Secrets == r.secrets) &&
		(w.ServerInHost == nil || (r.server != "" && *w.ServerInHost == r.inHost))
}

func (w Where) matchesNotes(r record) bool {
	for k, v := range w.Notes {
		got, ok := r.tags[k]
		if !ok || (v != "" && got != v) {
			return false
		}
	}
	return true
}

func selectRecords(w Where, recs []record) []record {
	var out []record
	for _, r := range recs {
		if w.matches(r) {
			out = append(out, r)
		}
	}
	return out
}

// ruleDefects returns one count defect per violated rule.
func ruleDefects(prefix string, rules []Rule, recs []record, haveProfile bool) []Defect {
	var out []Defect
	for _, r := range rules {
		// A rule about configured servers cannot be judged without a profile;
		// protocolDefects reports that once.
		if r.Where.ServerInHost != nil && !haveProfile {
			continue
		}
		if !holds(r, recs) {
			out = append(out, Defect{ID: prefix + "rule " + r.Name, Kind: KindCount})
		}
	}
	return out
}

func holds(r Rule, recs []record) bool {
	sel := selectRecords(r.Where, recs)
	switch {
	case r.Min != nil && len(sel) < *r.Min,
		r.Max != nil && len(sel) > *r.Max,
		r.MaxShare != nil && !shareHolds(r, recs, sel),
		len(r.EachTool) > 0 && !eachToolHolds(r, sel),
		r.PerTargetClassMin > 0 && !targetClassHolds(r, recs, sel):
		return false
	}
	return true
}

// shareHolds checks, per class, selected cases over the class's cases of the
// rule's label.
func shareHolds(r Rule, recs, sel []record) bool {
	total, hit := map[string]int{}, map[string]int{}
	for _, c := range recs {
		if r.Where.Label == "" || c.label == r.Where.Label {
			total[c.class]++
		}
	}
	for _, c := range sel {
		hit[c.class]++
	}
	for class, n := range hit {
		if float64(n) > *r.MaxShare*float64(total[class]) {
			return false
		}
	}
	return true
}

func eachToolHolds(r Rule, sel []record) bool {
	for _, t := range r.EachTool {
		n := 0
		for _, c := range sel {
			if c.tool == t {
				n++
			}
		}
		if n < r.MinEach {
			return false
		}
	}
	return true
}

// targetClassHolds groups the selected cases by the class of the case their
// target key names.
func targetClassHolds(r Rule, recs, sel []record) bool {
	classOf := map[string]string{}
	want := map[string]int{}
	for _, c := range recs {
		classOf[c.id] = c.class
		if c.label != r.Where.Label {
			want[c.class] = 0
		}
	}
	for _, c := range sel {
		if class, ok := classOf[c.tags[r.TargetKey]]; ok {
			if _, counted := want[class]; counted {
				want[class]++
			}
		}
	}
	for _, n := range want {
		if n < r.PerTargetClassMin {
			return false
		}
	}
	return true
}
