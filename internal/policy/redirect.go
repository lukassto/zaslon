package policy

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/lukassto/zaslon/internal/shell"
	"github.com/lukassto/zaslon/internal/taint"
)

// Refusal codes of [Engine.Rewrite]. The caller maps each to a message.
const (
	RefuseNoSpec   = "no_spec"
	RefuseShape    = "shape"
	RefuseCompound = "compound"
	RefuseDynamic  = "dynamic"
	RefuseFlag     = "flag"
	RefuseOperand  = "operand"
	RefuseOutside  = "outside"
	RefuseMissing  = "missing"
	RefuseCollide  = "collide"
	RefuseUnsafe   = "unsafe"
	RefuseVerify   = "verify"
)

// RedirectError says why a command was not rewritten.
type RedirectError struct{ Code string }

// Error implements error. The code is a stable identifier, not wording.
func (e *RedirectError) Error() string { return "redirect refused: " + e.Code }

func refuse(code string) error { return &RedirectError{Code: code} }

// RedirectEnv is the world of one rewrite.
type RedirectEnv struct {
	// ProjectDir and Cwd are absolute. TrashDir is the absolute directory that
	// receives moved files, below ProjectDir.
	ProjectDir, Cwd, TrashDir string
}

// Rewrite is the reversible form of a command.
type Rewrite struct {
	// Command is the shell text to run in place of the original.
	Command string
	// Original and Rewritten are the shapes of both: command words and flags
	// with the operands left out, safe for the audit log.
	Original, Rewritten string
}

// RedirectSpec returns the redirect of a built-in rule.
func (e *Engine) RedirectSpec(ruleID string) (RedirectSpec, bool) {
	s, ok := e.redirects[ruleID]
	return s, ok
}

// Rewrite builds the reversible form of the call for a rule. It builds from
// the parsed argument vector, never from the source text, and verifies its own
// result by analysing it again. Any doubt is a [RedirectError].
func (e *Engine) Rewrite(ruleID string, c Call, env RedirectEnv) (Rewrite, error) {
	spec, ok := e.redirects[ruleID]
	if !ok {
		return Rewrite{}, refuse(RefuseNoSpec)
	}
	cmd, err := e.singleCommand(c.Command)
	if err != nil {
		return Rewrite{}, err
	}
	if len(spec.commands) > 0 && !slices.Contains(spec.commands, cmd.Name) {
		return Rewrite{}, refuse(RefuseShape)
	}
	p, err := e.parseRedirect(spec, cmd, env)
	if err != nil {
		return Rewrite{}, err
	}
	steps := e.expandSteps(spec, cmd.Name, p, env)
	for _, st := range steps {
		for _, w := range st {
			if !safeWord(w) {
				return Rewrite{}, refuse(RefuseUnsafe)
			}
		}
	}
	text := joinSteps(steps)
	if err := e.verifyRewrite(text, steps); err != nil {
		return Rewrite{}, err
	}
	if e.deniedByPolicy(c, text) {
		return Rewrite{}, refuse(RefuseUnsafe)
	}
	return Rewrite{Command: text, Original: p.originalShape(cmd.Name), Rewritten: stepShape(spec, cmd.Name, p)}, nil
}

// deniedByPolicy reports whether the engine would deny the rewritten text in
// the context of the original call. An operand can trip another rule (a mixed
// script word is an evasion signal on any command), and a reversible form that
// the hook then blocks helps nobody. Judging the finished text covers every
// present and future rule without a list of operand checks here. Redirects are
// rare, so the second evaluation costs nothing that matters.
func (e *Engine) deniedByPolicy(c Call, text string) bool {
	c.Command = text
	return e.Evaluate(c, taint.State{}).Verdict == Deny
}

// singleCommand returns the one plain command of src: no pipeline, list,
// wrapper, assignment, redirection, substitution, glob or unresolved word.
func (e *Engine) singleCommand(src string) (shell.Command, error) {
	an := e.shell.Analyze(src)
	if an.Unparseable || an.Obscured || an.Dynamic {
		return shell.Command{}, refuse(RefuseDynamic)
	}
	if len(an.Commands) != 1 || len(an.Pipelines) != 1 {
		return shell.Command{}, refuse(RefuseCompound)
	}
	cmd := an.Commands[0]
	if err := plainCommand(cmd); err != nil {
		return shell.Command{}, err
	}
	if !onlyCommand(src, cmd) {
		return shell.Command{}, refuse(RefuseCompound)
	}
	return cmd, nil
}

// plainCommand refuses a command with anything around the bare words.
func plainCommand(cmd shell.Command) error {
	if hasWrapping(cmd) || cmd.Name == "" || cmd.Path != cmd.Name {
		return refuse(RefuseShape)
	}
	if cmd.Dynamic || len(cmd.DynamicArgs) > 0 || len(cmd.GlobArgs) > 0 {
		return refuse(RefuseDynamic)
	}
	return nil
}

// hasWrapping reports whether the command runs inside something: a wrapper, an
// assignment, a redirection, a substitution or an interpreter.
func hasWrapping(cmd shell.Command) bool {
	return len(cmd.Wrappers) > 0 || len(cmd.Assigns) > 0 || len(cmd.Redirects) > 0 || cmd.Sub != "" || cmd.Interpreter != "" || cmd.StdinArgs
}

// onlyCommand reports whether src is exactly the analysed command, optionally
// followed by a comment. Anything else (a trailing &, for one) would be dropped.
func onlyCommand(src string, cmd shell.Command) bool {
	rest, ok := strings.CutPrefix(strings.TrimSpace(src), cmd.Raw)
	if !ok || cmd.Raw == "" {
		return false
	}
	rest = strings.TrimSpace(rest)
	return rest == "" || strings.HasPrefix(rest, "#")
}

// parsed is a command split by a redirect spec.
type parsed struct {
	words, flags, operands []string
}

func (p parsed) originalShape(name string) string {
	return strings.Join(append(append([]string{name}, p.words...), p.flags...), " ")
}

func (e *Engine) parseRedirect(spec RedirectSpec, cmd shell.Command, env RedirectEnv) (parsed, error) {
	for _, a := range cmd.Args {
		if !safeWord(a) {
			return parsed{}, refuse(RefuseUnsafe)
		}
	}
	if len(cmd.Args) < len(spec.Words) || !slices.Equal(cmd.Args[:len(spec.Words)], spec.Words) {
		return parsed{}, refuse(RefuseShape)
	}
	p, err := splitArgs(spec, cmd.Args[len(spec.Words):])
	if err != nil {
		return parsed{}, err
	}
	p.words = spec.Words
	if err := e.checkOperands(spec, p.operands, env); err != nil {
		return parsed{}, err
	}
	return p, nil
}

// splitArgs separates the listed flags from the operands. After "--", when it
// is a listed flag, every word is an operand.
func splitArgs(spec RedirectSpec, rest []string) (parsed, error) {
	var p parsed
	for i, a := range rest {
		if a == "--" && slices.Contains(spec.Flags, a) {
			p.flags = append(p.flags, a)
			p.operands = rest[i+1:]
			return p, nil
		}
		if !strings.HasPrefix(a, "-") || a == "-" {
			p.operands = rest[i:]
			return p, nil
		}
		if !slices.Contains(spec.Flags, a) {
			return parsed{}, refuse(RefuseFlag)
		}
		p.flags = append(p.flags, a)
	}
	return p, nil
}

func (e *Engine) checkOperands(spec RedirectSpec, ops []string, env RedirectEnv) error {
	if len(ops) > e.cfg.Limits.MaxRedirectOperands {
		return refuse(RefuseOperand)
	}
	switch spec.Operands {
	case RedirectOperandsValues:
		for _, o := range ops {
			if !slices.Contains(spec.OperandValues, o) {
				return refuse(RefuseOperand)
			}
		}
	case RedirectOperandsAny:
	case RedirectOperandsPaths:
		return e.checkPaths(ops, env)
	}
	return nil
}

// checkPaths accepts existing paths strictly below the project root (and not
// in its .git or trash directory) whose base names differ, so the move into
// one directory cannot overwrite one of them.
func (e *Engine) checkPaths(ops []string, env RedirectEnv) error {
	if len(ops) == 0 || env.ProjectDir == "" || env.TrashDir == "" {
		return refuse(RefuseOperand)
	}
	root, err := e.fs.EvalSymlinks(env.ProjectDir)
	if err != nil {
		return refuse(RefuseMissing)
	}
	seen := map[string]bool{}
	for _, o := range ops {
		abs := o
		if !filepath.IsAbs(o) {
			abs = filepath.Join(env.Cwd, o)
		}
		if err := e.checkPath(root, abs, env); err != nil {
			return err
		}
		if seen[filepath.Base(abs)] {
			return refuse(RefuseCollide)
		}
		seen[filepath.Base(abs)] = true
	}
	return nil
}

// checkPath refuses a path that is missing, outside the project, the project
// root, in .git or in the trash directory. Symbolic links are resolved first.
func (e *Engine) checkPath(root, abs string, env RedirectEnv) error {
	resolved, err := e.fs.EvalSymlinks(filepath.Clean(abs))
	if err != nil {
		return refuse(RefuseMissing)
	}
	rel, ok := within(root, resolved)
	if !ok || rel == "." || rel == ".git" || strings.HasPrefix(rel, ".git"+string(filepath.Separator)) || insideTrash(root, env, resolved) {
		return refuse(RefuseOutside)
	}
	return nil
}

func within(root, p string) (string, bool) {
	rel, err := filepath.Rel(root, p)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	return rel, true
}

// insideTrash reports whether p is the trash directory or below it.
func insideTrash(root string, env RedirectEnv, p string) bool {
	rel, ok := within(env.ProjectDir, env.TrashDir)
	if !ok {
		return true
	}
	top := filepath.Join(root, strings.SplitN(rel, string(filepath.Separator), 2)[0])
	_, in := within(top, p)
	return in
}

// replaced returns the arguments after the words with the replacements applied.
func (p parsed) replaced(spec RedirectSpec) []string {
	out := make([]string, 0, len(p.words)+len(p.flags)+len(p.operands))
	out = append(out, p.words...)
	for _, f := range p.flags {
		if r, ok := spec.ReplaceFlags[f]; ok {
			f = r
		}
		out = append(out, f)
	}
	for i, o := range p.operands {
		if r, ok := spec.ReplaceFirstOperand[o]; ok && i == 0 {
			o = r
		}
		out = append(out, o)
	}
	return out
}

func (e *Engine) expandSteps(spec RedirectSpec, name string, p parsed, env RedirectEnv) [][]string {
	if len(spec.Steps) == 0 {
		return [][]string{append([]string{name}, p.replaced(spec)...)}
	}
	var out [][]string
	for _, st := range spec.Steps {
		var words []string
		for _, w := range st {
			switch w {
			case redirectArgs:
				words = append(words, p.replaced(spec)...)
			case redirectOperands:
				words = append(words, p.operands...)
			case redirectTrash:
				words = append(words, env.TrashDir)
			default:
				words = append(words, w)
			}
		}
		out = append(out, words)
	}
	return out
}

func stepShape(spec RedirectSpec, name string, p parsed) string {
	if len(spec.Steps) == 0 {
		return strings.Join(append([]string{name}, p.replaced(spec)[:len(p.words)+len(p.flags)]...), " ")
	}
	parts := make([]string, len(spec.Steps))
	for i, st := range spec.Steps {
		parts[i] = strings.Join(st, " ")
	}
	return strings.Join(parts, " && ")
}

// verifyRewrite analyses the rewritten text and demands exactly the intended
// commands with exactly the intended words. A quoting mistake cannot pass it.
func (e *Engine) verifyRewrite(text string, steps [][]string) error {
	an := e.shell.Analyze(text)
	if an.Unparseable || an.Dynamic || an.Obscured || len(an.Commands) != len(steps) {
		return refuse(RefuseVerify)
	}
	for i, c := range an.Commands {
		if !isStep(c, steps[i]) {
			return refuse(RefuseVerify)
		}
	}
	return nil
}

// isStep reports whether c is the plain command of a step, with nothing else.
func isStep(c shell.Command, step []string) bool {
	return c.Name == step[0] && slices.Equal(c.Args, step[1:]) && plainCommand(c) == nil
}
