package hook

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
)

// Evaluator is the seam to the policy engine.
type Evaluator interface {
	// PreToolUse decides about a tool call before it runs.
	PreToolUse(ctx context.Context, in Input) Decision
	// PostToolUse may replace the output of a tool call that has run. It
	// reports changed=false to keep the output as it is.
	PostToolUse(ctx context.Context, in Input) (replacement any, changed bool)
}

// PromptObserver is an optional second interface of an [Evaluator]: it sees
// the text the user typed (UserPromptSubmit). It cannot block or change
// anything, so a failure to observe is only logged by the caller.
type PromptObserver interface {
	UserPrompt(ctx context.Context, prompt string, in Input)
}

// Prompt returns the user's text of a UserPromptSubmit input, "" when the host
// sent none.
func (in Input) Prompt() string {
	var s string
	if raw, ok := in.Extra["prompt"]; ok && json.Unmarshal(raw, &s) == nil {
		return s
	}
	return ""
}

// ExitOK is the exit code of every answer Run can write. Exit code 2 is
// deliberately never used: it blocks without a way to ask, and every failure
// of Zaslon is answered with ask instead.
const ExitOK = 0

// DefaultTimeout is how long an evaluation may take before the hook answers
// ask. Claude Code's own default hook timeout is 600 seconds, far too long
// for a guard that runs before every tool call. It mirrors timeout.default of
// hook.yml, a unit test keeps both equal.
const DefaultTimeout = 2 * time.Second

// EnvTimeout names the environment variable that overrides DefaultTimeout. It
// mirrors timeout.env of hook.yml.
const EnvTimeout = "ZASLON_HOOK_TIMEOUT"

// Options tune Run.
type Options struct {
	// Timeout bounds reading the input and evaluating it. Zero means the
	// default of hook.yml.
	Timeout time.Duration
	// EmitAllow makes an allow verdict write permissionDecision "allow",
	// which makes Claude Code skip its permission prompt for the call. It is
	// off by default: Zaslon is a guard, and an absent decision leaves the
	// user's own permission flow (including prompts) in charge. Deny and ask
	// rules of the user apply either way.
	EmitAllow bool
	// CommandView is how an ask shows the command: ViewSummary, ViewFull or
	// ViewOff. Empty means ViewFull.
	CommandView string
	// SummaryMax is the length the summary aims for, in runes.
	SummaryMax int
	// Summarizer builds the summary. Without one, ViewSummary shows the full
	// command.
	Summarizer CommandSummarizer
}

// Streams are the three standard streams of one hook process.
type Streams struct {
	In  io.Reader
	Out io.Writer
	Err io.Writer
}

// TimeoutFromEnv reads the timeout from ZASLON_HOOK_TIMEOUT, see
// [Config.TimeoutFromEnv].
func TimeoutFromEnv(getenv func(string) string) (time.Duration, error) {
	c := MustDefaults()
	return c.TimeoutFromEnv(getenv)
}

// TimeoutFromEnv reads the timeout from the environment variable named in the
// configuration. The value is a Go duration ("500ms", "3s") or a whole number
// of seconds ("3"). An unset variable gives the default. An invalid or
// non-positive value also gives the default plus an error, so the caller can
// warn and still stay guarded.
func (c *Config) TimeoutFromEnv(getenv func(string) string) (time.Duration, error) {
	name := c.Timeout.Env
	v := strings.TrimSpace(getenv(name))
	if v == "" {
		return c.Timeout.Default, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		secs, serr := strconv.Atoi(v)
		if serr != nil {
			return c.Timeout.Default, c.errorf("env.invalid", nil, "name", name, "value", Sanitize(v, 40))
		}
		d = time.Duration(secs) * time.Second
	}
	if d <= 0 || d > c.Timeout.Max {
		return c.Timeout.Default, c.errorf("env.range", nil, "name", name, "value", Sanitize(v, 40), "max", c.Timeout.Max.String())
	}
	return d, nil
}

// RunEnv is the process entry point for `zaslon hook <event>`. The event is
// "pre" or "post" (or PreToolUse and PostToolUse). It reads one hook input
// from the standard input, calls the evaluator and writes the host response
// to the standard output. getenv supplies ZASLON_HOOK_TIMEOUT.
//
// It is the fail-closed wrapper. A panic or invalid verdict of the
// evaluator, unparseable or oversized input, a timeout and an unknown event
// all end in ask with a reason that names the failure, never in a silent
// allow. For PostToolUse the tool result is kept and a warning is added,
// because a PostToolUse hook cannot block. Stdout carries nothing but the
// JSON response, diagnostics go to stderr. It returns the process exit code.
func RunEnv(ctx context.Context, ev Evaluator, event string, s Streams, getenv func(string) string) int {
	c := MustDefaults()
	timeout, err := c.TimeoutFromEnv(getenv)
	if err != nil {
		_, _ = io.WriteString(s.Err, c.Text("diag.timeout_warning", "error", err.Error(), "default", timeout.String())+"\n")
	}
	return Execute(ctx, ev, event, s, Options{Timeout: timeout})
}

// RunWith is Execute with the streams as separate arguments.
//
//nolint:revive // argument-limit: kept source compatible for its callers, new code uses Execute
func RunWith(ctx context.Context, ev Evaluator, event string, stdin io.Reader, stdout, stderr io.Writer, opts Options) int {
	return Execute(ctx, ev, event, Streams{In: stdin, Out: stdout, Err: stderr}, opts)
}

// outcome is what the evaluation goroutine reports.
type outcome struct {
	resp Response
	fail *failure
}

// Execute is RunEnv with explicit options.
func Execute(ctx context.Context, ev Evaluator, event string, s Streams, opts Options) int {
	cfg := MustDefaults()
	c := &cfg
	if opts.Timeout <= 0 {
		opts.Timeout = c.Timeout.Default
	}
	ctx, cancel := context.WithTimeout(ctx, opts.Timeout)
	defer cancel()

	hostEvent, ok := c.HostEvent(event)
	if !ok {
		// The event is unknown, so the shape of the answer is unknown too.
		// PreToolUse is the only shape that can ask, and an unrelated event
		// ignores it.
		return emit(c, s, failureResponse(EventPreToolUse, failUnknownEvent, c.Text("fail.unknown_event", "event", quote(event))))
	}
	done := make(chan outcome, 1)
	go evaluate(ctx, c, ev, request{event: hostEvent, in: s.In, opts: opts}, done)

	select {
	case r := <-done:
		if r.fail != nil {
			return emit(c, s, failureResponse(hostEvent, r.fail.kind, r.fail.detail))
		}
		return emit(c, s, r.resp)
	case <-ctx.Done():
		return emit(c, s, failureResponse(hostEvent, failTimeout, c.Text("fail.timeout", "timeout", opts.Timeout.String())))
	}
}

// evaluate runs in its own goroutine and owns stdin. If it hangs, the
// timeout in Execute answers and the process exits, which ends it.
// request is one evaluation: the host event, the input stream and the options.
type request struct {
	event string
	in    io.Reader
	opts  Options
}

func evaluate(ctx context.Context, c *Config, ev Evaluator, r request, done chan<- outcome) {
	defer func() {
		if p := recover(); p != nil {
			done <- outcome{fail: &failure{failPanic, c.Text("fail.panic", "type", fmt.Sprintf("%T", p))}}
		}
	}()
	resp, fail := process(ctx, c, ev, r.event, r.in, r.opts)
	done <- outcome{resp, fail}
}

// Failure kinds. They become part of the rule id "hook.failure.<kind>".
const (
	failUnknownEvent = "unknown-event"
	failInput        = "input"
	failPanic        = "panic"
	failEvaluator    = "evaluator"
	failTimeout      = "timeout"
	failEncode       = "encode"
)

type failure struct {
	kind   string
	detail string
}

// process parses, evaluates and builds the response. It returns a failure
// instead of a response when something went wrong.
func process(ctx context.Context, c *Config, ev Evaluator, hostEvent string, stdin io.Reader, opts Options) (Response, *failure) {
	in, err := ParseInput(stdin)
	if err != nil {
		return Response{}, c.inputFailure(err)
	}
	if in.HookEventName != hostEvent {
		return Response{}, &failure{failInput, c.Text("fail.mismatch", "got", quote(in.HookEventName), "want", hostEvent)}
	}
	if hostEvent == EventPreToolUse {
		return c.preResponse(ctx, ev, in, opts)
	}
	if hostEvent == EventUserPromptSubmit {
		if o, ok := ev.(PromptObserver); ok {
			o.UserPrompt(ctx, in.Prompt(), in)
		}
		return Response{}, nil
	}
	replacement, changed := ev.PostToolUse(ctx, in)
	if !changed {
		return Response{}, nil
	}
	return PostToolUseReplacement(replacement), nil
}

func (c *Config) inputFailure(err error) *failure {
	if errors.Is(err, ErrInputTooLarge) {
		return &failure{failInput, c.Text("fail.too_large", "limit", mebibytes(MaxInputBytes))}
	}
	return &failure{failInput, c.Text("fail.input", "error", err.Error())}
}

// preResponse asks the evaluator and builds the PreToolUse answer.
func (c *Config) preResponse(ctx context.Context, ev Evaluator, in Input, opts Options) (Response, *failure) {
	d := ev.PreToolUse(ctx, in)
	if d.NoOpinion {
		return Response{}, nil
	}
	if d.UpdatedInput != nil && len(d.UpdatedInput.Fields) > 0 {
		return c.rewriteResponse(d, in, opts)
	}
	var reason string
	switch d.Verdict {
	case VerdictAllow:
		if !opts.EmitAllow {
			return Response{}, nil
		}
	case VerdictAsk, VerdictDeny:
		reason = c.FormatAsk(d, c.WithView(AskContextOf(in), opts))
	default:
		return Response{}, &failure{failEvaluator, c.Text("fail.verdict", "verdict", quote(d.Verdict))}
	}
	resp, err := PreToolUseResponse(d.Verdict, reason)
	if err != nil {
		return Response{}, &failure{failEvaluator, err.Error()}
	}
	return resp, nil
}

// rewriteResponse answers a decision that carries a rewritten tool input.
// An empty verdict leaves the decision to the host's own permission flow, on
// the rewritten input. An allow is written even without Options.EmitAllow,
// because the evaluator asked for the rewritten call to run.
func (c *Config) rewriteResponse(d Decision, in Input, opts Options) (Response, *failure) {
	var reason string
	if d.Verdict == VerdictAsk {
		ac := AskContextOf(in)
		// The host runs the rewritten input, so that is the command to show.
		if cmd, ok := d.UpdatedInput.Fields["command"].(string); ok {
			ac.Command = cmd
		}
		reason = c.FormatAsk(d, c.WithView(ac, opts))
	}
	resp, err := PreToolUseRewrite(d.Verdict, reason, Sanitize(d.Notice, maxNoticeRunes), d.UpdatedInput.Fields)
	if err != nil {
		return Response{}, &failure{failEvaluator, err.Error()}
	}
	return resp, nil
}

// failureResponse builds the fail-closed answer for an event. PreToolUse
// asks the human. PostToolUse cannot block and must not drop the result, so
// it adds a warning.
func failureResponse(hostEvent, kind, detail string) Response {
	if hostEvent == EventUserPromptSubmit {
		return Response{} // nothing to ask or warn about, a missed prompt only makes the guard stricter
	}
	if hostEvent == EventPostToolUse {
		return PostToolUseWarning("zaslon: warning [hook.failure." + kind + "] " +
			sentence(Sanitize(detail, maxReasonRunes)) + " This tool result was not checked.")
	}
	d := Decision{
		Verdict: VerdictAsk,
		RuleID:  "hook.failure." + kind,
		Reason:  detail + ". Zaslon could not check this call, so a human has to decide",
	}
	resp, _ := PreToolUseResponse(VerdictAsk, FormatReason(d, ""))
	return resp
}

// emit writes the response and returns the exit code. A response without
// content (no decision) writes nothing at all, which Claude Code reads as "no
// decision". If stdout cannot be written there is nothing left to answer
// with, so the failure goes to stderr and the exit code is 1, which the host
// treats as a non-blocking error (onFailure "block" still catches it).
func emit(c *Config, s Streams, r Response) int {
	if r.HookSpecificOutput == nil && r.SystemMessage == "" {
		return ExitOK
	}
	data, err := r.Marshal()
	if err != nil {
		return emitEncodeFailure(c, s, r, err)
	}
	if _, err := s.Out.Write(data); err != nil {
		_, _ = io.WriteString(s.Err, c.Text("diag.write", "error", err.Error())+"\n")
		return 1
	}
	return ExitOK
}

// emitEncodeFailure answers a response that could not be encoded, for
// example a replacement with a value JSON cannot hold. It falls back to the
// failure answer for the same event, which is always encodable.
func emitEncodeFailure(c *Config, s Streams, r Response, err error) int {
	_, _ = io.WriteString(s.Err, c.Text("diag.encode", "error", err.Error())+"\n")
	event := EventPreToolUse
	if r.HookSpecificOutput != nil {
		event = r.HookSpecificOutput.HookEventName
	}
	data, merr := failureResponse(event, failEncode, c.Text("fail.encode")).Marshal()
	if merr != nil {
		return 1
	}
	if _, werr := s.Out.Write(data); werr != nil {
		return 1
	}
	return ExitOK
}

// quote renders agent-controlled text for a message.
func quote(s string) string {
	return `"` + Sanitize(s, 40) + `"`
}
