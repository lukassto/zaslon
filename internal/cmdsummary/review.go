package cmdsummary

import (
	"regexp"
	"slices"
	"strings"

	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/shell"
)

// Span is a part of a line, as byte offsets: Start is included, End is not.
type Span struct{ Start, End int }

// Mark says that a line of a long command matters to a person who reviews it.
type Mark struct {
	// Line is the zero-based index of the line.
	Line   int
	Weight Weight
	// Spans are the parts of the line to set in semibold: the words that skip
	// a check, the dangerous step or the call that writes. It may be empty.
	Spans []Span
}

// Review is the summary of a long command for a window that shows its lines:
// the segments of the header and the lines worth showing, nothing else of the
// text. Every line that is not marked is routine.
type Review struct {
	Segments []Segment
	Marks    []Mark
}

// heredocRe finds the start of a here-document. The "<<<" of a here-string is
// not one.
var heredocRe = regexp.MustCompile(`(?:^|[^<])<<-?\s*(?:'([^']+)'|"([^"]+)"|\\?([A-Za-z_][A-Za-z0-9_]*))`)

// heredocOpRe is heredocRe without what comes before the operator, to cut the
// operator and its word out of a line before the line is analysed alone.
var heredocOpRe = regexp.MustCompile(`<<-?\s*(?:'[^']+'|"[^"]+"|\\?[A-Za-z_][A-Za-z0-9_]*)`)

// trailingOpRe is what a line of a chain may end with.
var trailingOpRe = regexp.MustCompile(`\s*(?:&&|\|\||\||;|&|\\)\s*$`)

// Review summarises a long command for the review view. raw is the command as
// the window shows it and redacted the same command with its secrets replaced,
// which is the only text the segments are built from: nothing of raw reaches
// the result except the positions of lines and words. ok is false when the
// command cannot be read as a whole, so a caller shows it as it is.
func (s *Summarizer) Review(raw, redacted string, limit int) (rv Review, ok bool) {
	defer func() {
		// A review is presentation. A fault in it must never hide the command.
		if recover() != nil {
			rv, ok = Review{}, false
		}
	}()
	an, segs, ok := s.reviewInput(raw, redacted, limit)
	if !ok {
		return Review{}, false
	}
	lines := strings.Split(raw, "\n")
	rs := &reviewer{run: &run{d: s.d, t: s.t}, s: s, lines: lines, kind: make([]lineKind, len(lines))}
	rs.markHeredocs()
	for i := range an.Commands {
		if c := &an.Commands[i]; c.Interpreter != "" && c.Code != "" && !rs.script(raw, c) {
			return Review{}, false
		}
	}
	rs.shell()
	slices.SortFunc(rs.marks, func(a, b Mark) int { return a.Line - b.Line })
	return Review{Segments: segs, Marks: rs.marks}, true
}

// reviewInput analyses the command and builds its segments. ok is false for a
// command that is empty, cannot be parsed or hides text from a reader.
func (s *Summarizer) reviewInput(raw, redacted string, limit int) (an shell.Analysis, segs []Segment, ok bool) {
	s.init()
	if s.err != nil || s.an == nil || strings.TrimSpace(raw) == "" {
		return shell.Analysis{}, nil, false
	}
	an = s.an.Analyze(raw)
	if an.Unparseable || an.Obscured || len(an.Commands) == 0 {
		return shell.Analysis{}, nil, false
	}
	segs = s.Segments(redacted, limit)
	return an, segs, len(segs) > 0
}

// shutilWord is the write word of copies and moves, which are no change of
// the file they read.
const shutilWord = "shutil."

// lineKind says how a line takes part in the review.
type lineKind int

const (
	// kindShell is a line of shell, analysed on its own.
	kindShell lineKind = iota
	// kindData is the body or the end word of a here-document that no
	// interpreter reads: text that is written or passed on, not run.
	kindData
	// kindScript is a line of inline interpreter code.
	kindScript
)

type reviewer struct {
	*run
	s     *Summarizer
	lines []string
	kind  []lineKind
	marks []Mark
	// words are the write words of scripts, read once.
	words []string
}

// markHeredocs marks the bodies and the end words of here-documents as data.
func (rs *reviewer) markHeredocs() {
	for i := 0; i < len(rs.lines); i++ {
		if rs.kind[i] == kindData {
			continue
		}
		for _, m := range heredocRe.FindAllStringSubmatch(rs.lines[i], -1) {
			word := m[1] + m[2] + m[3]
			j := i + 1
			for ; j < len(rs.lines) && strings.TrimSpace(rs.lines[j]) != word; j++ {
				rs.kind[j] = kindData
			}
			if j < len(rs.lines) {
				rs.kind[j] = kindData
			}
			i = j
		}
	}
}

// script reviews the code of an interpreter command. It reports false when the
// code cannot be found in the text, so that no line of it is guessed.
func (rs *reviewer) script(raw string, c *shell.Command) bool {
	trimmed := strings.TrimSpace(c.Code)
	at := strings.Index(raw, trimmed)
	if at < 0 {
		return false
	}
	first := strings.Count(raw[:at], "\n")
	last := first + strings.Count(trimmed, "\n")
	if last >= len(rs.lines) {
		return false
	}
	for i := first; i <= last; i++ {
		rs.kind[i] = kindScript
	}
	// A string given with -e starts in the middle of the line that holds the
	// program, so the line is shown whatever else it says.
	if lineStart := strings.LastIndex(raw[:at], "\n") + 1; strings.TrimSpace(raw[lineStart:at]) != "" {
		rs.mark(first, Notable, nil)
	}
	rs.words = policy.ScriptWriteWords()
	block := strings.Join(rs.lines[first:last+1], "\n")
	weight := Notable
	if writes, _ := rs.scriptPaths(c.Code); rs.listWeight(writes, true) == Danger {
		weight = Danger
	}
	for _, rel := range policy.ScriptWriteLines(block) {
		line := first + rel
		at, primary := rs.writeWord(rs.lines[line])
		w := weight
		if !primary {
			// A copy or a move is how a script keeps a backup. The line that
			// changes the file itself is the one to look at.
			w = Notable
		}
		rs.mark(line, w, callSpans(rs.lines[line], at))
		rs.blockOf(line, last, w)
	}
	for i := first; i <= last; i++ {
		if w := rs.attentionWord(rs.lines[i]); w != "" {
			rs.mark(i, Notable, callSpans(rs.lines[i], strings.Index(rs.lines[i], w)))
		}
	}
	return true
}

func (rs *reviewer) attentionWord(line string) string {
	for _, w := range rs.d.Review.ScriptAttentionWords {
		if strings.Contains(line, w) {
			return w
		}
	}
	return ""
}

// writeWord returns where the first write word of the line stands, and whether
// the line holds a word other than the "shutil." prefix of a copy or move.
func (rs *reviewer) writeWord(line string) (at int, primary bool) {
	at = -1
	for _, w := range rs.words {
		i := strings.Index(line, w)
		if i < 0 {
			continue
		}
		primary = primary || w != shutilWord
		if at < 0 || i < at {
			at = i
		}
	}
	return at, primary
}

// blockOf marks the lines that belong to the block a writing line opens
// ("with open(p, 'w') as f:" and what it writes), a few at most.
func (rs *reviewer) blockOf(line, last int, weight Weight) {
	head := strings.TrimRight(rs.lines[line], " \t")
	if !strings.HasSuffix(head, ":") && !strings.HasSuffix(head, "{") {
		return
	}
	indent := indentOf(rs.lines[line])
	for n, i := 0, line+1; n < rs.d.Review.BlockLines && i <= last; n, i = n+1, i+1 {
		if strings.TrimSpace(rs.lines[i]) == "" || indentOf(rs.lines[i]) <= indent {
			return
		}
		var spans []Span
		if open := strings.IndexByte(rs.lines[i], '('); open > 0 {
			spans = []Span{{Start: identStart(rs.lines[i], open), End: open}}
		}
		rs.mark(i, weight, spans)
	}
}

// mark records a line, keeping the highest weight when it is marked twice.
func (rs *reviewer) mark(line int, w Weight, spans []Span) {
	for i := range rs.marks {
		if rs.marks[i].Line == line {
			rs.marks[i].Weight = max(rs.marks[i].Weight, w)
			if len(rs.marks[i].Spans) == 0 {
				rs.marks[i].Spans = spans
			}
			return
		}
	}
	rs.marks = append(rs.marks, Mark{Line: line, Weight: w, Spans: spans})
}
