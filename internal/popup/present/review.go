package present

import (
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/lukassto/zaslon/internal/popup/conf"
	"github.com/lukassto/zaslon/internal/popup/text"
)

// ReviewSegment is one part of the summary header. Strong marks a step that
// deserves attention.
type ReviewSegment struct {
	Text   string
	Strong bool
}

// ReviewMark says that a line of the command matters. Danger is the highest
// weight. Spans are byte ranges of the line to set in semibold.
type ReviewMark struct {
	Line   int
	Danger bool
	Spans  [][2]int
}

// Reviewed is what a [Reviewer] returns: the header and the lines that matter.
type Reviewed struct {
	Segments []ReviewSegment
	Marks    []ReviewMark
}

// Reviewer summarises a long Bash command, given as it runs. aim is the length
// the header aims at. ok is false when the command cannot be read as a whole.
// The popup package may not import the code that does this, so the command
// brings it in from outside (see [Presenter.WithReviewer]).
type Reviewer func(command string, aim int) (rv Reviewed, ok bool)

// WithReviewer sets the reviewer that summarises long commands. Without one
// every command is shown as it is.
func (p *Presenter) WithReviewer(r Reviewer) *Presenter {
	p.reviewer = r
	return p
}

// review builds the summary view of a Bash command, or nil to show the plain
// box. It is nil for a short command, with display.command "full", without a
// reviewer, for a command the reviewer cannot read, and whenever the lines it
// would show do not add up to the text the plain box shows: the summary may
// never replace the command, only fold it.
func (p *Presenter) review(raw, display string) (out *Review) {
	defer func() {
		// A fault in the summary must leave the plain box, never hide the command.
		if recover() != nil {
			out = nil
		}
	}()
	d := p.cfg.Display
	if p.reviewer == nil || d.Command == conf.CommandFull {
		return nil
	}
	if len(strings.Split(strings.TrimRight(raw, "\n"), "\n")) < d.ReviewMinLines {
		return nil
	}
	rv, ok := p.reviewer(raw, d.ReviewHeaderChars)
	if !ok || len(rv.Segments) == 0 {
		return nil
	}
	out = p.reviewOf(rv, strings.Split(raw, "\n"))
	if joinRuns(out.Lines) != display {
		return nil
	}
	return out
}

// reviewOf builds the review of the lines of a command from what the reviewer marked.
func (p *Presenter) reviewOf(rv Reviewed, lines []string) *Review {
	d := p.cfg.Display
	shown := p.shownLines(rv.Marks, len(lines))
	marks := map[int]ReviewMark{}
	for _, m := range rv.Marks {
		marks[m.Line] = m
	}
	out := &Review{
		Header: p.reviewHeader(rv.Segments), Expanded: d.Command == conf.CommandBoth, Highlight: d.CodeHighlight,
		FoldOne: p.m.T("review_fold_one"), FoldMany: p.m.T("review_fold_many"), ShowLess: p.m.T("review_show_less"),
	}
	hidden := 0
	for i, line := range lines {
		out.Lines = append(out.Lines, ReviewLine{Runs: reviewRuns(line, marks[i].Spans), Shown: shown[i]})
		if !shown[i] {
			hidden++
		}
	}
	if hidden > 0 {
		out.ShowAll = p.m.T("review_show_all", "n", strconv.Itoa(len(lines)))
	}
	return out
}

func joinRuns(lines []ReviewLine) string {
	rows := make([]string, len(lines))
	for i, l := range lines {
		for _, r := range l.Runs {
			rows[i] += r.Text
		}
	}
	return strings.Join(rows, "\n")
}

// shownLines picks the lines the folded box keeps: every dangerous line, then
// the other marked lines, the later ones first (the step that changes the
// file comes after the one that backs it up), until code_collapsed_lines are
// reached. With no marked line the box keeps the first lines, so it is never
// empty.
func (p *Presenter) shownLines(marks []ReviewMark, count int) map[int]bool {
	room := p.cfg.Display.CodeCollapsedLines
	shown := map[int]bool{}
	var rest []int
	for _, m := range marks {
		if m.Line < 0 || m.Line >= count {
			continue
		}
		if m.Danger {
			shown[m.Line] = true
		} else {
			rest = append(rest, m.Line)
		}
	}
	sort.Sort(sort.Reverse(sort.IntSlice(rest)))
	for _, line := range rest {
		if len(shown) < room {
			shown[line] = true
		}
	}
	if len(shown) == 0 {
		for i := range min(room, count) {
			shown[i] = true
		}
	}
	return shown
}

func (p *Presenter) reviewHeader(segs []ReviewSegment) []Run {
	var runs []Run
	for i, s := range segs {
		if i > 0 {
			runs = append(runs, Run{Text: p.m.T("review_separator"), Sep: true})
		}
		runs = append(runs, Run{Text: text.Neutralise(s.Text), Strong: s.Strong})
	}
	return runs
}

// reviewRuns cuts a line into runs at the spans. Overlapping or broken spans
// are dropped, and every run is made safe to show.
func reviewRuns(line string, spans [][2]int) []Run {
	spans = slices.DeleteFunc(slices.Clone(spans), func(s [2]int) bool { return s[0] < 0 || s[1] > len(line) || s[0] >= s[1] })
	slices.SortFunc(spans, func(a, b [2]int) int { return a[0] - b[0] })
	var runs []Run
	at := 0
	add := func(from, to int, strong bool) {
		if to > from {
			runs = append(runs, Run{Text: text.NeutraliseBlock(line[from:to]), Strong: strong})
		}
	}
	for _, s := range spans {
		if s[0] < at {
			continue
		}
		add(at, s[0], false)
		add(s[0], s[1], true)
		at = s[1]
	}
	add(at, len(line), false)
	if len(runs) == 0 {
		runs = []Run{{Text: ""}}
	}
	return runs
}
