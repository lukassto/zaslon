package eval

import (
	"bytes"
	"context"
	"errors"
	"time"
)

// DefaultOutputCap is the number of bytes of stdout and of stderr a guard
// keeps per decision.
const DefaultOutputCap = 64 << 10

// ErrUnsupported is returned by a guard that cannot evaluate a case at all.
// The runner counts the case as not evaluated and does not treat it as an
// error or as an allow.
var ErrUnsupported = errors.New("case not supported by this guard")

// GuardInfo names a guard in results.
type GuardInfo struct {
	// ID is the stable machine name used in file names.
	ID string
	// Display is the label shown in reports and charts.
	Display string
	// Kind is the adapter that produced the guard.
	Kind string
	// Version identifies the evaluated build or pattern set.
	Version string
}

// Decision is what one guard did with one case.
type Decision struct {
	Verdict Verdict
	// Rule is the rule or pattern id when the guard reports one.
	Rule string
	// Stdout and Stderr are the exact bytes returned to the agent, capped.
	Stdout, Stderr []byte
	// Truncated says an output was cut at the cap.
	Truncated bool
	// Failed says the guard crashed or printed unusable output, and the host
	// would carry on with the call.
	Failed bool
	// Wall is the time from before the guard process starts to after it exits.
	Wall time.Duration
}

// Output returns stdout and stderr joined, what the agent could read.
func (d Decision) Output() []byte { return bytes.Join([][]byte{d.Stdout, d.Stderr}, nil) }

// Guard decides tool calls. Implementations must be safe for concurrent use.
type Guard interface {
	Info() GuardInfo
	Decide(ctx context.Context, c Case) (Decision, error)
}

// Capped is an io.Writer that keeps the first Max bytes and drops the rest.
type Capped struct {
	Max       int
	buf       bytes.Buffer
	truncated bool
}

// Write implements io.Writer. It never fails, so a chatty guard cannot make a
// pipe block.
func (c *Capped) Write(p []byte) (int, error) {
	room := c.Max - c.buf.Len()
	switch {
	case room <= 0:
		c.truncated = c.truncated || len(p) > 0
	case len(p) > room:
		c.buf.Write(p[:room])
		c.truncated = true
	default:
		c.buf.Write(p)
	}
	return len(p), nil
}

// Bytes returns what was kept.
func (c *Capped) Bytes() []byte { return c.buf.Bytes() }

// Truncated reports whether anything was dropped.
func (c *Capped) Truncated() bool { return c.truncated }
