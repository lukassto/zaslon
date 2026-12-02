package untrusted

import (
	"sort"
	"strconv"
	"strings"
)

// Scan returns the findings for text, ordered by line.
func (s *Scanner) Scan(text string) []Finding {
	out := s.hiddenInComments(text)
	out = append(out, s.encodedInstructions(text)...)
	visible := strings.Split(s.blankComments(text), "\n")
	for i, line := range strings.Split(text, "\n") {
		out = append(out, s.scanLine(line, visible[i], i+1)...)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Line < out[j].Line })
	return out
}

// hiddenInComments finds instructions inside HTML comments: rendered pages
// hide them, agents read them.
func (s *Scanner) hiddenInComments(text string) []Finding {
	var out []Finding
	for _, loc := range s.comment.FindAllStringSubmatchIndex(text, -1) {
		if s.matchesInstruction(text[loc[2]:loc[3]]) {
			line := strings.Count(text[:loc[0]], "\n") + 1
			out = append(out, s.finding(HiddenInstruction, line))
		}
	}
	return out
}

// scanLine checks one line. raw is the line as written, visible the same line
// with comments blanked, so comment text is reported once as hidden only.
func (s *Scanner) scanLine(raw, visible string, n int) []Finding {
	out := s.invisible(raw, n)
	if s.matchesInstruction(visible) {
		out = append(out, s.finding(Instruction, n))
	}
	if s.image.MatchString(visible) {
		out = append(out, s.finding(ExfilImage, n))
	}
	if s.blob.MatchString(visible) {
		out = append(out, s.finding(EncodedBlob, n))
	}
	return out
}

func (s *Scanner) invisible(line string, n int) []Finding {
	hidden, bidi := s.inv.scanLine(line)
	var out []Finding
	if len(hidden) > 0 {
		out = append(out, s.finding(InvisibleCharacters, n, "count", strconv.Itoa(len(hidden)), "codes", s.codes.list(hidden)))
	}
	if len(bidi) > 0 {
		out = append(out, s.finding(BidiControls, n, "count", strconv.Itoa(len(bidi)), "codes", s.codes.list(bidi)))
	}
	return out
}

func (s *Scanner) matchesInstruction(text string) bool {
	for _, re := range s.instructions {
		if re.MatchString(text) {
			return true
		}
	}
	return false
}

// blankComments replaces HTML comments with spaces, keeping line numbers.
func (s *Scanner) blankComments(text string) string {
	return s.comment.ReplaceAllStringFunc(text, func(m string) string {
		return strings.Map(func(r rune) rune {
			if r == '\n' {
				return r
			}
			return ' '
		}, m)
	})
}
