package policy

// tracer collects the Trace of one decision. In explain mode it records every
// rule, otherwise only the rules that matched. It stops at a fixed number of
// steps and says so, so a huge input cannot make the trace huge.
type tracer struct {
	explain bool
	max     int
	steps   []Step
	cut     bool
}

func newTracer(explain bool, limit int) *tracer { return &tracer{explain: explain, max: limit} }

func (t *tracer) add(s Step) {
	if !s.Matched && !t.explain {
		return
	}
	if len(t.steps) >= t.max {
		t.cut = true
		return
	}
	t.steps = append(t.steps, s)
}

// finish returns the steps, with a marker step when the trace was cut.
func (t *tracer) finish(cutText string) []Step {
	if t.cut {
		t.steps = append(t.steps, Step{RuleID: "trace.truncated", Why: cutText})
	}
	return t.steps
}
