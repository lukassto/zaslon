package policy

import (
	"errors"
	"fmt"
	"path"
	"sort"
	"strconv"
	"strings"

	"github.com/lukassto/zaslon/internal/ctxfacts"
)

// Values of the context_scope field.
const (
	scopeCwd   = "cwd"
	scopePaths = "paths"
	// scopeOperands reads the positional arguments after the rule's words as
	// the paths, for commands such as `git worktree remove <path>` that name
	// their target without the shell analysis seeing a write.
	scopeOperands = "operands"
)

// ctxGate makes an argv rule depend on the context. The rule matches by the
// shape of the command as before. The gate then asks for the facts, one at a
// time and only as far as needed, and changes the verdict.
type ctxGate struct {
	conds    []ctxfacts.Cond
	escalate Verdict
	relax    Verdict
	only     bool
	scope    string
	// words is how many leading positional words the rule names.
	words int
}

func hasContext(s *RuleSpec) bool {
	return len(s.Context) > 0 || s.EscalateTo != "" || s.RelaxTo != "" || s.ContextOnly || s.ContextScope != ""
}

// buildGate validates the context fields of a spec, which has some.
func buildGate(spec *RuleSpec, d *deps) (*ctxGate, error) {
	if len(spec.Context) == 0 {
		return nil, errors.New("context_only, escalate_to and relax_to need a context map")
	}
	if (spec.EscalateTo == "") == (spec.RelaxTo == "") {
		return nil, errors.New("a context rule needs exactly one of escalate_to and relax_to")
	}
	g := &ctxGate{escalate: spec.EscalateTo, relax: spec.RelaxTo, only: spec.ContextOnly, scope: spec.ContextScope, words: len(spec.Words)}
	switch g.scope {
	case "":
		g.scope = scopeCwd
	case scopeCwd, scopePaths, scopeOperands:
	default:
		return nil, fmt.Errorf("context_scope must be %s, %s or %s, got %q", scopeCwd, scopePaths, scopeOperands, g.scope)
	}
	if err := g.checkVerdicts(spec, d); err != nil {
		return nil, err
	}
	conds, err := parseConds(spec.Context, d.cfg.Context)
	if err != nil {
		return nil, err
	}
	g.conds = conds
	return g, nil
}

// parseConds reads the conditions in the order of their fact names. The facts
// are the built-in ones and the file facts declared so far.
func parseConds(m map[string]CondValue, s ctxfacts.Settings) ([]ctxfacts.Cond, error) {
	names := make([]string, 0, len(m))
	for n := range m {
		names = append(names, n)
	}
	sort.Strings(names)
	conds := make([]ctxfacts.Cond, 0, len(names))
	for _, n := range names {
		c, err := s.ParseCond(n, string(m[n]))
		if err != nil {
			return nil, err
		}
		conds = append(conds, c)
	}
	return conds, nil
}

// checkVerdicts keeps the change one step in one direction: allow to ask and
// ask to deny when escalating, ask to allow when relaxing, and never for a
// rule of the protective packs or a locked rule.
func (g *ctxGate) checkVerdicts(spec *RuleSpec, d *deps) error {
	if g.escalate != "" {
		if (spec.Verdict == Allow && g.escalate == Ask) || (spec.Verdict == Ask && g.escalate == Deny) {
			return nil
		}
		return fmt.Errorf("escalate_to %s is not one step above verdict %s (allow to ask, ask to deny)", g.escalate, spec.Verdict)
	}
	if spec.Verdict != Ask || g.relax != Allow {
		return errors.New("relax_to must be allow and only an ask rule may use it")
	}
	return checkRelaxable(spec, d.cfg.Context.RelaxForbidden)
}

func checkRelaxable(spec *RuleSpec, forbidden []string) error {
	if spec.Locked {
		return errors.New("a locked rule cannot be relaxed")
	}
	for _, p := range forbidden {
		if strings.HasPrefix(spec.ID, p) {
			return fmt.Errorf("a rule of %s cannot be relaxed", p)
		}
	}
	return nil
}

// request builds what the probes look at: the working directory, and for the
// paths scope the absolute paths the command writes.
func (g *ctxGate) request(mc *matchCtx) ctxfacts.Request {
	u := mc.u
	req := ctxfacts.Request{Dir: u.env.cwd, Home: u.env.home, Project: u.env.project, Subagent: u.call.Subagent(), AgentType: u.call.AgentType}
	if u.cmd != nil {
		req.Args, req.Assigns = u.cmd.Args, u.cmd.Assigns
		if u.probes != nil && u.cmd.Name == u.probes.s.Git.Bin {
			req.ApplyGitGlobals(u.probes.s.Git)
		}
	}
	if g.scope == scopeOperands {
		g.operandPaths(mc, &req)
		return req
	}
	if g.scope != scopePaths {
		return req
	}
	for _, a := range u.accesses() {
		if a.write {
			req.Paths = append(req.Paths, u.env.abs(a.path))
		}
	}
	return req
}

// operandPaths sets the paths of the positional arguments after the rule's
// words, made absolute against the directory the command acts in. A computed
// operand names no path that can be read now, so it is left out and the
// probe then looks at the directory alone.
func (g *ctxGate) operandPaths(mc *matchCtx, req *ctxfacts.Request) {
	av := mc.argv()
	if av == nil {
		return
	}
	for _, o := range av.operandsAfter(g.words) {
		if o.dynamic || o.glob {
			continue
		}
		if path.IsAbs(o.val) {
			req.Paths = append(req.Paths, path.Clean(o.val))
		} else {
			req.Paths = append(req.Paths, path.Join(req.Dir, o.val))
		}
	}
}

// evaluate tests the conditions in order and stops at the first miss. holds
// is false for a miss, and for a relax also for an unknown fact. The facts that
// were looked at go to the match context and to the returned list.
func (g *ctxGate) evaluate(mc *matchCtx) (holds bool, facts []ContextFact) {
	req := g.request(mc)
	mc.ctxVals = map[string]ctxfacts.Value{}
	holds = true
	for _, c := range g.conds {
		v := mc.u.probes.get(c.Fact, req)
		mc.ctxVals[c.Fact] = v
		facts = append(facts, factOf(c, v))
		switch c.Eval(v) {
		case ctxfacts.No:
			return false, facts
		case ctxfacts.Maybe:
			if g.relax != "" {
				holds = false
			}
		case ctxfacts.Yes:
		}
	}
	return holds, facts
}

func factOf(c ctxfacts.Cond, v ctxfacts.Value) ContextFact {
	f := ContextFact{Name: c.Fact, Known: v.Known, Detail: v.Text}
	switch {
	case !v.Known:
	case c.Op != "":
		f.Value = strconv.Itoa(v.Num)
	default:
		f.Value = strconv.FormatBool(v.Bool)
	}
	return f
}

// apply turns the match of the rule shape into the outcome the context asks
// for. With no provider every condition counts as unmet.
func (g *ctxGate) apply(meta *ruleMeta, mc *matchCtx) Outcome {
	holds, facts := false, []ContextFact(nil)
	if mc.u.probes != nil {
		holds, facts = g.evaluate(mc)
	}
	if g.relax != "" {
		o := meta.outcome(mc.fact)
		if holds {
			o.Verdict = g.relax
		}
		o.Facts = facts
		return o
	}
	if holds {
		o := meta.outcomeAs(g.escalate, mc.fact)
		o.Facts = facts
		return o
	}
	if g.only || meta.verdict == Allow {
		return Outcome{}
	}
	o := meta.outcome(mc.fact)
	o.Facts = facts
	return o
}
