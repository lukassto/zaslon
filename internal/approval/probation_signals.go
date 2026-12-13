package approval

import "slices"

// Observation is what the hook knows about one call that an approval lowers.
// Every field is cheap to get: the policy already judged the call without the
// approval, so Verdict and Rule are the answer it would have given alone.
type Observation struct {
	// Verdict and Rule are the base answer of the policy, without the approval.
	Verdict, Rule string
	Shape         string
	Project       string
	// Remote is the normalised git remote of the project, "" when it has none.
	Remote string
	// Host is the host of the URL of a web call, "" for other calls.
	Host string
	// Cwd is the class of the working directory: project, home or outside.
	Cwd string
	// Session is the audit hash of the session id, never the id.
	Session string
	// Agent is "main" or "sub", AgentType the sanitised type the host named.
	Agent, AgentType string
	// Blast is the kind of blast radius the rule reports, "" for none.
	Blast string
	// Tainted is true when the session saw untrusted content.
	Tainted bool
}

// agentLabel is what the signal other_agent compares.
func (o Observation) agentLabel() string { return o.Agent + ":" + o.AgentType }

// signalsOf returns the signals this call raises against the approval and the
// calls watched before it. The first call has no earlier call to compare to,
// so only the signals that need none can fire for it.
func (c ProbationCfg) signalsOf(a Approval, o Observation, prior []Record, maxShape int) []string {
	class := a.Class()
	var base *Record
	if len(prior) > 0 {
		base = &prior[0]
	}
	fired := map[string]bool{
		SignalOutsideProject:   a.Project.Path != "" && o.Project != a.Project.Path,
		SignalEarlierUntrusted: o.Tainted,
		SignalTightShape:       maxShape > 0 && len(o.Shape)*100 >= maxShape*c.TightShapePercent,
	}
	if base != nil {
		fired[SignalNewRemote] = o.Remote != base.Remote
		fired[SignalOtherAgent] = o.agentLabel() != base.Agent+":"+base.AgentType
		fired[SignalNewHost] = o.Host != "" && !slices.ContainsFunc(prior, func(r Record) bool { return r.Host == o.Host })
		fired[SignalLargerBlast] = o.Blast != "" && !slices.ContainsFunc(prior, func(r Record) bool { return r.Blast == o.Blast })
	}
	var out []string
	for _, name := range KnownSignals() {
		if fired[name] && slices.Contains(c.Signals[name].Classes, class) {
			out = append(out, name)
		}
	}
	return out
}

// firstHard returns the first signal of names that is hard, or "".
func (c ProbationCfg) firstHard(names []string) string {
	for _, n := range names {
		if c.Signals[n].Severity == SeverityHard {
			return n
		}
	}
	return ""
}
