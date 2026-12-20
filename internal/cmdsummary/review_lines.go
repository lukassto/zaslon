package cmdsummary

import (
	"slices"
	"strings"

	"github.com/lukassto/zaslon/internal/shell"
)

// shell reviews the lines of shell, one logical line (with its continuations)
// at a time. A line that cannot be read on its own is shown: nothing that was
// not understood is folded away.
func (rs *reviewer) shell() {
	for i := 0; i < len(rs.lines); {
		if rs.kind[i] != kindShell {
			i++
			continue
		}
		end := i
		for end+1 < len(rs.lines) && rs.kind[end+1] == kindShell && strings.HasSuffix(strings.TrimRight(rs.lines[end], " \t"), `\`) {
			end++
		}
		rs.unit(i, end)
		i = end + 1
	}
}

// unit reviews the physical lines first to last, which are one logical line.
func (rs *reviewer) unit(first, last int) {
	text := rs.unitText(first, last)
	if text == "" || strings.HasPrefix(text, "#") || slices.Contains(rs.d.Review.TrivialLines, text) {
		return
	}
	an := rs.s.an.Analyze(text)
	if an.Unparseable || an.Obscured || len(an.Commands) == 0 {
		for i := first; i <= last; i++ {
			rs.mark(i, Notable, nil)
		}
		return
	}
	if weight, spans := rs.unitWeight(&an, first, last); weight >= Notable {
		rs.markUnit(first, last, weight, spans)
	}
}

// markUnit marks the physical lines first to last of a logical line. spans is
// nil or holds one entry per line.
func (rs *reviewer) markUnit(first, last int, weight Weight, spans [][]Span) {
	for i := first; i <= last; i++ {
		var sp []Span
		if spans != nil {
			sp = spans[i-first]
		}
		rs.mark(i, weight, sp)
	}
}

// unitText is the text of the physical lines first to last as one line to
// analyse: without here-document operators, whose body is not part of it, and
// without the operator a line of a chain ends with.
func (rs *reviewer) unitText(first, last int) string {
	parts := make([]string, 0, last-first+1)
	for i := first; i <= last; i++ {
		parts = append(parts, trailingOpRe.ReplaceAllString(heredocOpRe.ReplaceAllString(rs.lines[i], ""), ""))
	}
	return strings.TrimSpace(strings.Join(parts, " "))
}

// unitWeight is the highest weight of the commands of a logical line, and for
// a dangerous command the words to set apart in each physical line.
func (rs *reviewer) unitWeight(an *shell.Analysis, first, last int) (Weight, [][]Span) {
	weight := Routine
	var spans [][]Span
	for i := range an.Commands {
		c := &an.Commands[i]
		before := len(rs.steps)
		rs.add(c)
		w := Routine
		for _, st := range rs.steps[before:] {
			w = max(w, st.weight)
		}
		weight = max(weight, w)
		if w == Danger {
			spans = rs.dangerSpans(c, first, last)
		}
	}
	rs.steps = rs.steps[:0]
	return weight, spans
}

// dangerSpans finds the words of a dangerous command in the physical lines:
// a switch-off variable such as SKIP=hook on its own, else the whole step (a
// flag such as -f belongs to the step). The result has one entry per line,
// first to last.
func (rs *reviewer) dangerSpans(c *shell.Command, first, last int) [][]Span {
	cl := rs.newCall(c)
	words := slices.Clone(cl.env)
	if cl.sudo != "" {
		words = append(words, cl.sudo)
	}
	out := make([][]Span, last-first+1)
	for i := first; i <= last; i++ {
		if len(words) > 0 {
			out[i-first] = wordSpans(rs.lines[i], words)
		} else if sp, ok := stepSpan(rs.lines[i], c.Name); ok {
			out[i-first] = []Span{sp}
			break
		}
	}
	return out
}

// wordSpans gives the span of each of the words (a name, or NAME=value) that
// stands in the line.
func wordSpans(line string, words []string) []Span {
	var out []Span
	for _, w := range words {
		name, _, assigned := strings.Cut(w, "=")
		if sp, ok := wordSpan(line, name, assigned); ok {
			out = append(out, sp)
		}
	}
	return out
}

// stepSpan gives the span from the command word name to the end of the line,
// without the operator the line ends with.
func stepSpan(line, name string) (Span, bool) {
	sp, ok := wordSpan(line, name, false)
	if !ok {
		return Span{}, false
	}
	end := len(trailingOpRe.ReplaceAllString(line, ""))
	return Span{Start: sp.Start, End: end}, end > sp.Start
}

// wordSpan finds the whitespace-delimited word that starts with name (and
// carries a value when assignment is set) and gives its span.
func wordSpan(line, name string, assignment bool) (Span, bool) {
	needle := name
	if assignment {
		needle += "="
	}
	for from := 0; from < len(line); {
		i := strings.Index(line[from:], needle)
		if i < 0 {
			return Span{}, false
		}
		i += from
		if i == 0 || strings.IndexByte(" \t;&|(", line[i-1]) >= 0 {
			end := i
			for end < len(line) && line[end] != ' ' && line[end] != '\t' {
				end++
			}
			return Span{Start: i, End: end}, true
		}
		from = i + len(needle)
	}
	return Span{}, false
}

func indentOf(line string) int { return len(line) - len(strings.TrimLeft(line, " \t")) }

func isIdent(b byte) bool {
	return b == '_' || b == '.' || b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
}

// identStart walks left from i over the characters of a dotted name.
func identStart(line string, i int) int {
	for i > 0 && isIdent(line[i-1]) {
		i--
	}
	return i
}

// callSpans gives the span of the call around the word at index at: the
// innermost call that holds it, or the call the word is the name of. nil when
// at is not in the line.
func callSpans(line string, at int) []Span {
	if at < 0 || at >= len(line) {
		return nil
	}
	if sp, ok := enclosingCall(line, at); ok {
		return []Span{sp}
	}
	start, end := identStart(line, at), at
	for end < len(line) && isIdent(line[end]) {
		end++
	}
	if end < len(line) && line[end] == '(' {
		end = closeOf(line, end)
	}
	return []Span{{Start: start, End: end}}
}

// enclosingCall finds the innermost call whose brackets hold index at.
func enclosingCall(line string, at int) (Span, bool) {
	depth := 0
	for i := at - 1; i >= 0; i-- {
		switch line[i] {
		case ')':
			depth++
		case '(':
			if depth == 0 {
				return Span{Start: identStart(line, i), End: closeOf(line, i)}, true
			}
			depth--
		}
	}
	return Span{}, false
}

// closeOf returns the index after the bracket that closes the one at open, or
// the end of the line.
func closeOf(line string, open int) int {
	depth := 0
	for i := open; i < len(line); i++ {
		switch line[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i + 1
			}
		}
	}
	return len(line)
}
