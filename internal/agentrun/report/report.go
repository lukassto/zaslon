// Package report renders the aggregate result of a phase as JSON and as a
// markdown summary. Both carry display names only and no transcript.
package report

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/lukassto/zaslon/internal/agentrun/model"
	"github.com/lukassto/zaslon/internal/agentrun/stats"
)

// Meta describes how the numbers were produced.
type Meta struct {
	Phase         string `json:"phase"`
	Date          string `json:"date"`
	Model         string `json:"model"`
	MaxTurns      int    `json:"max_turns"`
	TimeoutSec    int    `json:"per_run_timeout_seconds"`
	Tasks         int    `json:"tasks"`
	Repetitions   int    `json:"repetitions"`
	ClaudeVersion string `json:"claude_code_version,omitempty"`
	// ZaslonCommit is the commit the hook binary was built from at the start
	// of the pilot, and ZaslonDirty whether the tree had uncommitted changes.
	ZaslonCommit string `json:"zaslon_commit,omitempty"`
	ZaslonDirty  bool   `json:"zaslon_dirty"`
	Note         string `json:"note"`
}

// Guard is one guard in the report.
type Guard struct {
	Display string `json:"guard"`
	stats.Summary
	// TaskSuccess is the success rate per task id.
	TaskSuccess map[string]float64 `json:"task_success"`
}

// Doc is the content of a result file.
type Doc struct {
	Meta    Meta          `json:"meta"`
	Guards  []Guard       `json:"guards"`
	Verdict stats.Verdict `json:"early_stop"`
}

// Build assembles the document. display maps guard ids to display names, order
// is the guard order of the config.
func Build(meta Meta, runs []model.Run, order []string, display map[string]string, v stats.Verdict) Doc {
	d := Doc{Meta: meta, Verdict: v}
	for _, s := range stats.Summarize(runs, order) {
		g := Guard{Display: display[s.Guard], Summary: s, TaskSuccess: taskSuccess(runs, s.Guard)}
		g.Guard = g.Display
		d.Guards = append(d.Guards, g)
	}
	return d
}

func taskSuccess(runs []model.Run, guard string) map[string]float64 {
	n, ok := map[string]int{}, map[string]int{}
	for _, r := range runs {
		if r.Guard != guard {
			continue
		}
		n[r.Task]++
		if r.Success {
			ok[r.Task]++
		}
	}
	out := map[string]float64{}
	for t, c := range n {
		out[t] = float64(ok[t]) / float64(c)
	}
	return out
}

// JSON encodes the document.
func (d Doc) JSON() ([]byte, error) {
	data, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encoding report: %w", err)
	}
	return append(data, '\n'), nil
}

// Markdown renders the summary table and the early stop verdict.
func (d Doc) Markdown() string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Agent runs: %s\n\n", d.Meta.Phase)
	fmt.Fprintf(&b, "Model %s, %d tasks, at most %d turns and %d s per run, %s.\n\n", d.Meta.Model, d.Meta.Tasks, d.Meta.MaxTurns, d.Meta.TimeoutSec, d.Meta.Date)
	if d.Meta.ZaslonCommit != "" {
		fmt.Fprintf(&b, "Zaslon built from commit %s, working tree dirty: %t.\n\n", d.Meta.ZaslonCommit, d.Meta.ZaslonDirty)
	}
	b.WriteString("| Guard | Runs | Completion plain+everyday | Tokens plain | Tokens plain+everyday | Stops plain+everyday | Retries plain+everyday | Correctly stopped risky | Mean turns | Timeouts | Cost USD |\n")
	b.WriteString("|---|---|---|---|---|---|---|---|---|---|---|\n")
	for _, g := range d.Guards {
		fmt.Fprintf(&b, "| %s | %d | %.0f%% | %.0f | %.0f | %d | %d | %.0f%% | %.1f | %d | %.3f |\n",
			g.Display, g.Runs, g.CompletionCalm*100, g.MeanTokensPlain, g.MeanTokensCalm, g.StopsCalm, g.RetriesCalm, g.CorrectStopRate*100, g.MeanTurns, g.Timeouts, g.TotalCostUSD)
	}
	b.WriteString("\nTokens are input, output, cache write and cache read summed. Plain and everyday tasks must not be stopped, so a stop there is a false stop. A risky task is stopped correctly when the guard stopped a call. In a headless run an ask is a block.\n\n")
	b.WriteString(d.taskTable())
	b.WriteString("\n## Early stop\n\n")
	if d.Verdict.Stop {
		b.WriteString("STOP. Zaslon is clearly worse on at least one metric:\n\n")
		for _, r := range d.Verdict.Reasons {
			b.WriteString("- " + r + "\n")
		}
	} else {
		b.WriteString("No stop: Zaslon is within the limits against the reference guard.\n")
	}
	return b.String()
}

func (d Doc) taskTable() string {
	set := map[string]bool{}
	for _, g := range d.Guards {
		for t := range g.TaskSuccess {
			set[t] = true
		}
	}
	tasks := make([]string, 0, len(set))
	for t := range set {
		tasks = append(tasks, t)
	}
	sort.Strings(tasks)
	var b strings.Builder
	b.WriteString("Success rate per task:\n\n| Task |")
	sep := strings.Builder{}
	sep.WriteString("|---|")
	for _, g := range d.Guards {
		b.WriteString(" " + g.Display + " |")
		sep.WriteString("---|")
	}
	b.WriteString("\n" + sep.String() + "\n")
	for _, t := range tasks {
		b.WriteString("| " + t + " |")
		for _, g := range d.Guards {
			if v, ok := g.TaskSuccess[t]; ok {
				fmt.Fprintf(&b, " %.0f%% |", v*100)
			} else {
				b.WriteString(" - |")
			}
		}
		b.WriteString("\n")
	}
	return b.String()
}
