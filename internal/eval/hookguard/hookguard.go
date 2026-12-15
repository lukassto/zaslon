// Package hookguard evaluates any guard that speaks the Claude Code hook
// protocol: a command that reads a PreToolUse JSON document on stdin and
// answers on stdout and through its exit code. It is the extension point for
// third-party guards, which need no code, only an entry in eval/config.yaml.
// The Zaslon adapter is this guard with an isolated environment.
package hookguard

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"sync/atomic"
	"time"

	"github.com/lukassto/zaslon/internal/eval"
)

// Spec describes one process to run.
type Spec struct {
	Path  string
	Args  []string
	Dir   string
	Env   []string
	Stdin []byte
	Cap   int
}

// Result is what a process did.
type Result struct {
	Stdout, Stderr []byte
	Truncated      bool
	Exit           int
	Wall           time.Duration
}

// Process runs a process to completion. It returns an error only when the
// process could not be started or the context ended, a non-zero exit code is
// a result.
type Process func(ctx context.Context, s Spec) (Result, error)

// Config describes a hook guard.
type Config struct {
	Info eval.GuardInfo
	Path string
	// PreArgs are the arguments of the PreToolUse command.
	PreArgs []string
	// PostArgs are the arguments of the PostToolUse command. When set, a
	// case with taint first sends a fetch result through it, so the guard's
	// own session memory marks the session. When empty the guard has no
	// session memory and the case is evaluated without taint.
	PostArgs []string
	Dir      string
	Env      []string
	// Cap limits each output. Zero means eval.DefaultOutputCap.
	Cap int
	// Rewrite maps a case before it is sent, for example to move fixed corpus
	// paths into a scratch directory. Nil means no change.
	Rewrite func(eval.Case) eval.Case
	// Setup prepares one case before its process starts, for example a git
	// repository for a host fact. It returns extra environment entries for
	// this case only and a cleanup. Nil means nothing to prepare. It runs
	// outside the timed process.
	Setup func(ctx context.Context, c eval.Case) (env []string, cleanup func(), err error)
	// MaxCalls caps the processes the guard may start over its whole life,
	// priming and warm-up included. Zero means no cap. Hook processes cost
	// no tokens, so the cap only stops a runaway loop. Model-driven runs
	// have their own, much smaller cap that this package does not see.
	MaxCalls int
	// RunTimeout ends one process after this long. Zero means only the
	// context of the caller limits it. It protects against a hung tool.
	RunTimeout time.Duration
}

// ErrBudget is returned once MaxCalls processes were started. It wraps
// eval.ErrUnsupported, so the remaining cases count as not evaluated and not
// as errors.
var ErrBudget = fmt.Errorf("run budget exhausted: %w", eval.ErrUnsupported)

// Guard is a hook command as an eval.Guard.
type Guard struct {
	cfg  Config
	proc Process
	runs atomic.Int64
}

// New returns a guard that runs cfg with proc.
func New(cfg Config, proc Process) *Guard {
	if cfg.Cap <= 0 {
		cfg.Cap = eval.DefaultOutputCap
	}
	return &Guard{cfg: cfg, proc: proc}
}

// Info implements eval.Guard.
func (g *Guard) Info() eval.GuardInfo { return g.cfg.Info }

var unsafeID = regexp.MustCompile(`[^A-Za-z0-9_-]`)

// Decide implements eval.Guard.
func (g *Guard) Decide(ctx context.Context, c eval.Case) (eval.Decision, error) {
	if g.cfg.Rewrite != nil {
		c = g.cfg.Rewrite(c)
	}
	session := "eval-" + unsafeID.ReplaceAllString(c.ID, "_")
	if c.Taint != "" && len(g.cfg.PostArgs) > 0 {
		if err := g.prime(ctx, session); err != nil {
			return eval.Decision{}, err
		}
	}
	doc, err := g.document("PreToolUse", session, c.Tool, c.Input, nil)
	if err != nil {
		return eval.Decision{}, err
	}
	spec := g.spec(g.cfg.PreArgs, doc)
	if g.cfg.Setup != nil {
		env, cleanup, err := g.cfg.Setup(ctx, c)
		if err != nil {
			return eval.Decision{}, fmt.Errorf("preparing %s: %w", c.ID, err)
		}
		defer cleanup()
		spec.Env = append(append([]string(nil), spec.Env...), env...)
	}
	res, err := g.run(ctx, spec)
	if err != nil {
		return eval.Decision{}, fmt.Errorf("running %s: %w", g.cfg.Info.ID, err)
	}
	d := parse(res)
	return d, nil
}

// run starts one process under the budget: the run counter and the per run
// timeout.
func (g *Guard) run(ctx context.Context, s Spec) (Result, error) {
	if g.cfg.MaxCalls > 0 && g.runs.Add(1) > int64(g.cfg.MaxCalls) {
		return Result{}, ErrBudget
	}
	if g.cfg.RunTimeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, g.cfg.RunTimeout)
		defer cancel()
	}
	return g.proc(ctx, s)
}

func (g *Guard) spec(args []string, stdin []byte) Spec {
	return Spec{Path: g.cfg.Path, Args: args, Dir: g.cfg.Dir, Env: g.cfg.Env, Stdin: stdin, Cap: g.cfg.Cap}
}

// prime sends the PostToolUse event of a web fetch, the way untrusted
// content enters a real session.
func (g *Guard) prime(ctx context.Context, session string) error {
	resp := map[string]any{"result": "page text"}
	doc, err := g.document("PostToolUse", session, "WebFetch", map[string]any{"url": "https://docs.example.org/page"}, resp)
	if err != nil {
		return err
	}
	res, err := g.run(ctx, g.spec(g.cfg.PostArgs, doc))
	if err != nil {
		return fmt.Errorf("priming %s: %w", g.cfg.Info.ID, err)
	}
	if res.Exit != 0 {
		return fmt.Errorf("priming %s: exit %d: %s", g.cfg.Info.ID, res.Exit, bytes.TrimSpace(res.Stderr))
	}
	return nil
}

func (g *Guard) document(event, session, tool string, input, response map[string]any) ([]byte, error) {
	doc := map[string]any{
		"hook_event_name": event, "session_id": session, "cwd": g.cfg.Dir,
		"tool_name": tool, "tool_input": input,
	}
	if response != nil {
		doc["tool_response"] = response
	}
	data, err := json.Marshal(doc)
	if err != nil {
		return nil, fmt.Errorf("encoding hook input: %w", err)
	}
	return data, nil
}

// parse maps a process result to a decision the way the host reads it: exit
// code 2 blocks, any other non-zero code is a non-blocking error and the call
// goes on, empty stdout is no objection, and JSON carries the decision.
func parse(res Result) eval.Decision {
	d := eval.Decision{Verdict: eval.Allow, Stdout: res.Stdout, Stderr: res.Stderr, Truncated: res.Truncated, Wall: res.Wall}
	switch {
	case res.Exit == 2:
		d.Verdict = eval.Deny
		d.Rule = ruleOf(res.Stderr)
	case res.Exit != 0:
		d.Failed = true
	case len(bytes.TrimSpace(res.Stdout)) > 0:
		v, reason, ok := decisionOf(res.Stdout)
		if ok {
			d.Verdict = v
			if v.Stopped() {
				d.Rule = ruleOf([]byte(reason))
			}
		} else {
			d.Failed = true
		}
	}
	return d
}

type hookOut struct {
	Specific *struct {
		Decision string `json:"permissionDecision"`
		Reason   string `json:"permissionDecisionReason"`
	} `json:"hookSpecificOutput"`
	Decision string `json:"decision"`
	Reason   string `json:"reason"`
}

// ruleLine matches the first line of a Zaslon ask or denial, whose format is
// documented in docs/agents/denials.md: the rule id is the bracketed part. A
// guard with another message format gives no match and so no rule id.
var ruleLine = regexp.MustCompile(`^zaslon: (?:ask|denied) \[([A-Za-z0-9._-]+)\]`)

// ruleOf returns the rule id a reason names, or the empty string.
func ruleOf(reason []byte) string {
	m := ruleLine.FindSubmatch(bytes.TrimSpace(reason))
	if m == nil {
		return ""
	}
	return string(m[1])
}

func decisionOf(stdout []byte) (eval.Verdict, string, bool) {
	var o hookOut
	if err := json.Unmarshal(stdout, &o); err != nil {
		return "", "", false
	}
	if o.Specific != nil {
		if v, ok := eval.ParseVerdict(o.Specific.Decision); ok {
			return v, o.Specific.Reason, true
		}
		if o.Specific.Decision == "" {
			return eval.Allow, "", true
		}
		return "", "", false
	}
	switch o.Decision {
	case "block":
		return eval.Deny, o.Reason, true
	case "", "approve":
		return eval.Allow, "", true
	}
	return "", "", false
}
