package approval

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"time"
)

// LogFS is the file access the probation needs. Appending in one write keeps
// the lines of hooks that run at the same time whole.
type LogFS interface {
	ReadFile(name string) ([]byte, error)
	AppendFile(name string, data []byte, perm fs.FileMode) error
	WriteFile(name string, data []byte, perm fs.FileMode) error
}

// recordVersion is the version of a probation record. A reader skips a record
// of a newer version. The log is separate from the sealed audit log on
// purpose: no binary verifies it, so it can grow fields without breaking one.
const recordVersion = 1

// Record kinds of the probation log.
const (
	recCall    = "call"
	recSuspend = "suspend"
)

// Record is one line of the probation log.
type Record struct {
	V        int    `json:"v"`
	At       string `json:"at"`
	Kind     string `json:"kind"`
	Approval string `json:"approval"`
	// The fields below describe a call. Verdict and Rule are what the policy
	// answered without the approval.
	Verdict   string   `json:"verdict,omitempty"`
	Rule      string   `json:"rule,omitempty"`
	Shape     string   `json:"shape,omitempty"`
	Project   string   `json:"project,omitempty"`
	Remote    string   `json:"remote,omitempty"`
	Host      string   `json:"host,omitempty"`
	Cwd       string   `json:"cwd,omitempty"`
	Session   string   `json:"session,omitempty"`
	Agent     string   `json:"agent,omitempty"`
	AgentType string   `json:"agent_type,omitempty"`
	Blast     string   `json:"blast,omitempty"`
	Tainted   bool     `json:"tainted,omitempty"`
	Signals   []string `json:"signals,omitempty"`
	// Signal is the cause of a suspension.
	Signal string `json:"signal,omitempty"`
}

// Outcome is what the probation says about one call.
type Outcome struct {
	// Lower is false when the approval must not lower this call: it was
	// suspended before, or this call raised a hard signal.
	Lower bool
	// Signal is the hard signal that suspended the approval, "" otherwise.
	Signal string
	// Soft lists the signals that were only recorded.
	Soft []string
}

// Probation watches the calls an approval lowers.
type Probation struct {
	fs    LogFS
	path  string
	cfg   Config
	store *Store
}

// NewProbation returns the watch that logs to path and suspends in store.
func NewProbation(fsys LogFS, path string, cfg Config, store *Store) *Probation {
	return &Probation{fs: fsys, path: path, cfg: cfg, store: store}
}

// Watch records the call and checks it against what the approval was made
// from. It never turns a failure into a more permissive answer: an error is
// returned for the caller to report, and Lower then stays what the approval
// says, because the person approved it and nothing here widens it.
func (p *Probation) Watch(a Approval, o Observation, now time.Time) (Outcome, error) {
	hist, err := p.read(a.ID)
	if err != nil {
		return Outcome{Lower: true}, err
	}
	if sig, ok := hist.suspension(); ok {
		return Outcome{Signal: sig}, nil
	}
	if p.cfg.Probation.over(a, hist.calls, now) {
		return Outcome{Lower: true}, nil
	}
	pc := p.cfg.Probation
	names := pc.signalsOf(a, o, hist.calls, p.cfg.Shape.MaxShape)
	rec := Record{
		Kind: recCall, Verdict: o.Verdict, Rule: o.Rule, Shape: o.Shape, Project: o.Project, Remote: o.Remote,
		Host: o.Host, Cwd: o.Cwd, Session: o.Session, Agent: o.Agent, AgentType: o.AgentType, Blast: o.Blast,
		Tainted: o.Tainted, Signals: names,
	}
	err = p.append(a.ID, now, rec)
	hard := pc.firstHard(names)
	if hard == "" {
		return Outcome{Lower: true, Soft: names}, err
	}
	// The log line is the second record of the suspension: it holds even when
	// the approvals file cannot be written.
	err = errors.Join(err, p.append(a.ID, now, Record{Kind: recSuspend, Signal: hard}))
	if p.store != nil {
		err = errors.Join(err, p.store.Suspend(a.ID, Suspension{At: now.UTC().Format(time.RFC3339), Signal: hard}))
	}
	return Outcome{Signal: hard, Soft: slices.DeleteFunc(slices.Clone(names), func(n string) bool { return n == hard })}, err
}

func (p *Probation) append(id string, now time.Time, r Record) error {
	r.V, r.At, r.Approval = recordVersion, now.UTC().Format(time.RFC3339), id
	line, err := json.Marshal(r)
	if err != nil {
		return fmt.Errorf("approval: encode probation record: %w", err)
	}
	if err := p.fs.AppendFile(p.path, append(line, '\n'), fileMode); err != nil {
		return fmt.Errorf("approval: write probation log: %w", err)
	}
	return nil
}

// history is the watched past of one approval.
type history struct {
	calls     []Record
	suspended string
}

func (h history) suspension() (string, bool) { return h.suspended, h.suspended != "" }

// read returns the records of one approval. A missing log is an empty history.
func (p *Probation) read(id string) (history, error) {
	all, err := p.readAll()
	if err != nil {
		return history{}, err
	}
	return all[id], nil
}

// eachRecord calls fn for every line of the log. ok is false for a line that
// is not a record or is of a newer version, which readers skip and
// [Probation.Compact] keeps.
func eachRecord(data []byte, fn func(line []byte, r Record, ok bool)) {
	for _, line := range bytes.Split(data, []byte{'\n'}) {
		if len(line) == 0 {
			continue
		}
		var r Record
		ok := json.Unmarshal(line, &r) == nil && r.V >= 1 && r.V <= recordVersion && r.Approval != ""
		fn(line, r, ok)
	}
}

// readAll returns the history of every approval in the log. A missing log is
// an empty history.
func (p *Probation) readAll() (map[string]history, error) {
	data, err := p.fs.ReadFile(p.path)
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]history{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("approval: read probation log: %w", err)
	}
	if len(data) > p.cfg.Probation.MaxBytes {
		return nil, fmt.Errorf("approval: the probation log is larger than %d bytes, prune it with `zaslon allow prune`", p.cfg.Probation.MaxBytes)
	}
	out := map[string]history{}
	eachRecord(data, func(_ []byte, r Record, ok bool) {
		if !ok {
			return
		}
		h := out[r.Approval]
		switch r.Kind {
		case recCall:
			h.calls = append(h.calls, r)
		case recSuspend:
			if h.suspended == "" {
				h.suspended = r.Signal
			}
		}
		out[r.Approval] = h
	})
	return out, nil
}

// over says whether the probation of a is finished: its days or its calls are
// used up, or the approval itself ended, whichever comes first.
func (c ProbationCfg) over(a Approval, calls []Record, now time.Time) bool {
	if len(calls) >= c.Calls {
		return true
	}
	return !now.Before(c.end(a))
}

// end is when the probation of a stops at the latest.
func (c ProbationCfg) end(a Approval) time.Time {
	created, err := time.Parse(time.RFC3339, a.Created)
	if err != nil {
		return time.Time{} // an approval without a creation time is not watched
	}
	end := created.AddDate(0, 0, c.Days)
	if exp, ok := a.ExpiresAt(); ok && exp.Before(end) {
		return exp
	}
	return end
}
