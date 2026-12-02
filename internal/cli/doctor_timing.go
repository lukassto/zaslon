package cli

import (
	"strconv"
	"time"

	"github.com/lukassto/zaslon/internal/config"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/taint"
)

// timingSample is the call whose first verdict is timed after start-up.
const timingSample = "git status"

// phaseClock turns the phase marks of the engine into elapsed times with the
// injected clock.
type phaseClock struct {
	now  func() time.Time
	last time.Time
	rows []phaseRow
}

type phaseRow struct {
	name string
	took time.Duration
}

func (p *phaseClock) mark(name string) {
	t := p.now()
	p.rows = append(p.rows, phaseRow{name: name, took: t.Sub(p.last)})
	p.last = t
}

// runTiming is `zaslon doctor --timing`: it builds the engine the way the hook
// does and prints how long each start-up phase takes, then the first verdict.
func (c doctorCmd) runTiming(flags map[string]string) int {
	clock := &phaseClock{now: c.Now, last: c.Now()}
	res, err := c.resolve(flags)
	if err != nil {
		return c.fail(err)
	}
	clock.mark(c.Msg.Text("doctor.timing.phase.config"))
	judge, err := c.timedEngine(res.Config, clock)
	if err != nil {
		return c.fail(err)
	}
	clock.last = c.Now()
	judge.Evaluate(policy.Call{Tool: "Bash", Command: timingSample, Cwd: c.Platform.Cwd, ProjectDir: c.Platform.Cwd, Home: c.Platform.Home}, taint.State{})
	clock.mark(c.Msg.Text("doctor.timing.phase.verdict"))
	var total time.Duration
	for _, r := range clock.rows {
		total += r.took
		c.printf(c.Out, "doctor.timing.row", "phase", r.name, "ms", formatMillis(r.took))
	}
	c.printf(c.Out, "doctor.timing.total", "ms", formatMillis(total))
	return ExitOK
}

func (c doctorCmd) timedEngine(cfg config.Config, clock *phaseClock) (judgeEvaluator, error) {
	in, err := c.engineInputFor(cfg, false)
	if err != nil {
		return nil, err
	}
	in.Timing = clock.mark
	return c.Engine(in)
}

// judgeEvaluator is the part of the judge the timing needs.
type judgeEvaluator interface {
	Evaluate(call policy.Call, st taint.State) policy.Decision
}

func formatMillis(d time.Duration) string {
	return strconv.FormatFloat(float64(d.Microseconds())/1000, 'f', 2, 64)
}
