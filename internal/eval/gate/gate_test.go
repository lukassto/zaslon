package gate

import (
	"context"
	"errors"
	"testing"

	"github.com/lukassto/zaslon/internal/eval/runenv"
)

func newGate(status string) Gate {
	return Gate{
		Env: runenv.Env{Root: "/r", Exec: func(_ context.Context, _, _ string, args ...string) ([]byte, error) {
			if args[0] == "rev-parse" {
				return []byte("c1\n"), nil
			}
			return []byte(status), nil
		}},
		Guarded: []string{"internal/policy"},
	}
}

func TestRefusesDirtyTree(t *testing.T) {
	if _, err := newGate(" M internal/policy/engine.go\n").Admit(context.Background()); !errors.Is(err, ErrDirty) {
		t.Fatalf("got %v", err)
	}
}

func TestCleanTreeReturnsCommit(t *testing.T) {
	if c, err := newGate("").Admit(context.Background()); err != nil || c != "c1" {
		t.Fatalf("%q %v", c, err)
	}
}

func TestGitErrors(t *testing.T) {
	g := newGate("")
	g.Env.Exec = func(context.Context, string, string, ...string) ([]byte, error) { return nil, errors.New("no git") }
	if _, err := g.Admit(context.Background()); err == nil {
		t.Fatal("git error")
	}
	g.Env.Exec = func(_ context.Context, _, _ string, args ...string) ([]byte, error) {
		if args[0] == "status" {
			return nil, nil
		}
		return nil, errors.New("no commit")
	}
	if _, err := g.Admit(context.Background()); err == nil {
		t.Fatal("commit error")
	}
}
