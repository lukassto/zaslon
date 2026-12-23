package policy

import (
	"fmt"
	"strings"

	"github.com/lukassto/zaslon/internal/shell"
)

// failClosedRule turns input the guard cannot judge into a verdict: a shell
// line that does not parse, text that hides characters, a command word or
// executed code that cannot be resolved, and input over a limit.
type failClosedRule struct {
	ruleMeta
	check       string
	codeRunners map[string]struct{}
	safeTargets []string
	// safeEvals are the single substitutions an eval may run, the init output
	// of well-known tools such as ssh-agent and pyenv.
	safeEvals []string
}

func failClosedPlaceholders() []string { return []string{"cmd", "note", "what"} }

func buildFailClosedRule(spec *RuleSpec, d *deps) (Rule, error) {
	meta, err := newMeta(spec, d, failClosedPlaceholders())
	if err != nil {
		return nil, err
	}
	switch spec.Check {
	case "unparseable", "obscured", "oversize", "dynamic_command":
	default:
		return nil, fmt.Errorf("unknown fail-closed check %q", spec.Check)
	}
	runners, err := d.expandSet(spec.Commands, true)
	if err != nil {
		return nil, err
	}
	safe, err := d.expand(spec.Patterns)
	if err != nil {
		return nil, err
	}
	evals, err := d.expand(spec.Words)
	if err != nil {
		return nil, err
	}
	return &failClosedRule{ruleMeta: meta, check: spec.Check, codeRunners: runners, safeTargets: safe, safeEvals: evals}, nil
}

// Evaluate implements [Rule].
func (r *failClosedRule) Evaluate(u *unit) Outcome {
	if !r.trigger(u) {
		return Outcome{}
	}
	note := firstNote(u)
	if r.check == "dynamic_command" && r.cause(u) == causeRedirect && u.an != nil && u.an.RedirectNote != "" {
		note = u.an.RedirectNote
	}
	return r.outcome(func(name string) string {
		switch name {
		case "note":
			return note
		case "what":
			return u.what
		default:
			return u.commandName()
		}
	})
}

// trigger says whether the unit is input of the kind this rule watches for.
func (r *failClosedRule) trigger(u *unit) bool {
	switch r.check {
	case "unparseable":
		return u.kind == unitShell && u.an.Unparseable
	case "obscured":
		return u.kind == unitShell && u.an.Obscured
	case "oversize":
		return u.kind == unitOversize
	case "dynamic_command":
		return u.kind == unitCommand && r.cause(u) != causeNone
	default:
		return false
	}
}

func firstNote(u *unit) string {
	if u.an != nil && len(u.an.Notes) > 0 {
		return u.an.Notes[0]
	}
	return ""
}

// what makes a command dynamic for this rule.
type dynamicCause int

const (
	causeNone dynamicCause = iota
	// causeCode is a command word or executed code that is not known.
	causeCode
	// causeRedirect is a redirect target that is not known and not below a
	// known scratch location.
	causeRedirect
)

// cause decides whether a dynamic command is a problem and why. An unknown
// command word or an executed string always is. When only a redirect target is
// unknown, a target below a known scratch location is fine.
func (r *failClosedRule) cause(u *unit) dynamicCause {
	c := u.cmd
	if !c.Dynamic {
		return causeNone
	}
	if c.Name == "" || c.Interpreter != "" {
		return causeCode
	}
	if _, runs := r.codeRunners[u.commandName()]; runs {
		if r.safeEval(u) {
			return causeNone
		}
		return causeCode
	}
	for _, rd := range c.Redirects {
		if rd.Dynamic && !r.safeTarget(rd.Target, u.env) {
			return causeRedirect
		}
	}
	if hasDynamicRedirect(c.Redirects) {
		return causeNone
	}
	return causeCode
}

// safeEval reports whether the command is `eval "$(tool args)"` for one of the
// listed tools, the usual way to load the environment such a tool prints.
func (r *failClosedRule) safeEval(u *unit) bool {
	c := u.cmd
	return u.commandName() == "eval" && len(c.Args) == 1 && len(c.Redirects) == 0 && anyWild(r.safeEvals, unquote(c.Args[0]))
}

func hasDynamicRedirect(rs []shell.Redirect) bool {
	for _, r := range rs {
		if r.Dynamic {
			return true
		}
	}
	return false
}

func (r *failClosedRule) safeTarget(t string, env *pathEnv) bool {
	if x := env.expandHome(t); !strings.ContainsAny(x, "$`") {
		return true
	}
	t = unquote(t)
	for _, p := range r.safeTargets {
		if strings.HasPrefix(t, p) {
			return true
		}
	}
	return false
}
