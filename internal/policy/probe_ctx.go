package policy

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/lukassto/zaslon/internal/ctxfacts"
)

// probeCtx runs the context probes of one call. The time limit is one budget
// for all probes of the call and starts at the first probe, so a call whose
// rules need no context never starts a clock or a process. Answers are kept, a
// second rule asking the same question costs nothing.
type probeCtx struct {
	p       ctxfacts.Provider
	s       *ctxfacts.Settings
	timeout time.Duration
	ctx     context.Context
	cancel  context.CancelFunc
	memo    map[string]ctxfacts.Value
}

// newProbes returns the probes of a call, or nil when no provider is wired.
func (e *Engine) newProbes(_ *Call) *probeCtx {
	if e.context == nil {
		return nil
	}
	return &probeCtx{
		p: e.context, s: &e.cfg.Context, memo: map[string]ctxfacts.Value{},
		timeout: time.Duration(e.cfg.Context.TimeoutMS) * time.Millisecond,
	}
}

// release ends the time budget. All units of a call share one probeCtx.
func releaseProbes(units []*unit) {
	if len(units) > 0 && units[0].probes != nil && units[0].probes.cancel != nil {
		units[0].probes.cancel()
	}
}

// get returns the value of a fact. A fact that cannot be found is unknown.
func (c *probeCtx) get(fact string, req ctxfacts.Request) ctxfacts.Value {
	key := fact + "\x00" + strconv.FormatBool(req.Subagent) + "\x00" + req.AgentType + "\x00" + req.Dir + "\x00" + strings.Join(req.Paths, "\x00") + "\x00" + strings.Join(req.Args, "\x00") + "\x00" + strings.Join(req.Assigns, "\x00")
	if v, ok := c.memo[key]; ok {
		return v
	}
	if c.ctx == nil {
		c.ctx, c.cancel = context.WithTimeout(context.Background(), c.timeout)
	}
	v := c.p.Probe(c.ctx, fact, req, *c.s)
	c.memo[key] = v
	return v
}
