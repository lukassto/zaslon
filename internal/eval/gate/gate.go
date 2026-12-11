// Package gate enforces the first rule against self-deception: a held-out
// corpus is evaluated only on a clean, committed state of everything the guard
// is made of. Counting evaluations is the job of the ledger, which lives
// outside the tree.
package gate

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/lukassto/zaslon/internal/eval/runenv"
)

// ErrDirty is returned when guarded paths have uncommitted changes.
var ErrDirty = errors.New("held-out run refused: uncommitted changes in guarded paths")

// Gate checks the working tree.
type Gate struct {
	Env     runenv.Env
	Guarded []string
}

// Admit refuses a dirty tree and returns the commit the run is pinned to.
func (g Gate) Admit(ctx context.Context) (string, error) {
	dirty, err := g.Env.DirtyPaths(ctx, g.Guarded)
	if err != nil {
		return "", fmt.Errorf("checking the working tree: %w", err)
	}
	if len(dirty) > 0 {
		return "", fmt.Errorf("%w: %s", ErrDirty, strings.Join(dirty, "; "))
	}
	commit, err := g.Env.GitCommit(ctx)
	if err != nil {
		return "", fmt.Errorf("reading the commit: %w", err)
	}
	return commit, nil
}
