package app

import (
	_ "embed" // redirect.yml is part of the binary, so a missing file cannot mean "redirect everything".
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/lukassto/zaslon/internal/hook"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/taint"
)

//go:embed data/redirect.yml
var redirectYAML []byte

// trashStamp names the per-call directory inside the trash directory. The
// nanoseconds keep two calls in the same second apart.
const trashStamp = "20060102T150405.000000000Z"

// Redirect is the redirect setting of an [Evaluator]. The zero value is off.
type Redirect struct {
	Enabled bool
	// Rules are rule ids or packs ("git.*") that may be redirected.
	Rules []string
	// AutoRun answers allow for a rewritten ask. Off, the host shows the new
	// input and asks.
	AutoRun bool
	// TrashDir is the directory below the project that receives moved files.
	TrashDir string
	// Now supplies the time of the trash directory name. Nil switches the redirect off.
	Now func() time.Time

	never []string
}

// RedirectSource is implemented by a judge that can rewrite a command into
// its reversible form. The policy engine does, test fakes need not.
type RedirectSource interface {
	RedirectSpec(ruleID string) (policy.RedirectSpec, bool)
	Rewrite(ruleID string, c policy.Call, env policy.RedirectEnv) (policy.Rewrite, error)
}

type redirectData struct {
	Never []string `yaml:"never"`
}

// NewRedirect fills the embedded protection list into a setting.
func NewRedirect(r Redirect) (Redirect, error) {
	var d redirectData
	if err := yaml.Unmarshal(redirectYAML, &d); err != nil {
		return Redirect{}, fmt.Errorf("redirect data: %w", err)
	}
	if len(d.Never) == 0 {
		return Redirect{}, errors.New("redirect data: never must not be empty")
	}
	r.never = d.Never
	return r, nil
}

// Eligible reports whether a rule id may be redirected by this setting. A
// setting that did not go through [NewRedirect] has no protection list and
// redirects nothing.
func (r Redirect) Eligible(id string) bool {
	if !r.Enabled || len(r.never) == 0 || hasAnyPrefix(id, r.never) {
		return false
	}
	for _, p := range r.Rules {
		if p == id || strings.HasSuffix(p, ".*") && strings.HasPrefix(id, strings.TrimSuffix(p, "*")) {
			return true
		}
	}
	return false
}

// redirected is the result of a successful redirect.
type redirected struct {
	rule      string
	command   string
	original  string
	rewritten string
	note      string
	input     map[string]any
	verdict   string
}

// gate holds what stops a redirect before the rewrite is even tried.
type gate struct {
	st       taint.State
	approved bool
	hits     int
	observed bool
}

// redirect tries to turn the final decision into a rewritten command. It
// returns false whenever anything is in doubt, and the decision then stands as
// it was. The rewritten command is judged again like any other call and must be
// an allow.
func (e *Evaluator) redirect(in hook.Input, call policy.Call, d policy.Decision, g gate) (redirected, bool) {
	src, ok := e.d.Judge.(RedirectSource)
	if !ok || !e.redirectable(in, call, d, g) {
		return redirected{}, false
	}
	rw, err := src.Rewrite(d.RedirectRule, call, e.redirectEnv(call))
	if err != nil {
		return redirected{}, false
	}
	in2 := withCommand(in, rw.Command)
	call2 := BuildCall(in2, e.d.Call)
	if e.egressGuard(in2, call2, e.mcpGuard(in2, call2, g.st, e.judge(in2, call2, g.st))).Verdict != policy.Allow {
		return redirected{}, false
	}
	spec, _ := src.RedirectSpec(d.RedirectRule)
	return redirected{
		rule: d.RedirectRule, command: rw.Command, original: rw.Original, rewritten: rw.Rewritten, note: spec.Note,
		input: in2.ToolInput, verdict: e.redirectVerdict(d),
	}, true
}

// redirectable holds the conditions that stop a redirect before the rewrite is tried.
func (e *Evaluator) redirectable(in hook.Input, call policy.Call, d policy.Decision, g gate) bool {
	r := e.d.Redirect
	if !r.Eligible(d.RedirectRule) || r.Now == nil || in.ToolName != toolBash || call.Command == "" {
		return false
	}
	return g.clear() && plainVerdict(d)
}

// clear reports that nothing about the session or the call forbids a redirect.
func (g gate) clear() bool { return !g.st.Tainted && !g.approved && g.hits == 0 && !g.observed }

// plainVerdict reports whether d is the plain verdict of its redirect rule: an
// ask or an allow that neither context escalation raised (it carries facts)
// nor a guard after the engine replaced (a different rule id).
func plainVerdict(d policy.Decision) bool {
	if len(d.Facts) > 0 {
		return false
	}
	return d.Verdict == policy.Allow || d.Verdict == policy.Ask && d.RuleID == d.RedirectRule
}

// withCommand copies the input with a new command and every other field kept,
// because updatedInput replaces the whole tool input.
func withCommand(in hook.Input, command string) hook.Input {
	fields := make(map[string]any, len(in.ToolInput))
	for k, v := range in.ToolInput {
		fields[k] = v
	}
	fields["command"] = command
	in.ToolInput = fields
	return in
}

// redirectVerdict is the verdict that goes with the rewritten input. An ask
// stays an ask unless the setting says to run it, so a host that ignores
// updatedInput still asks about the original. An allow leaves the decision to the host, as an allow always does.
func (e *Evaluator) redirectVerdict(d policy.Decision) string {
	switch {
	case d.Verdict == policy.Allow:
		return ""
	case e.d.Redirect.AutoRun:
		return hook.VerdictAllow
	default:
		return hook.VerdictAsk
	}
}

func (e *Evaluator) redirectEnv(call policy.Call) policy.RedirectEnv {
	stamp := e.d.Redirect.Now().UTC().Format(trashStamp)
	return policy.RedirectEnv{
		ProjectDir: call.ProjectDir, Cwd: call.Cwd,
		TrashDir: filepath.Join(call.ProjectDir, e.d.Redirect.TrashDir, stamp),
	}
}

// redirectDecision turns the decision into the answer that carries the rewritten input.
func (e *Evaluator) redirectDecision(out hook.Decision, rd redirected) hook.Decision {
	out.Verdict = rd.verdict
	out.UpdatedInput = &hook.UpdatedInput{Fields: rd.input}
	out.Notice = e.d.Msg.Text("app.redirect.notice", "rule", rd.rule, "note", rd.note, "command", rd.command)
	return out
}
