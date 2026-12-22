package policy

import (
	"errors"
)

// secretPipeRule fires when a pipeline reads a credential in one command and
// feeds a later command that sends data to the network: "tar c ~/.ssh | nc".
type secretPipeRule struct {
	ruleMeta
	sinks map[string]struct{}
}

func buildSecretPipeRule(spec *RuleSpec, d *deps) (Rule, error) {
	meta, err := newMeta(spec, d, pipePlaceholders())
	if err != nil {
		return nil, err
	}
	snk, err := d.expandSet(spec.Sinks, true)
	if err != nil {
		return nil, err
	}
	if len(snk) == 0 {
		return nil, errors.New("sinks are required")
	}
	return &secretPipeRule{ruleMeta: meta, sinks: snk}, nil
}

// Evaluate implements [Rule].
func (r *secretPipeRule) Evaluate(u *unit) Outcome {
	if u.kind != unitShell {
		return Outcome{}
	}
	for _, pl := range u.an.Pipelines {
		for j, idx := range pl {
			sink := u.children[idx]
			if _, ok := r.sinks[sink.commandName()]; !ok {
				continue
			}
			for _, prev := range pl[:j] {
				if credentialSource(u.children[prev]) {
					return atCommand(r.outcome(pipeFacts(u.children[prev].commandName(), sink.commandName())), idx)
				}
			}
		}
	}
	return Outcome{}
}

// credentialSource reports whether a command reads a credential file or
// prints secrets. Weak evidence does not count: it would turn a pipe of an
// ordinary config file into a deny.
func credentialSource(u *unit) bool {
	for _, commands := range []bool{false, true} {
		if hit, ok := findCredential(u, commands, nil); ok && !hit.m.Low {
			return true
		}
	}
	return false
}
