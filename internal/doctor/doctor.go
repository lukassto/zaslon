package doctor

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
)

// Status is the outcome of a check.
type Status string

// Check outcomes.
const (
	OK   Status = "ok"
	Warn Status = "warn"
	Fail Status = "fail"
)

// String returns the status as it appears in reports: ok, warn or fail.
func (s Status) String() string { return string(s) }

// Result is what a check found.
type Result struct {
	Status Status `json:"status"`
	// Detail says what was found, in one or two sentences.
	Detail string `json:"detail"`
	// Fix says what to do. It is empty for most ok results.
	Fix string `json:"fix,omitempty"`
}

// Check is one health check.
type Check struct {
	ID    string
	Title string
	Run   func(ctx context.Context) Result
}

// Entry is a Result with the identity of its check.
type Entry struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Result
}

// Report is the outcome of a run.
type Report struct {
	Entries []Entry `json:"results"`
}

// Run runs the checks in order. A check that panics or returns an unknown
// status is reported as a failure: a doctor that crashes or stays silent
// would look like a healthy installation.
func Run(ctx context.Context, checks []Check) Report { return RunWith(ctx, checks, false) }

// RunWith is Run with the choice to word the texts of the doctor itself, the
// ones a crashed check reports, as marks, see [Env.MessageIDs].
func RunWith(ctx context.Context, checks []Check, messageIDs bool) Report {
	var rep Report
	for _, c := range checks {
		rep.Entries = append(rep.Entries, Entry{ID: c.ID, Title: c.Title, Result: runOne(ctx, c, messageIDs)})
	}
	return rep
}

func runOne(ctx context.Context, c Check, messageIDs bool) (res Result) {
	cfg := MustDefaults().marked(messageIDs)
	bug := func(id string, kv ...string) Result {
		return Result{Status: Fail, Detail: cfg.Text(id, kv...), Fix: cfg.Text("run.fix")}
	}
	defer func() {
		if p := recover(); p != nil {
			res = bug("run.crashed.detail", "type", fmt.Sprintf("%T", p))
		}
	}()
	if c.Run == nil {
		return bug("run.no_impl.detail")
	}
	res = c.Run(ctx)
	switch res.Status {
	case OK, Warn, Fail:
	default:
		return bug("run.bad_status.detail")
	}
	return res
}

// Counts returns how many results have each status.
func (r Report) Counts() (ok, warn, fail int) {
	for _, e := range r.Entries {
		switch e.Status {
		case OK:
			ok++
		case Warn:
			warn++
		case Fail:
			fail++
		}
	}
	return ok, warn, fail
}

// Exit codes of `zaslon doctor`.
const (
	ExitOK       = 0
	ExitWarnings = 1
	ExitFailures = 2
)

// ExitCode is 0 if all checks are ok, 1 if there are warnings and no
// failures, and 2 if any check failed.
func (r Report) ExitCode() int {
	_, warn, fail := r.Counts()
	switch {
	case fail > 0:
		return ExitFailures
	case warn > 0:
		return ExitWarnings
	}
	return ExitOK
}

// RenderText writes the report for a human. Colour is used only if color is
// true, the caller decides (terminal, NO_COLOR). Text that came from files on
// disk is stripped of control characters so a hostile settings file cannot
// move the cursor or forge a line.
func RenderText(w io.Writer, r Report, color bool) error {
	c := MustDefaults()
	var b strings.Builder
	for _, e := range r.Entries {
		b.WriteString(badge(&c, e.Status, color) + " " + clean(e.Title) + ": " + clean(e.Detail) + "\n")
		if e.Fix != "" {
			b.WriteString(c.Text("render.fix") + clean(e.Fix) + "\n")
		}
	}
	b.WriteString("\n" + SummaryLine(r) + "\n")
	if _, err := io.WriteString(w, b.String()); err != nil {
		return fmt.Errorf("write the report: %w", err)
	}
	return nil
}

// SummaryLine is the counts of a report in one line, such as "12 ok, 1
// warning, 0 failures". A renderer of its own uses it so that the wording lives
// in one place.
func SummaryLine(r Report) string {
	c := MustDefaults()
	ok, warn, fail := r.Counts()
	return c.Text("render.summary",
		"ok", strconv.Itoa(ok),
		"warn", strconv.Itoa(warn), "warn_word", plural(&c, warn, "word.warning", "word.warnings"),
		"fail", strconv.Itoa(fail), "fail_word", plural(&c, fail, "word.failure", "word.failures"))
}

// SummaryCompact is SummaryLine without the parts that are zero: "24 ok",
// "23 ok, 1 warning", "22 ok, 1 warning, 1 failure". The ok part always stays.
func SummaryCompact(r Report) string {
	c := MustDefaults()
	ok, warn, fail := r.Counts()
	parts := []string{c.Text("render.part_ok", "count", strconv.Itoa(ok))}
	if warn > 0 {
		parts = append(parts, c.Text("render.part_warn", "count", strconv.Itoa(warn), "word", plural(&c, warn, "word.warning", "word.warnings")))
	}
	if fail > 0 {
		parts = append(parts, c.Text("render.part_fail", "count", strconv.Itoa(fail), "word", plural(&c, fail, "word.failure", "word.failures")))
	}
	return strings.Join(parts, c.Text("render.parts_sep"))
}

// Clean is the text of a check made safe for a terminal: one line, free of
// control and bidirectional characters. Text that came from files on disk goes
// through it before a renderer prints it.
func Clean(s string) string { return clean(s) }

func plural(c *Config, n int, one, many string) string {
	if n == 1 {
		return c.Text(one)
	}
	return c.Text(many)
}

func badge(c *Config, s Status, color bool) string {
	label := c.Text("badge." + string(s))
	if !color {
		return label
	}
	code := map[Status]string{OK: "32", Warn: "33", Fail: "31"}[s]
	return "\x1b[" + code + "m" + label + "\x1b[0m"
}

// hostile reports characters that could move the cursor, hide text or forge a
// line: controls, bidirectional controls and zero-width characters.
func hostile(r rune) bool {
	ranges := [][2]rune{{0, 0x1f}, {0x7f, 0x9f}, {0x200b, 0x200f}, {0x202a, 0x202e}, {0x2066, 0x2069}}
	return slices.ContainsFunc(ranges, func(rg [2]rune) bool { return r >= rg[0] && r <= rg[1] })
}

// clean keeps text on one line and free of control characters.
func clean(s string) string {
	return strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if hostile(r) {
			return ' '
		}
		return r
	}, s)), " ")
}

// jsonReport is the stable machine format.
type jsonReport struct {
	Results  []Entry     `json:"results"`
	Summary  jsonSummary `json:"summary"`
	ExitCode int         `json:"exit_code"`
}

type jsonSummary struct {
	OK   int `json:"ok"`
	Warn int `json:"warn"`
	Fail int `json:"fail"`
}

// RenderJSON writes the report as indented JSON.
func RenderJSON(w io.Writer, r Report) error {
	ok, warn, fail := r.Counts()
	out := jsonReport{Results: r.Entries, Summary: jsonSummary{ok, warn, fail}, ExitCode: r.ExitCode()}
	if out.Results == nil {
		out.Results = []Entry{}
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(out); err != nil {
		return fmt.Errorf("write the report: %w", err)
	}
	return nil
}
