package cmdsummary

import (
	"regexp"
	"strconv"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/lukassto/zaslon/internal/shell"
	"github.com/lukassto/zaslon/internal/textcat"
)

// stepSeparator joins the steps of a summary.
const stepSeparator = " · "

// ellipsis marks text that was cut.
const ellipsis = "…"

// cannotRead is the text when even the tables of the summary do not load.
const cannotRead = "a command Zaslon cannot read"

// Summarizer builds summaries. It is safe for concurrent use. The tables are
// loaded on the first call, so a hook call that never asks pays nothing.
type Summarizer struct {
	wrappers func() []byte

	once sync.Once
	an   *shell.Analyzer
	d    *data
	t    *textcat.Catalog
	err  error
}

// New returns a Summarizer. wrappers returns the user's table of extra shell
// wrappers (see [shell.Options]) and may be nil.
func New(wrappers func() []byte) *Summarizer { return &Summarizer{wrappers: wrappers} }

func (s *Summarizer) init() {
	s.once.Do(func() {
		s.d, s.t, s.err = loadData()
		if s.err != nil {
			return
		}
		var w []byte
		if s.wrappers != nil {
			w = s.wrappers()
		}
		s.an, s.err = shell.New(shell.Options{Wrappers: w})
		if s.err != nil {
			// A wrapper table that does not load must not hide the command: the
			// summary falls back to the built-in table.
			s.an, s.err = shell.New(shell.Options{})
		}
	})
}

// Summarize returns the summary of command, aiming at limit runes. The command
// must already be redacted. The result has no line break. Steps that are
// dangerous are never cut, so the result can be longer than limit.
func (s *Summarizer) Summarize(command string, limit int) string {
	segs := s.Segments(command, limit)
	texts := make([]string, len(segs))
	for i, sg := range segs {
		texts[i] = sg.Text
	}
	return strings.Join(texts, stepSeparator)
}

// redactionRe finds the label that secrets.Redact leaves for a secret.
var redactionRe = regexp.MustCompile(`\[REDACTED:[^\]]*\]`)

// Segments is Summarize with the weight of every segment kept, for a caller
// that renders the dangerous ones differently. The texts joined with " · " are
// the summary. A blank command has no segments.
func (s *Summarizer) Segments(command string, limit int) []Segment {
	s.init()
	if s.err != nil || s.an == nil {
		return []Segment{{Text: cannotRead, Weight: Danger}}
	}
	if strings.TrimSpace(command) == "" {
		return nil
	}
	// A redaction label holds spaces, so it would fall apart into several
	// words. It is swapped for one word and put back when text is shown.
	var labels []string
	masked := redactionRe.ReplaceAllStringFunc(command, func(m string) string {
		labels = append(labels, m)
		return "ZREDACTED" + strconv.Itoa(len(labels)-1) + "X"
	})
	r := &run{d: s.d, t: s.t, labels: labels}
	an := s.an.Analyze(masked)
	if an.Unparseable || an.Obscured || len(an.Commands) == 0 {
		return []Segment{{Text: r.unreadable(masked), Weight: Danger}}
	}
	for i := range an.Commands {
		r.add(&an.Commands[i])
	}
	return r.fit(limit)
}

// step is one part of a summary.
type step struct {
	text   string
	weight Weight
	// filters, with pipeline, merge the output filters of one pipeline into one
	// step.
	filters  []string
	pipeline int
}

// run is the state of one Summarize call.
type run struct {
	d      *data
	t      *textcat.Catalog
	labels []string
	steps  []step
}

func (r *run) push(st step) { r.steps = append(r.steps, st) }

func (r *run) text(id string, kv ...string) string { return r.t.Text(id, kv...) }

var labelWordRe = regexp.MustCompile(`ZREDACTED(\d+)X`)

// disp makes text from the command fit for a line: redaction labels back in,
// one line, single spaces.
func (r *run) disp(s string) string {
	s = labelWordRe.ReplaceAllStringFunc(s, func(m string) string {
		i, err := strconv.Atoi(labelWordRe.FindStringSubmatch(m)[1])
		if err != nil || i >= len(r.labels) {
			return m
		}
		return r.labels[i]
	})
	return strings.Join(strings.FieldsFunc(s, func(c rune) bool { return unicode.IsSpace(c) || unicode.IsControl(c) }), " ")
}

// short is disp with a long word cut in the middle, so that both the start and
// the end of a path stay readable.
func (r *run) short(s string) string {
	s = r.disp(s)
	limit := r.d.Limits.OperandRunes
	n := utf8.RuneCountInString(s)
	if n <= limit {
		return s
	}
	rs := []rune(s)
	head := limit * 2 / 5
	tail := limit - head - 1
	return string(rs[:head]) + ellipsis + string(rs[n-tail:])
}

func cutRunes(s string, limit int) string {
	if utf8.RuneCountInString(s) <= limit {
		return s
	}
	return string([]rune(s)[:limit]) + ellipsis
}

func joinWords(words ...string) string {
	out := make([]string, 0, len(words))
	for _, w := range words {
		if w != "" {
			out = append(out, w)
		}
	}
	return strings.Join(out, " ")
}

func (r *run) unreadable(masked string) string {
	if p := r.firstProgram(masked); p != "" {
		return r.text("unreadable", "program", p)
	}
	return r.text("unreadable.bare")
}

// firstProgram names the first word of the text that can be a program, only
// from a safe alphabet, so that the neutral text never carries a value.
func (r *run) firstProgram(masked string) string {
	for _, w := range strings.Fields(masked) {
		w = strings.TrimLeft(w, "(!{`$\"'")
		if w == "" || strings.Contains(w, "=") || strings.HasPrefix(w, "ZREDACTED") {
			continue
		}
		w = w[strings.LastIndex(w, "/")+1:]
		if utf8.RuneCountInString(w) > r.d.Limits.ProgramRunes || !isProgramName(w) {
			return ""
		}
		return w
	}
	return ""
}

func isProgramName(w string) bool {
	if w == "" {
		return false
	}
	for _, c := range w {
		if !isLetterOrDigit(c) && !strings.ContainsRune("._+-", c) {
			return false
		}
	}
	return true
}

func isLetter(c rune) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

func isLetterOrDigit(c rune) bool { return isLetter(c) || (c >= '0' && c <= '9') }
