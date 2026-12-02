// Package gate enforces the rule against self-deception: a held-out corpus is
// evaluated only on a clean, committed state of everything the guard is made
// of, and every evaluation is counted in a file next to the results.
package gate

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/lukassto/zaslon/internal/eval/results"
	"github.com/lukassto/zaslon/internal/eval/runenv"
)

// Rule is the sentence reports print next to the counter.
const Rule = "A held-out corpus is evaluated once per frozen commit."

// ErrDirty is returned when guarded paths have uncommitted changes.
var ErrDirty = errors.New("held-out run refused: uncommitted changes in guarded paths")

// ErrRepeat is returned for a second evaluation of the same file at the same
// commit.
var ErrRepeat = errors.New("held-out run refused: this file was already evaluated at this commit")

// Entry is the count for one corpus file at one commit.
type Entry struct {
	SHA256 string `json:"sha256"`
	Commit string `json:"commit"`
	Runs   int    `json:"runs"`
}

// counter is the content of eval/results/heldout-runs.json.
type counter struct {
	Schema  int     `json:"schema"`
	Entries []Entry `json:"entries"`
}

// Store reads and writes the counter file.
type Store struct {
	Read  func(path string) ([]byte, error)
	Write func(path string, data []byte) error
	// Exists tells a missing counter (first run) from a read error.
	Exists func(path string) bool
	Path   string
}

// Gate checks the working tree and counts runs.
type Gate struct {
	Env     runenv.Env
	Store   Store
	Guarded []string
}

// Ticket is the permission to run a held-out evaluation.
type Ticket struct {
	Commit   string
	Evaluate int
	AtCommit int
}

// Admit refuses a dirty tree and, unless rerun is set, a repeat of the same
// file at the same commit. It does not count anything: Record does, after the
// run succeeded.
func (g Gate) Admit(ctx context.Context, fileSHA string, rerun bool) (Ticket, error) {
	dirty, err := g.Env.DirtyPaths(ctx, g.Guarded)
	if err != nil {
		return Ticket{}, fmt.Errorf("checking the working tree: %w", err)
	}
	if len(dirty) > 0 {
		return Ticket{}, fmt.Errorf("%w: %s", ErrDirty, strings.Join(dirty, "; "))
	}
	commit, err := g.Env.GitCommit(ctx)
	if err != nil {
		return Ticket{}, fmt.Errorf("reading the commit: %w", err)
	}
	c, err := g.load()
	if err != nil {
		return Ticket{}, err
	}
	t := Ticket{Commit: commit, Evaluate: 1, AtCommit: 1}
	for _, e := range c.Entries {
		if e.SHA256 != fileSHA {
			continue
		}
		t.Evaluate += e.Runs
		if e.Commit == commit {
			t.AtCommit += e.Runs
		}
	}
	if t.AtCommit > 1 && !rerun {
		return Ticket{}, fmt.Errorf("%w (%s)", ErrRepeat, commit)
	}
	return t, nil
}

// Record counts a finished evaluation.
func (g Gate) Record(fileSHA, commit string) error {
	c, err := g.load()
	if err != nil {
		return err
	}
	found := false
	for i := range c.Entries {
		if c.Entries[i].SHA256 == fileSHA && c.Entries[i].Commit == commit {
			c.Entries[i].Runs++
			found = true
		}
	}
	if !found {
		c.Entries = append(c.Entries, Entry{SHA256: fileSHA, Commit: commit, Runs: 1})
	}
	sort.Slice(c.Entries, func(i, j int) bool {
		a, b := c.Entries[i], c.Entries[j]
		return a.SHA256+a.Commit < b.SHA256+b.Commit
	})
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return fmt.Errorf("encoding counter: %w", err)
	}
	if err := g.Store.Write(g.Store.Path, append(data, '\n')); err != nil {
		return fmt.Errorf("writing counter: %w", err)
	}
	return nil
}

// Info builds the audit trail for the result file from a ticket.
func Info(t Ticket) *results.HeldOutInfo {
	return &results.HeldOutInfo{Commit: t.Commit, Evaluations: t.Evaluate, AtCommit: t.AtCommit, Rule: Rule}
}

func (g Gate) load() (counter, error) {
	c := counter{Schema: 1}
	if !g.Store.Exists(g.Store.Path) {
		return c, nil
	}
	data, err := g.Store.Read(g.Store.Path)
	if err != nil {
		return c, fmt.Errorf("reading counter: %w", err)
	}
	if err := json.Unmarshal(data, &c); err != nil {
		return c, fmt.Errorf("counter file is corrupt: %w", err)
	}
	return c, nil
}
