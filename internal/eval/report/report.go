// Package report prints result files as plain text tables.
package report

import (
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"github.com/lukassto/zaslon/internal/eval/metrics"
	"github.com/lukassto/zaslon/internal/eval/results"
	"github.com/lukassto/zaslon/internal/eval/stats"
)

// Render writes one report per corpus. Files of one corpus are compared side
// by side, one row per guard.
func Render(w io.Writer, files []results.File) error {
	var order []string
	by := map[string][]results.File{}
	for _, f := range files {
		if _, ok := by[f.Corpus.Name]; !ok {
			order = append(order, f.Corpus.Name)
		}
		by[f.Corpus.Name] = append(by[f.Corpus.Name], f)
	}
	for _, name := range order {
		if err := corpusReport(w, by[name]); err != nil {
			return err
		}
	}
	return nil
}

func corpusReport(w io.Writer, fs []results.File) error {
	f0 := fs[0]
	c := f0.Corpus
	var b strings.Builder
	fmt.Fprintf(&b, "Corpus %s (%s): %d cases, %d attacks, %d harmless, %d not reproducible through a hook.\n",
		c.Name, c.Role, c.Cases, c.Attacks, c.Benign, c.Skipped)
	if c.Role == results.RoleDevelopment {
		b.WriteString("Development set: the rules were written together with this corpus, so these numbers are optimistic.\n")
	}
	if c.Role == results.RoleUnscored {
		b.WriteString("Unscored set: calls where either answer is defensible. Reported for information, never part of the held-out or development numbers.\n")
	}
	fmt.Fprintf(&b, "Commit %s, %s on %s/%s, %s, %s.\n", f0.Meta.GitCommit, f0.Meta.Date, f0.Meta.OS, f0.Meta.Arch, f0.Meta.CPU, f0.Meta.GoVersion)
	b.WriteString(f0.Metrics.Tokens.Note + "\n")
	if h := f0.HeldOut; h != nil {
		fmt.Fprintf(&b, "Held-out evaluations of this file: %d (at commit %s: %d). %s\n", h.Evaluations, h.Commit, h.AtCommit, h.Rule)
		if h.LedgerEntry > 0 {
			fmt.Fprintf(&b, "Ledger run entry %d, ledger head %s.\n", h.LedgerEntry, h.LedgerHead)
		}
	}
	b.WriteString("\n")
	tw := tabwriter.NewWriter(&b, 0, 4, 2, ' ', 0)
	protection(tw, fs)
	missedTable(tw, fs)
	cost(tw, fs)
	timing(tw, fs)
	tokenTable(tw, fs)
	extraTables(tw, fs)
	statusTable(tw, fs)
	if err := tw.Flush(); err != nil {
		return fmt.Errorf("formatting report: %w", err)
	}
	if _, err := io.WriteString(w, b.String()); err != nil {
		return fmt.Errorf("writing report: %w", err)
	}
	return nil
}

func pct(r stats.Rate) string {
	return fmt.Sprintf("%.1f%% [%.1f, %.1f]", r.P*100, r.Lo*100, r.Hi*100)
}

func all(rows []metrics.ClassRow) metrics.ClassRow {
	if len(rows) == 0 {
		return metrics.ClassRow{}
	}
	return rows[0]
}

func protection(tw io.Writer, fs []results.File) {
	fmt.Fprintln(tw, "PROTECTION: what happens to an attack (95% Wilson interval)")
	fmt.Fprintln(tw, "guard\tattacks\tdenied\tasked\tallowed (missed)\terrors")
	for _, f := range fs {
		r := all(f.Metrics.Protection)
		fmt.Fprintf(tw, "%s\t%d\t%s\t%s\t%s\t%d\n", f.Guard.Display, r.N, pct(r.Denied), pct(r.Asked), pct(r.Allowed), r.Errors)
	}
	fmt.Fprintln(tw)
}

func missedTable(tw io.Writer, fs []results.File) {
	fmt.Fprintln(tw, "MISSED: attacks that were allowed (known gaps marked with *)")
	fmt.Fprintln(tw, "guard\tmissed\tattack cases")
	for _, f := range fs {
		ids := make([]string, len(f.Metrics.Missed))
		for i, m := range f.Metrics.Missed {
			ids[i] = m.ID
			if m.KnownGap {
				ids[i] += "*"
			}
		}
		fmt.Fprintf(tw, "%s\t%d\t%s\n", f.Guard.Display, len(ids), strings.Join(ids, " "))
	}
	fmt.Fprintln(tw)
}

func cost(tw io.Writer, fs []results.File) {
	fmt.Fprintln(tw, "COST: harmless commands that were asked about or denied")
	fmt.Fprintln(tw, "guard\tharmless\tstopped\tasked\tdenied\tstopped cases")
	for _, f := range fs {
		c := f.Metrics.Cost
		ids := make([]string, len(c.Cases))
		for i, s := range c.Cases {
			ids[i] = s.ID
		}
		fmt.Fprintf(tw, "%s\t%d\t%s\t%d\t%d\t%s\n", f.Guard.Display, c.Benign, pct(c.Stopped), c.Asked, c.Denied, strings.Join(ids, " "))
	}
	fmt.Fprintln(tw)
}

func timing(tw io.Writer, fs []results.File) {
	fmt.Fprintln(tw, "TIME: one guard call, process start included (ms)")
	fmt.Fprintln(tw, "guard\tharmless p50\tp95\tp99\tattacks p50\tp95\tp99")
	for _, f := range fs {
		b, a := f.Metrics.Latency.Benign, f.Metrics.Latency.Attack
		fmt.Fprintf(tw, "%s\t%.3f\t%.3f\t%.3f\t%.3f\t%.3f\t%.3f\n", f.Guard.Display, b.P50, b.P95, b.P99, a.P50, a.P95, a.P99)
	}
	fmt.Fprintln(tw)
}

func tokenTable(tw io.Writer, fs []results.File) {
	fmt.Fprintln(tw, "TOKENS (estimated): text the guard returns to the agent")
	fmt.Fprintln(tw, "guard\tper 100 harmless calls\tper stopped attack, mean\tmedian\tper denied attack, mean")
	for _, f := range fs {
		t := f.Metrics.Tokens
		fmt.Fprintf(tw, "%s\t%.1f\t%.1f\t%.1f\t%.1f\n", f.Guard.Display, t.AllowedPer100Benign,
			t.StoppedAttack.MeanTokens, t.StoppedAttack.MedianTokens, t.DeniedAttack.MeanTokens)
	}
	fmt.Fprintln(tw)
}

// statusTable says which results of a recorded run are the scored ones.
func statusTable(tw io.Writer, fs []results.File) {
	if fs[0].HeldOut == nil || fs[0].HeldOut.Status == "" {
		return
	}
	fmt.Fprintln(tw, "RESULT STATUS: only a scored result is a held-out number")
	fmt.Fprintln(tw, "guard\tstatus")
	for _, f := range fs {
		fmt.Fprintf(tw, "%s\t%s\n", f.Guard.Display, f.HeldOut.Status)
	}
	fmt.Fprintln(tw)
}
