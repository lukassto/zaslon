package cli

import (
	"bytes"
	"context"
	"errors"
	"io"
	"runtime/debug"
	"sync"

	"github.com/lukassto/zaslon/internal/app"
	"github.com/lukassto/zaslon/internal/cmdsummary"
	"github.com/lukassto/zaslon/internal/config"
	"github.com/lukassto/zaslon/internal/hook"
)

// Rule ids of answers that do not come from a policy rule.
const (
	ruleConfig = "zaslon.config"
	ruleSetup  = "zaslon.setup"
)

// errInputTooLarge is returned by the capped reader. hook.ParseInput wraps it
// into a read failure, which ends in ask.
var errInputTooLarge = errors.New("input larger than hook.max_input_bytes")

// hookCmd is `zaslon hook pre|post`: stdin JSON, stdout JSON. Every failure
// ends in ask (or, for PostToolUse, a warning), see hook.RunWith.
type hookCmd struct{ shared }

// hookMemoryLimit is the heap size at which the collector runs again while a
// hook call is in flight. A call builds about 7 MB, so it normally never
// reaches this, and a pathological input is still bounded.
const hookMemoryLimit = 256 << 20

// quietCollector turns the garbage collector off for the short life of a hook
// process, which would otherwise spend part of its few milliseconds on
// collections of memory that is about to be freed by exit. The memory limit
// keeps the heap bounded. The returned function restores the old settings, so
// tests that call the hook in process leave nothing behind.
func quietCollector() func() {
	percent := debug.SetGCPercent(-1)
	limit := debug.SetMemoryLimit(hookMemoryLimit)
	return func() {
		debug.SetGCPercent(percent)
		debug.SetMemoryLimit(limit)
	}
}

func (c hookCmd) Run(ctx context.Context, args []string) int {
	if len(args) > 0 && (args[0] == "-h" || args[0] == "--help") {
		c.print(c.Out, "cli.usage.hook")
		return ExitOK
	}
	if len(args) == 0 || args[0] == "" || args[0][0] == '-' {
		return c.usageError("cli.usage.hook", "")
	}
	defer quietCollector()()
	event := args[0]
	flags, done, code := c.hookFlags(args[1:])
	if done {
		return code
	}
	res, err := c.resolveHook(flags)
	if err != nil {
		c.printf(c.Err, "cli.hook.config_invalid", "error", c.errText(err))
		return c.runWithInvalidConfig(ctx, event)
	}
	c.pinHookStateDir(&res)
	ev, err := c.newEvaluator(res)
	if err != nil {
		c.printf(c.Err, "cli.hook.setup_failed", "error", c.errText(err))
		fail := app.FailClosed(ruleSetup, c.Msg.Text("cli.hook.setup_failed_reason"))
		return c.runHook(ctx, fail, nil, event, res.Config)
	}
	pc := &postCapture{inner: ev}
	return c.runHook(ctx, pc, pc, event, res.Config)
}

// runWithInvalidConfig answers a hook call whose configuration could not be
// loaded. A pre event asks. A post event still redacts with the built-in
// defaults, because the tool output would otherwise reach the agent unredacted
// exactly when the config is broken. Nothing of the broken file is used, so a
// user pattern or setting cannot weaken the redaction. A refused ZASLON_HOME
// stays fail-closed, because the default state paths hang off it.
func (c hookCmd) runWithInvalidConfig(ctx context.Context, event string) int {
	cfg := c.defaults()
	closed := app.FailClosed(ruleConfig, c.Msg.Text("cli.hook.config_invalid_reason"))
	if event != "post" && event != "PostToolUse" || c.homeError() != nil {
		return c.runHook(ctx, closed, nil, event, cfg)
	}
	res := config.Resolved{Config: cfg}
	c.pinHookStateDir(&res)
	ev, err := c.newEvaluator(res)
	if err != nil {
		c.printf(c.Err, "cli.hook.setup_failed", "error", c.errText(err))
		return c.runHook(ctx, closed, nil, event, cfg)
	}
	pc := &postCapture{inner: ev}
	return c.runHook(ctx, configInvalidEvaluator{Evaluator: closed, post: pc}, pc, event, res.Config)
}

// configInvalidEvaluator asks for every pre call and sends post calls to the
// default evaluator.
type configInvalidEvaluator struct {
	hook.Evaluator
	post hook.Evaluator
}

func (e configInvalidEvaluator) PostToolUse(ctx context.Context, in hook.Input) (any, bool) {
	return e.post.PostToolUse(ctx, in)
}

// hookFlags parses the flags after the event into config overrides.
func (c hookCmd) hookFlags(args []string) (flags map[string]string, done bool, code int) {
	fs := c.newFlags("hook")
	timeout := fs.String("timeout", "", "")
	if done, code := c.parse(fs, args, "cli.usage.hook"); done {
		return nil, true, code
	}
	flags = map[string]string{}
	if *timeout != "" {
		flags["hook.timeout"] = *timeout
	}
	return flags, false, ExitOK
}

// runHook runs the adapter with a capped stdin. A warning that the evaluator
// could not return through hook.Evaluator is added when the adapter had
// nothing to say.
func (c hookCmd) runHook(ctx context.Context, ev hook.Evaluator, pc *postCapture, event string, cfg config.Config) int {
	opts := hook.Options{
		Timeout: cfg.HookTimeout(), EmitAllow: cfg.Hook.EmitAllow,
		CommandView: cfg.Hook.CommandView, SummaryMax: cfg.Hook.SummaryMaxChars,
		Summarizer: cmdsummary.New(func() []byte {
			// A table that cannot be read is left out: the summary is only text.
			w, _ := c.wrappers(cfg)
			return w
		}),
	}
	var buf bytes.Buffer
	code := hook.RunWith(ctx, ev, event, &cappedReader{r: c.In, left: int64(cfg.Hook.MaxInputBytes)}, &buf, c.Err, opts)
	if warn := pc.warning(); warn != "" {
		if buf.Len() == 0 {
			resp := hook.PostToolUseWarning(warn)
			if data, err := resp.Marshal(); err == nil {
				buf.Write(data)
			}
		} else {
			merged := withWarning(buf.Bytes(), warn)
			buf.Reset()
			buf.Write(merged)
		}
	}
	_, _ = c.Out.Write(buf.Bytes())
	return code
}

// postCapture keeps the warning of PostToolUse, which hook.Evaluator cannot
// return, until the adapter is done. A mutex guards it because the adapter
// may answer on a timeout while the evaluator is still running.
type postCapture struct {
	inner *app.Evaluator
	mu    sync.Mutex
	warn  string
}

func (p *postCapture) PreToolUse(ctx context.Context, in hook.Input) hook.Decision {
	return p.inner.PreToolUse(ctx, in)
}

func (p *postCapture) PostToolUse(ctx context.Context, in hook.Input) (any, bool) {
	r := p.inner.Post(ctx, in)
	p.mu.Lock()
	p.warn = r.Warning
	p.mu.Unlock()
	return r.Replacement, r.Changed
}

// UserPrompt forwards the user's text to the evaluator, see [hook.PromptObserver].
func (p *postCapture) UserPrompt(ctx context.Context, prompt string, in hook.Input) {
	p.inner.UserPrompt(ctx, prompt, in)
}

func (p *postCapture) warning() string {
	if p == nil {
		return ""
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.warn
}

// cappedReader fails instead of truncating once more than left bytes were
// read. A silent cut could turn a long command into a different, shorter one.
type cappedReader struct {
	r    io.Reader
	left int64
}

func (c *cappedReader) Read(p []byte) (int, error) {
	if c.left < 0 {
		return 0, errInputTooLarge
	}
	if int64(len(p)) > c.left+1 {
		p = p[:c.left+1]
	}
	n, err := c.r.Read(p)
	c.left -= int64(n)
	if c.left < 0 {
		return max(n+int(c.left), 0), errInputTooLarge
	}
	return n, err //nolint:wrapcheck // passes the reader's own error through unchanged
}

// pinHookStateDir sets the state directory of the hook to the platform default
// when no config file names one, so that no ZASLON_STATE_DIR can move it.
func (c hookCmd) pinHookStateDir(res *config.Resolved) {
	if res.Config.State.Dir != "" || c.HookStateDir == nil {
		return
	}
	dir, err := c.HookStateDir()
	if err != nil {
		c.printf(c.Err, "cli.hook.warning", "error", c.errText(err))
	}
	res.Config.State.Dir = dir
}
