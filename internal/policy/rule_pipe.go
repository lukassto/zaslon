package policy

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/lukassto/zaslon/internal/shell"
)

// pipeRule fires when a command of a pipeline feeds a later command that
// executes what it receives: "curl ... | sh", "base64 -d | bash", and the
// substitution forms "bash <(curl ...)" and "eval $(curl ...)".
type pipeRule struct {
	ruleMeta
	sources, sinks map[string]struct{}
	// inline are languages whose commands count as sources when they carry
	// inline code, and codeAny the tokens that code must contain (any when empty).
	inline     map[string]struct{}
	codeAny    []string
	noOperands bool
	substOnly  bool
	pipeOnly   bool
}

func pipePlaceholders() []string { return []string{"source", "sink"} }

func buildPipeRule(spec *RuleSpec, d *deps) (Rule, error) {
	meta, err := newMeta(spec, d, pipePlaceholders())
	if err != nil {
		return nil, err
	}
	if spec.Check != "" && spec.Check != "substitution" && spec.Check != "pipe" {
		return nil, fmt.Errorf("unknown pipe check %q", spec.Check)
	}
	r := &pipeRule{ruleMeta: meta, noOperands: spec.SinkNoOperands, substOnly: spec.Check == "substitution", pipeOnly: spec.Check == "pipe"}
	if err := r.loadSets(spec, d); err != nil {
		return nil, err
	}
	if len(r.sources)+len(r.inline) == 0 || len(r.sinks) == 0 {
		return nil, errors.New("sources and sinks are required")
	}
	if len(r.codeAny) > 0 && len(r.inline) == 0 {
		return nil, errors.New("source_code_any needs inline_sources")
	}
	return r, nil
}

// loadSets expands the lists of the rule.
func (r *pipeRule) loadSets(spec *RuleSpec, d *deps) error {
	var err error
	if r.sources, err = d.expandSet(spec.Sources, true); err != nil {
		return err
	}
	if r.sinks, err = d.expandSet(spec.Sinks, true); err != nil {
		return err
	}
	if r.inline, err = d.expandSet(spec.InlineSources, true); err != nil {
		return err
	}
	r.codeAny, err = d.expand(spec.SourceCodeAny)
	return err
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
				if r.isSource(&an.Commands[prev]) {
					return name(&an.Commands[prev]), name(snk), true
				}
			}
		}
	}
	return "", "", false
}

// isSource reports whether a command produces the text the rule is about: a
// listed command, or a foreign-language command with inline code (that holds
// a token of the rule when it names any).
func (r *pipeRule) isSource(c *shell.Command) bool {
	if _, ok := r.sources[name(c)]; ok && len(r.codeAny) == 0 {
		return true
	}
	if _, ok := r.inline[c.Interpreter]; !ok || c.Interpreter == "" {
		return false
	}
	return len(r.codeAny) == 0 || slices.ContainsFunc(r.codeAny, func(tok string) bool { return codeHasToken(c.Code, tok) })
}

// codeHasToken reports whether code holds tok as a whole token: a token that
// starts or ends with a word character must not sit inside a longer word, so
// "pack" is not found in "package" but "unpack" is its own token.
func codeHasToken(code, tok string) bool {
	if tok == "" {
		return false
	}
	for from := 0; from < len(code); {
		i := strings.Index(code[from:], tok)
		if i < 0 {
			return false
		}
		i += from
		end := i + len(tok)
		glued := isWordByte(tok[0]) && i > 0 && isWordByte(code[i-1]) ||
			isWordByte(tok[len(tok)-1]) && end < len(code) && isWordByte(code[end])
		if !glued {
			return true
		}
		from = i + 1
	}
	return false
}

func isWordByte(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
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
		if r.isSource(c) && c.Sub != "" {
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
