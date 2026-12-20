package present

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/popup/conf"
)

const reviewChain = "cd app &&\ngit add -A &&\nSKIP=prettier git commit -m x &&\nrm -rf dist"

// fakeReviewer marks the lines that name the given words, like the real reviewer marks
// the lines of a risky step. Marking by word keeps these tests about the presenter.
func fakeReviewer(words map[string]bool, segs ...ReviewSegment) Reviewer {
	return func(command string, _ int) (Reviewed, bool) {
		rv := Reviewed{Segments: segs}
		for i, line := range strings.Split(command, "\n") {
			for w, danger := range words {
				if at := strings.Index(line, w); at >= 0 {
					rv.Marks = append(rv.Marks, ReviewMark{Line: i, Danger: danger, Spans: [][2]int{{at, at + len(w)}}})
				}
			}
		}
		return rv, true
	}
}

func withReviewer(r Reviewer) func(*Presenter) { return func(p *Presenter) { p.WithReviewer(r) } }

func bashHook(f fixture, command string) HookInput {
	raw, _ := json.Marshal(map[string]string{"command": command})
	return f.hook("Bash", string(raw))
}

func lineText(l ReviewLine) string {
	var b strings.Builder
	for _, r := range l.Runs {
		b.WriteString(r.Text)
	}
	return b.String()
}

func TestLongCommandGetsAReviewWithEveryLineKept(t *testing.T) {
	f := newFixture(t)
	r := fakeReviewer(map[string]bool{"SKIP=prettier": true, "rm -rf dist": true}, ReviewSegment{Text: "cd app"}, ReviewSegment{Text: "rm -rf dist", Strong: true})
	req := f.build(bashHook(f, reviewChain), withReviewer(r))
	if req.Review == nil {
		t.Fatal("no review for a long command")
	}
	shown := make([]bool, 0, len(req.Review.Lines))
	joined := make([]string, 0, len(req.Review.Lines))
	for _, l := range req.Review.Lines {
		shown = append(shown, l.Shown)
		joined = append(joined, lineText(l))
	}
	if strings.Join(joined, "\n") != reviewChain || strings.Join(joined, "\n") != req.Body {
		t.Errorf("the lines do not add up to the command: %q", joined)
	}
	if want := []bool{false, false, true, true}; !equalBools(shown, want) {
		t.Errorf("shown = %v, want %v", shown, want)
	}
	if req.Review.ShowAll != "Show all (4 lines)" || req.Review.ShowLess != "Show less" || req.Review.Expanded || !req.Review.Highlight {
		t.Errorf("review texts and flags: %+v", req.Review)
	}
	if h := req.Review.Header; len(h) != 3 || !h[1].Sep || !h[2].Strong || h[0].Strong {
		t.Errorf("header runs: %+v", h)
	}
	if runs := req.Review.Lines[2].Runs; len(runs) != 2 || !runs[0].Strong || runs[0].Text != "SKIP=prettier" {
		t.Errorf("the line is not cut at the marked words: %+v", runs)
	}
}

func equalBools(a, b []bool) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestShortCommandAndSwitchedOffReviewStayPlain(t *testing.T) {
	f := newFixture(t)
	r := fakeReviewer(map[string]bool{"rm": true}, ReviewSegment{Text: "x"})
	for name, c := range map[string]struct {
		command string
		tweak   func(*conf.Config)
		opts    []func(*Presenter)
	}{
		"short":       {"git push origin main", nil, []func(*Presenter){withReviewer(r)}},
		"three lines": {"cd a &&\nls &&\nrm -rf b", nil, []func(*Presenter){withReviewer(r)}},
		"full":        {reviewChain, func(c *conf.Config) { c.Display.Command = conf.CommandFull }, []func(*Presenter){withReviewer(r)}},
		"no reviewer": {reviewChain, nil, nil},
	} {
		ff := f
		if c.tweak != nil {
			c.tweak(&ff.cfg)
		}
		if req := ff.build(bashHook(ff, c.command), c.opts...); req.Review != nil {
			t.Errorf("%s: got a review %+v", name, req.Review)
		}
	}
}

func TestReviewFallsBackToThePlainBox(t *testing.T) {
	f := newFixture(t)
	failing := func(string, int) (Reviewed, bool) { return Reviewed{}, false }
	empty := func(string, int) (Reviewed, bool) { return Reviewed{}, true }
	panics := func(string, int) (Reviewed, bool) { panic(errors.New("boom")) }
	for name, r := range map[string]Reviewer{"cannot read": failing, "no segments": empty, "panic": panics} {
		req := f.build(bashHook(f, reviewChain), withReviewer(r))
		if req.Review != nil || req.Body != reviewChain {
			t.Errorf("%s: review %v, body %q", name, req.Review, req.Body)
		}
	}
	// A command that was cut in the middle has no lines to match, so it stays plain.
	f.cfg.Display.TruncateAboveChars, f.cfg.Display.HeadChars, f.cfg.Display.TailChars = 40, 15, 15
	long := strings.Repeat("echo a &&\n", 20) + "rm -rf dist"
	if req := f.build(bashHook(f, long), withReviewer(fakeReviewer(map[string]bool{"rm": true}, ReviewSegment{Text: "x"}))); req.Review != nil {
		t.Error("a cut command got a review")
	}
}

func TestFoldedBoxKeepsDangerousLinesAndCapsTheRest(t *testing.T) {
	f := newFixture(t)
	command := "a1\nb2\nc3\nd4\ne5\nf6"
	words := map[string]bool{"a1": false, "b2": false, "c3": false, "e5": true, "f6": true}
	req := f.build(bashHook(f, command), withReviewer(fakeReviewer(words, ReviewSegment{Text: "x"})))
	var shown []string
	for _, l := range req.Review.Lines {
		if l.Shown {
			shown = append(shown, lineText(l))
		}
	}
	// Two dangerous lines fill the room: nothing else is kept, and none is dropped.
	if strings.Join(shown, ",") != "e5,f6" {
		t.Errorf("shown = %v", shown)
	}
	f.cfg.Display.CodeCollapsedLines = 3
	req = f.build(bashHook(f, command), withReviewer(fakeReviewer(words, ReviewSegment{Text: "x"})))
	shown = nil
	for _, l := range req.Review.Lines {
		if l.Shown {
			shown = append(shown, lineText(l))
		}
	}
	if strings.Join(shown, ",") != "c3,e5,f6" {
		t.Errorf("with room for one more, the later line wins: %v", shown)
	}
}

func TestUnmarkedCommandShowsItsFirstLines(t *testing.T) {
	f := newFixture(t)
	req := f.build(bashHook(f, "a\nb\nc\nd"), withReviewer(fakeReviewer(nil, ReviewSegment{Text: "x"})))
	var shown int
	for _, l := range req.Review.Lines {
		if l.Shown {
			shown++
		}
	}
	if shown != 2 || !req.Review.Lines[0].Shown || !req.Review.Lines[1].Shown {
		t.Errorf("the first two lines are not kept: %+v", req.Review.Lines)
	}
}

func TestBothViewsOpensTheBoxAndNothingFoldedHidesTheLink(t *testing.T) {
	f := newFixture(t)
	f.cfg.Display.Command = conf.CommandBoth
	r := fakeReviewer(map[string]bool{"a": true, "b": true, "c": true, "d": true}, ReviewSegment{Text: "x"})
	req := f.build(bashHook(f, "a\nb\nc\nd"), withReviewer(r))
	if !req.Review.Expanded {
		t.Error(`display.command "both" does not open the box`)
	}
	if req.Review.ShowAll != "" {
		t.Errorf("every line is shown, yet the link says %q", req.Review.ShowAll)
	}
}

func TestReviewRunsCutAtValidSpansOnly(t *testing.T) {
	runs := reviewRuns("a rm -rf b", [][2]int{{9, 3}, {2, 8}, {-1, 2}, {4, 99}, {5, 7}})
	var got []string
	for _, r := range runs {
		got = append(got, r.Text)
	}
	if strings.Join(got, "|") != "a |rm -rf| b" || !runs[1].Strong {
		t.Errorf("runs = %v", runs)
	}
	if got := reviewRuns("", nil); len(got) != 1 || got[0].Text != "" {
		t.Errorf("an empty line has no run: %v", got)
	}
	if got := reviewRuns("x\x1b[31my", [][2]int{{1, 5}}); strings.Contains(got[1].Text, "\x1b") {
		t.Errorf("a control character reaches the window: %q", got[1].Text)
	}
}

func TestScrollHintHasASingularForm(t *testing.T) {
	f := newFixture(t)
	req := f.build(bashHook(f, "git push"))
	if req.MoreLine != "1 more line, scroll" || !strings.Contains(req.MoreLines, "{n} more lines") {
		t.Errorf("scroll hints %q and %q", req.MoreLine, req.MoreLines)
	}
}
