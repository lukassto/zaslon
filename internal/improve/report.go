package improve

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/lukassto/zaslon/internal/approval"
	"github.com/lukassto/zaslon/internal/secrets"
)

// Candidate is one finding worth reporting.
type Candidate struct {
	Kind    string
	Rule    string
	Verdict string
	// Shape is anonymised.
	Shape string
	Count int
	Days  int
}

// Known tells whether the public corpus or the documented known gaps already
// hold a shape. Shapes are anonymised the same way as candidates.
type Known func(shape string) bool

// ErrKnown means the corpus or the known gaps already hold the shape.
var ErrKnown = errors.New("improve: the public corpus already has this shape")

// ErrNotShapeable means the command cannot be reduced to one plain shape.
var ErrNotShapeable = errors.New("improve: the command has no single plain shape to report")

// ErrStopped means Zaslon already asks about or denies the command.
var ErrStopped = errors.New("improve: the command is already stopped")

// Evidence is what the audit log says about one pattern of asks that ran.
type Evidence struct {
	Rule, Shape string
	Ran         int
	Days        []string
	Tainted     bool
}

// Threshold is the minimum evidence for a false alarm report.
type Threshold struct{ MinCount, MinDistinctDays int }

// Candidates merges the false alarms of all projects. A pattern needs the
// improve threshold of runs and distinct days, no tainted ask, and must not be
// known already. The shape is anonymised before the comparison.
func Candidates(groups []Evidence, th Threshold, known Known, hide []string) []Candidate {
	merged := map[string]*merge{}
	var order []string
	for _, g := range groups {
		if g.Ran == 0 {
			continue
		}
		shape := Anonymise(g.Shape, hide)
		k := g.Rule + "\x00" + shape
		m := merged[k]
		if m == nil {
			m = &merge{c: Candidate{Kind: KindFalseAlarm, Rule: g.Rule, Verdict: "ask", Shape: shape}, days: map[string]bool{}}
			merged[k] = m
			order = append(order, k)
		}
		m.add(g)
	}
	var out []Candidate
	for _, k := range order {
		if c, ok := merged[k].candidate(th, known); ok {
			out = append(out, c)
		}
	}
	return out
}

// merge adds up the evidence of one rule and anonymised shape.
type merge struct {
	c       Candidate
	days    map[string]bool
	tainted bool
}

func (m *merge) add(g Evidence) {
	m.c.Count += g.Ran
	m.tainted = m.tainted || g.Tainted
	for _, d := range g.Days {
		m.days[d] = true
	}
}

func (m *merge) candidate(th Threshold, known Known) (Candidate, bool) {
	m.c.Days = len(m.days)
	ok := !m.tainted && m.c.Count >= th.MinCount && m.c.Days >= th.MinDistinctDays && (known == nil || !known(m.c.Shape))
	return m.c, ok
}

// Missed builds the candidate for a command the person says ran although it
// looks dangerous. stopped says Zaslon already asks about or denies it, which
// leaves nothing to report. The command text is reduced to a shape here and
// never kept.
func Missed(shaper *approval.Shaper, command string, stopped bool, known Known, hide []string) (Candidate, error) {
	if stopped {
		return Candidate{}, ErrStopped
	}
	shape, ok := shaper.Shape(approval.Call{Tool: "Bash", Command: command})
	if !ok {
		return Candidate{}, ErrNotShapeable
	}
	shape = Anonymise(shape, hide)
	if known != nil && known(shape) {
		return Candidate{}, ErrKnown
	}
	return Candidate{Kind: KindMissed, Verdict: "allow", Shape: shape, Count: 1, Days: 1}, nil
}

// Anonymise generalises a shape and redacts anything secret-shaped. It is the
// only step between a local shape and a public report.
func Anonymise(shape string, hide []string) string {
	out := approval.Anonymise(shape, hide)
	redacted, _ := secrets.Redact(out)
	return redacted
}

// Report is a candidate with the facts about this installation.
type Report struct {
	Candidate
	Version, OS string
}

// Title is the issue title.
func (r Report) Title(c Config) string {
	rule := r.Rule
	if rule == "" {
		rule = c.NoRule
	}
	return strings.ReplaceAll(c.Kinds[r.Kind].Title, "{rule}", rule)
}

func (r Report) rule(c Config) string {
	if r.Rule == "" {
		return c.NoRule
	}
	return r.Rule
}

// Markdown renders the report as plain text a person can paste anywhere.
func (r Report) Markdown(c Config) string {
	var b strings.Builder
	fmt.Fprintf(&b, "### %s\n\n", r.Title(c))
	fmt.Fprintf(&b, "- Kind: %s\n- Rule: %s\n- Verdict: %s\n- Count: %d runs on %d days\n- Zaslon: %s\n- OS: %s\n\n",
		c.Kinds[r.Kind].Label, r.rule(c), r.Verdict, r.Count, r.Days, r.Version, r.OS)
	fmt.Fprintf(&b, "Command shape:\n\n```text\n%s\n```\n", r.Shape)
	return b.String()
}

// URL renders the report as a prefilled URL of the issue form. The field ids
// are those of .github/ISSUE_TEMPLATE/rule-feedback.yml. A URL that would be
// longer than the limit is an error, never a silent cut.
func (r Report) URL(c Config) (string, error) {
	q := url.Values{}
	q.Set("template", c.Issue.Template)
	q.Set("title", r.Title(c))
	q.Set("kind", c.Kinds[r.Kind].Label)
	q.Set("rule", r.rule(c))
	q.Set("verdict", r.Verdict)
	q.Set("shape", limit(r.Shape, c.Issue.MaxFieldBytes))
	q.Set("count", strconv.Itoa(r.Count)+" runs on "+strconv.Itoa(r.Days)+" days")
	q.Set("version", r.Version)
	q.Set("os", r.OS)
	out := c.Issue.BaseURL + "?" + q.Encode()
	if len(out) > c.Issue.MaxURLBytes {
		return "", errors.New("improve: the report is too long for an issue URL, paste the Markdown instead")
	}
	return out, nil
}

func limit(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
