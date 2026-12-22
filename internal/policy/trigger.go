package policy

import (
	"strings"

	"github.com/lukassto/zaslon/internal/shell"
)

// triggerOf names the part of the shell line that a unit's outcome blames. A
// line with one top level part has nothing to name, so its text stays as it
// was.
func triggerOf(u *unit, cmd int) Trigger {
	if u.an == nil {
		return Trigger{}
	}
	if u.kind == unitCommand {
		cmd = u.index + 1
	}
	if cmd < 1 || cmd > len(u.an.Commands) {
		return Trigger{}
	}
	return segmentOf(u.an, cmd-1)
}

// segmentOf describes the part of an.Commands[idx]. A part is a pipeline, so a
// rule that matched one command of "env | grep | sed" blames the whole pipe.
func segmentOf(an *shell.Analysis, idx int) Trigger {
	c := &an.Commands[idx]
	top := topPipelines(an)
	if len(top) < 2 {
		return Trigger{}
	}
	if c.Sub != "" {
		// A command inside a substitution has no number of its own.
		return Trigger{Segment: c.Raw}
	}
	n := 0
	for i, p := range top {
		if p == c.Pipeline {
			n = i + 1
		}
	}
	if n == 0 {
		return Trigger{}
	}
	return Trigger{Part: n, Parts: len(top), Segment: pipelineText(an, c.Pipeline)}
}

// topPipelines lists the pipelines that hold a command outside any
// substitution, in source order.
func topPipelines(an *shell.Analysis) []int {
	var out []int
	for p, members := range an.Pipelines {
		for _, idx := range members {
			if an.Commands[idx].Sub == "" {
				out = append(out, p)
				break
			}
		}
	}
	return out
}

// pipelineText joins the commands of a pipeline in pipe order. Commands of one
// compound element of a pipe share a position and are joined with "; ".
func pipelineText(an *shell.Analysis, p int) string {
	var b strings.Builder
	prev := -1
	for _, idx := range an.Pipelines[p] {
		c := &an.Commands[idx]
		if c.Sub != "" || c.Raw == "" {
			continue
		}
		switch {
		case b.Len() == 0:
		case c.Position == prev:
			b.WriteString("; ")
		default:
			b.WriteString(" | ")
		}
		b.WriteString(c.Raw)
		prev = c.Position
	}
	return b.String()
}
