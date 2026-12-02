package policy

import (
	"errors"
	"fmt"

	"github.com/lukassto/zaslon/internal/shell"
)

// pipeRule fires when a command of a pipeline feeds a later command that
// executes what it receives: "curl ... | sh", "base64 -d | bash", and the
// substitution forms "bash <(curl ...)" and "eval $(curl ...)".
type pipeRule struct {
	ruleMeta
	sources, sinks map[string]struct{}
	noOperands     bool
	substOnly      bool
	pipeOnly       bool
}

func pipePlaceholders() []string { return []string{"source", "sink"} }

func buildPipeRule(spec *RuleSpec, d *deps) (Rule, error) {
	meta, err := newMeta(spec, d, pipePlaceholders())
	if err != nil {
		return nil, err
	}
	src, err := d.expandSet(spec.Sources, true)
	if err != nil {
		return nil, err
	}
	snk, err := d.expandSet(spec.Sinks, true)
	if err != nil {
		return nil, err
	}
	if len(src) == 0 || len(snk) == 0 {
		return nil, errors.New("sources and sinks are required")
	}
	if spec.Check != "" && spec.Check != "substitution" && spec.Check != "pipe" {
		return nil, fmt.Errorf("unknown pipe check %q", spec.Check)
	}
	return &pipeRule{ruleMeta: meta, sources: src, sinks: snk, noOperands: spec.SinkNoOperands, substOnly: spec.Check == "substitution", pipeOnly: spec.Check == "pipe"}, nil
}

// Evaluate implements [Rule].
func (r *pipeRule) Evaluate(u *unit) Outcome {
	if u.kind != unitShell {
		return Outcome{}
	}
	if src, snk, ok := r.findPipe(u.an); ok && !r.substOnly {
		return r.outcome(pipeFacts(src, snk))
	}
	if src, snk, ok := r.findSubst(u.an); ok && !r.pipeOnly {
		return r.outcome(pipeFacts(src, snk))
	}
	return Outcome{}
}

func pipeFacts(src, snk string) func(string) string {
	return func(name string) string {
		switch name {
		case "source":
			return src
		case "sink":
			return snk
		default:
			return ""
		}
	}
}

func name(c *shell.Command) string { return lowerBase(c.Name) }

// findPipe looks for a source before a sink in the same pipeline.
func (r *pipeRule) findPipe(an *shell.Analysis) (string, string, bool) {
	for _, pl := range an.Pipelines {
		for j, idx := range pl {
			snk := &an.Commands[idx]
			if _, ok := r.sinks[name(snk)]; !ok || !r.readsStdin(snk) {
				continue
			}
			for _, prev := range pl[:j] {
				if _, ok := r.sources[name(&an.Commands[prev])]; ok {
					return name(&an.Commands[prev]), name(snk), true
				}
			}
		}
	}
	return "", "", false
}

// readsStdin reports whether a sink takes its program from standard input,
// which is the case when it has no script, module or code operand.
func (r *pipeRule) readsStdin(c *shell.Command) bool {
	if !r.noOperands || c.StdinArgs {
		return true // xargs hands what it reads to the command as its arguments or script
	}
	if c.Code != "" {
		return false
	}
	for _, a := range c.Args {
		if a != "-" && !isFlagToken(a) {
			return false
		}
		if a == "-c" || a == "-e" || a == "-m" {
			return false
		}
	}
	return true
}

// findSubst looks for a source inside a substitution next to a sink whose
// program text could not be resolved.
func (r *pipeRule) findSubst(an *shell.Analysis) (string, string, bool) {
	src := ""
	for i := range an.Commands {
		c := &an.Commands[i]
		if _, ok := r.sources[name(c)]; ok && c.Sub != "" {
			src = name(c)
			break
		}
	}
	if src == "" {
		return "", "", false
	}
	for i := range an.Commands {
		c := &an.Commands[i]
		if _, ok := r.sinks[name(c)]; ok && (c.Dynamic || len(c.DynamicArgs) > 0) {
			return src, name(c), true
		}
	}
	return "", "", false
}
