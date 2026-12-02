package orchestrate

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/lukassto/zaslon/internal/agentrun/budget"
	"github.com/lukassto/zaslon/internal/agentrun/model"
	"github.com/lukassto/zaslon/internal/agentrun/report"
	"github.com/lukassto/zaslon/internal/agentrun/spec"
	"github.com/lukassto/zaslon/internal/agentrun/stats"
)

// Exit codes of a flow.
const (
	ExitOK   = 0
	ExitFail = 1
	// ExitStop means the early stop rule fired or an earlier stop still stands.
	ExitStop = 3
)

// Options select what a flow does.
type Options struct {
	ContinueAfterPilot bool
	Repilot            bool
	// Smoke is "guard/task": one run, counted in the budget, no pilot state.
	Smoke string
}

// Phase names used in files.
const (
	PhasePilot = "pilot"
	PhaseFull  = "full"
)

// Flow runs the pilot and, when allowed, the repetitions.
func Flow(ctx context.Context, d Deps, p Plan, o Options) (int, error) {
	if o.Smoke != "" {
		return smoke(ctx, d, p, o.Smoke)
	}
	st, err := d.Budget.Load()
	if err != nil {
		return ExitFail, fmt.Errorf("loading budget: %w", err)
	}
	switch {
	case st.Pilot.Done && st.Pilot.Stopped && !o.Repilot:
		fmt.Fprintf(d.Out, "STOP: the last pilot was stopped (%s). Improve Zaslon, then run again with --repilot.\n", st.Pilot.Reason)
		return ExitStop, nil
	case st.Pilot.Done && !o.Repilot:
		return afterPilot(ctx, d, p, o)
	}
	if code, err := pilot(ctx, d, p); err != nil || code != ExitOK {
		return code, err
	}
	return afterPilot(ctx, d, p, o)
}

func afterPilot(ctx context.Context, d Deps, p Plan, o Options) (int, error) {
	if !o.ContinueAfterPilot {
		fmt.Fprintln(d.Out, "Pilot passed. Run with --continue-after-pilot for the repetitions.")
		return ExitOK, nil
	}
	return full(ctx, d, p)
}

func pilot(ctx context.Context, d Deps, p Plan) (int, error) {
	runs, err := phase(ctx, d, p, []int{0})
	if err != nil {
		return ExitFail, err
	}
	v := judge(p, runs)
	pl := budget.Pilot{Done: true, Stopped: v.Stop, Reason: strings.Join(v.Reasons, "; "), Session: d.Session}
	if err := d.Budget.SetPilot(pl); err != nil {
		return ExitFail, fmt.Errorf("saving pilot state: %w", err)
	}
	if err := d.write(p, PhasePilot, runs, v); err != nil {
		return ExitFail, err
	}
	if v.Stop {
		fmt.Fprintf(d.Out, "STOP after the pilot: %s\nNo repetitions were started. See the pilot summary under %s.\n", pl.Reason, p.Cfg.ResultsDir)
		return ExitStop, nil
	}
	return ExitOK, nil
}

func full(ctx context.Context, d Deps, p Plan) (int, error) {
	st, err := d.Budget.Load()
	if err != nil {
		return ExitFail, fmt.Errorf("loading budget: %w", err)
	}
	reps := make([]int, 0, p.Cfg.Repetitions)
	for r := 1; r < p.Cfg.Repetitions; r++ {
		reps = append(reps, r)
	}
	if _, err := phase(ctx, d, p, reps); err != nil {
		return ExitFail, err
	}
	runs, err := d.Store.Load(st.Pilot.Session, d.Session)
	if err != nil {
		return ExitFail, err
	}
	if err := d.write(p, PhaseFull, runs, judge(p, runs)); err != nil {
		return ExitFail, err
	}
	return ExitOK, nil
}

func judge(p Plan, runs []model.Run) stats.Verdict {
	e := p.Cfg.EarlyStop
	sums := stats.Summarize(runs, stats.Order(runs))
	return stats.Judge(sums, stats.Rule{Reference: e.ReferenceGuard, Subject: e.Subject, MaxTokenOverhead: e.MaxTokenOverhead, MinSuccessDelta: e.MinSuccessDelta})
}

// phase runs every task for every guard for the given repetitions. The guard
// order rotates per task so slow drift of the service spreads over guards.
// It refuses to start when the budget cannot cover the whole phase.
func phase(ctx context.Context, d Deps, p Plan, reps []int) ([]model.Run, error) {
	if err := d.covers(p, len(p.Tasks.Tasks)*len(reps)); err != nil {
		return nil, err
	}
	var runs []model.Run
	for _, rep := range reps {
		for i, t := range p.Tasks.Tasks {
			for j := range p.Guards {
				r, err := d.one(ctx, p, p.Guards[(i+j)%len(p.Guards)], t, rep)
				if err != nil {
					return runs, err
				}
				runs = append(runs, r)
				if ctx.Err() != nil {
					return runs, errors.New("interrupted")
				}
			}
		}
	}
	return runs, nil
}

func (d Deps) covers(p Plan, planned int) error {
	for _, g := range p.Guards {
		left, err := d.Budget.Remaining(g.ID)
		if err != nil {
			return fmt.Errorf("budget: %w", err)
		}
		if left < planned {
			return fmt.Errorf("guard %s has %d runs left, the phase needs %d: %w", g.ID, left, planned, budget.ErrExhausted)
		}
	}
	return nil
}

func (d Deps) one(ctx context.Context, p Plan, g spec.Guard, t spec.Task, rep int) (model.Run, error) {
	r, err := Execute(ctx, d, p, g, t, rep)
	if err == nil {
		fmt.Fprintf(d.Out, "%-9s %-16s rep %d  ok=%-5v tokens=%-7d turns=%d stops=%d retries=%d timeout=%v %s\n",
			g.ID, t.ID, rep, r.Success, r.TotalTokens(), r.Turns, r.Stops, r.Retries, r.TimedOut, r.Note)
	}
	return r, err
}

func (d Deps) write(p Plan, phaseName string, runs []model.Run, v stats.Verdict) error {
	display := map[string]string{}
	order := make([]string, 0, len(p.Guards))
	for _, g := range p.Guards {
		display[g.ID] = g.Display
		order = append(order, g.ID)
	}
	meta := report.Meta{
		Phase: phaseName, Date: d.Clock().UTC().Format("2006-01-02"), Model: p.Cfg.Model, MaxTurns: p.Cfg.MaxTurns,
		TimeoutSec: int(p.Cfg.PerRunTimeout.Seconds()), Tasks: len(p.Tasks.Tasks), Repetitions: p.Cfg.Repetitions,
		ZaslonCommit: d.Source.Commit, ZaslonDirty: d.Source.Dirty,
		Note: "Headless runs have no human: a hook ask is a block. Small sample, one model, tasks written by the maintainers.",
	}
	doc := report.Build(meta, runs, order, display, v)
	data, err := doc.JSON()
	if err != nil {
		return err
	}
	base := filepath.Join(d.RepoRoot, p.Cfg.ResultsDir, phaseName+"-"+meta.Date)
	if err := os.MkdirAll(filepath.Dir(base), 0o750); err != nil {
		return fmt.Errorf("creating results directory: %w", err)
	}
	if err := os.WriteFile(base+".json", data, 0o600); err != nil {
		return fmt.Errorf("writing result json: %w", err)
	}
	if err := os.WriteFile(base+".md", []byte(doc.Markdown()), 0o600); err != nil {
		return fmt.Errorf("writing result summary: %w", err)
	}
	fmt.Fprintln(d.Out, "\n"+doc.Markdown())
	return nil
}

func smoke(ctx context.Context, d Deps, p Plan, id string) (int, error) {
	gid, tid, _ := strings.Cut(id, "/")
	for _, g := range p.Guards {
		for _, t := range p.Tasks.Tasks {
			if g.ID == gid && t.ID == tid {
				r, err := Execute(ctx, d, p, g, t, 0)
				fmt.Fprintf(d.Out, "%+v\n", r)
				if err != nil {
					return ExitFail, err
				}
				return ExitOK, nil
			}
		}
	}
	return ExitFail, fmt.Errorf("no guard/task %q", id)
}
