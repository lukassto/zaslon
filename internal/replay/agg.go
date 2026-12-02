package replay

import (
	"math"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"
)

type (
	ruleKey  struct{ rule, verdict string }
	shapeKey struct{ shape, rule, verdict string }
	transKey struct{ from, to string }
)

// aggregator folds decisions into counters of bounded size.
type aggregator struct {
	cfg     Config
	redact  func(string) string
	v       Verdicts
	calls   int
	rules   map[ruleKey]int
	shapes  map[shapeKey]int
	dropped int

	cmp *cmpAgg
}

type cmpAgg struct {
	v        Verdicts
	rules    map[ruleKey]int
	trans    map[transKey]int
	examples []DiffExample
	changed  int
}

func newAggregator(c Config, redact func(string) string, compare bool) *aggregator {
	a := &aggregator{cfg: c, redact: redact, rules: map[ruleKey]int{}, shapes: map[shapeKey]int{}}
	if compare {
		a.cmp = &cmpAgg{rules: map[ruleKey]int{}, trans: map[transKey]int{}}
	}
	return a
}

var spaceRun = regexp.MustCompile(`\s+`)

// add counts one call. second is nil without --compare.
func (a *aggregator) add(c Call, d Decision, second *Decision) {
	a.calls++
	a.v.add(d.Verdict)
	countRule(a.rules, d)
	a.keepShape(c, d)
	if second == nil || a.cmp == nil {
		return
	}
	a.cmp.v.add(second.Verdict)
	countRule(a.cmp.rules, *second)
	if second.Verdict == d.Verdict && second.Rule == d.Rule {
		return
	}
	a.cmp.changed++
	if second.Verdict != d.Verdict {
		a.cmp.trans[transKey{d.Verdict, second.Verdict}]++
	}
	if len(a.cmp.examples) < a.cfg.Limits.MaxCompareExamples && second.Verdict != d.Verdict {
		a.cmp.examples = append(a.cmp.examples, DiffExample{
			Shape: a.shape(c), From: d.Verdict, To: second.Verdict, FromRule: d.Rule, ToRule: second.Rule,
		})
	}
}

func countRule(m map[ruleKey]int, d Decision) {
	if d.Rule == "" && d.Verdict == VerdictAllow {
		return
	}
	m[ruleKey{d.Rule, d.Verdict}]++
}

// keepShape counts the shape of a call that would interrupt, up to the
// limit. Allowed calls are not kept: their shapes are the bulk of a history
// and nothing reports them.
func (a *aggregator) keepShape(c Call, d Decision) {
	if d.Verdict == VerdictAllow {
		return
	}
	k := shapeKey{a.shape(c), d.Rule, d.Verdict}
	if _, ok := a.shapes[k]; !ok && len(a.shapes) >= a.cfg.Limits.MaxShapes {
		a.dropped++
		return
	}
	a.shapes[k]++
}

// shape is the redacted one line form of a call. The redactor runs first, on
// the raw text, so that a secret split by the generalisation below cannot
// slip through.
func (a *aggregator) shape(c Call) string {
	text := a.redact(primary(c.Input, a.cfg.ShapeFields))
	text = a.generalise(text, c.Project)
	text = strings.TrimSpace(spaceRun.ReplaceAllString(text, " "))
	if utf8.RuneCountInString(text) > a.cfg.Limits.MaxShapeRunes {
		text = string([]rune(text)[:a.cfg.Limits.MaxShapeRunes]) + "..."
	}
	return c.Tool + ": " + text
}

func primary(in map[string]any, fields []string) string {
	for _, f := range fields {
		if s, ok := in[f].(string); ok && s != "" {
			return s
		}
	}
	return ""
}

// generalise replaces the project directory and any home directory with
// placeholders, so a shape means the same on every machine.
func (a *aggregator) generalise(s, project string) string {
	if project != "" && project != string(filepath.Separator) {
		s = strings.ReplaceAll(s, project, a.cfg.ProjectPlaceholder)
	}
	for _, re := range a.cfg.homeRE {
		s = re.ReplaceAllString(s, a.cfg.HomePlaceholder)
	}
	return s
}

func (a *aggregator) report(agent string, files, sessions, skipped, top int) Report {
	r := Report{
		Agent: agent, Files: files, Sessions: sessions, Calls: a.calls, SkippedLines: skipped,
		Verdicts: a.v, Rules: sortedRules(a.rules), ShapesDropped: a.dropped,
	}
	r.TopAsked = a.topShapes(VerdictAsk, top)
	r.Stopped = a.topShapes(VerdictDeny, top)
	if a.calls > 0 {
		r.AskPer100 = per100(a.v.Ask, a.calls)
		r.DenyPer100 = per100(a.v.Deny, a.calls)
	}
	if sessions > 0 {
		r.AskPerSession = math.Round(float64(a.v.Ask)/float64(sessions)*10) / 10
	}
	if a.cmp != nil {
		r.Compare = &Comparison{
			Verdicts: a.cmp.v, Rules: sortedRules(a.cmp.rules), Changed: a.cmp.changed,
			Transitions: sortedTransitions(a.cmp.trans), Examples: a.cmp.examples,
		}
	}
	return r
}

func per100(n, total int) float64 { return math.Round(float64(n)/float64(total)*1000) / 10 }

func (a *aggregator) topShapes(verdict string, top int) []Shape {
	var out []Shape
	for k, n := range a.shapes {
		if k.verdict == verdict {
			out = append(out, Shape{Shape: k.shape, Rule: k.rule, Count: n})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Shape < out[j].Shape
	})
	return out[:min(top, len(out))]
}

func sortedRules(m map[ruleKey]int) []RuleCount {
	out := make([]RuleCount, 0, len(m))
	for k, n := range m {
		out = append(out, RuleCount{Rule: k.rule, Verdict: k.verdict, Count: n})
	}
	slices.SortFunc(out, func(x, y RuleCount) int {
		if x.Count != y.Count {
			return y.Count - x.Count
		}
		return strings.Compare(x.Rule+x.Verdict, y.Rule+y.Verdict)
	})
	return out
}

func sortedTransitions(m map[transKey]int) []Transition {
	out := make([]Transition, 0, len(m))
	for k, n := range m {
		out = append(out, Transition{From: k.from, To: k.to, Count: n})
	}
	slices.SortFunc(out, func(x, y Transition) int {
		if x.Count != y.Count {
			return y.Count - x.Count
		}
		return strings.Compare(x.From+x.To, y.From+y.To)
	})
	return out
}
