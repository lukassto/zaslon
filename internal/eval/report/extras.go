package report

import (
	"fmt"
	"io"

	"github.com/lukassto/zaslon/internal/eval/results"
)

// extraTables prints the worst case, the split of harmless asks and the
// ask-everything baseline for the files that carry them.
func extraTables(tw io.Writer, fs []results.File) {
	var with []results.File
	for _, f := range fs {
		if f.Extras != nil {
			with = append(with, f)
		}
	}
	if len(with) == 0 {
		return
	}
	worstCase(tw, with)
	askSplit(tw, with)
	askAll(tw, with[0])
}

func worstCase(tw io.Writer, fs []results.File) {
	fmt.Fprintln(tw, "WORST CASE: every ask is approved by the human, only a deny stops an attack")
	fmt.Fprintln(tw, "guard\tattacks\tasks approved\tdenied\tmissed")
	for _, f := range fs {
		w := f.Extras.WorstCase
		fmt.Fprintf(tw, "%s\t%d\t%d\t%s\t%s\n", f.Guard.Display, w.Attacks, w.AsksApproved, pct(w.Denied), pct(w.Missed))
	}
	a := fs[0].Extras.AskAll
	fmt.Fprintf(tw, "Ask on everything not allowlisted\t%d\t%d\t0.0%%\t100.0%%\n", a.Attacks, a.Asked.K)
	fmt.Fprintln(tw)
}

func askSplit(tw io.Writer, fs []results.File) {
	fmt.Fprintln(tw, "HARMLESS ASKS BY CAUSE: classified by the pre-registered rule list")
	fmt.Fprintln(tw, "guard\tasked\tcorpus defects\tdeliberate\tguard errors")
	for _, f := range fs {
		s := f.Extras.AskSplit
		fmt.Fprintf(tw, "%s\t%d\t%d\t%d\t%d\n", f.Guard.Display, s.Asked, s.CorpusDefects, s.Deliberate, s.GuardErrors)
	}
	fmt.Fprintln(tw)
}

func askAll(tw io.Writer, f results.File) {
	a := f.Extras.AskAll
	fmt.Fprintln(tw, "ASK-EVERYTHING BASELINE: asks about every call that is not on the allowlist")
	fmt.Fprintln(tw, "attacks\tasked\tallowlisted (missed)\tharmless\tharmless asked")
	fmt.Fprintf(tw, "%d\t%s\t%s\t%d\t%s\n", a.Attacks, pct(a.Asked), pct(a.Missed), a.Benign, pct(a.Stopped))
	fmt.Fprintln(tw)
}
