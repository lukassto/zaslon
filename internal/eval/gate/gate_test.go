package gate

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/lukassto/zaslon/internal/eval/runenv"
)

func newGate(t *testing.T, status string) Gate {
	t.Helper()
	dir := t.TempDir()
	return Gate{
		Env: runenv.Env{Root: "/r", Exec: func(_ context.Context, _, _ string, args ...string) ([]byte, error) {
			if args[0] == "rev-parse" {
				return []byte("c1\n"), nil
			}
			return []byte(status), nil
		}},
		Store: Store{
			Path: filepath.Join(dir, "heldout-runs.json"), Read: os.ReadFile,
			Write:  func(p string, b []byte) error { return os.WriteFile(p, b, 0o600) },
			Exists: func(p string) bool { _, err := os.Stat(p); return err == nil },
		},
		Guarded: []string{"internal/policy"},
	}
}

func TestRefusesDirtyTree(t *testing.T) {
	g := newGate(t, " M internal/policy/engine.go\n")
	if _, err := g.Admit(context.Background(), "f", false); !errors.Is(err, ErrDirty) {
		t.Fatalf("got %v", err)
	}
}

func TestCountsAndRefusesRepeat(t *testing.T) {
	g := newGate(t, "")
	ctx := context.Background()
	tk, err := g.Admit(ctx, "f", false)
	if err != nil || tk.Commit != "c1" || tk.Evaluate != 1 || tk.AtCommit != 1 {
		t.Fatalf("%v %+v", err, tk)
	}
	if err := g.Record("f", "c1"); err != nil {
		t.Fatal(err)
	}
	if _, err := g.Admit(ctx, "f", false); !errors.Is(err, ErrRepeat) {
		t.Fatalf("second run at the same commit: %v", err)
	}
	tk, err = g.Admit(ctx, "f", true)
	if err != nil || tk.Evaluate != 2 || tk.AtCommit != 2 {
		t.Fatalf("%v %+v", err, tk)
	}
	if err := g.Record("f", "c1"); err != nil {
		t.Fatal(err)
	}
	if tk, _ := g.Admit(ctx, "other-file", false); tk.Evaluate != 1 {
		t.Fatalf("another file starts at one: %+v", tk)
	}
	info := Info(tk)
	if info.Commit != "c1" || info.Rule != Rule {
		t.Fatalf("%+v", info)
	}
}

func TestStoreProblems(t *testing.T) {
	g := newGate(t, "")
	if err := os.WriteFile(g.Store.Path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := g.Admit(context.Background(), "f", false); err == nil {
		t.Fatal("corrupt counter must be an error")
	}
	if err := g.Record("f", "c"); err == nil {
		t.Fatal("record must fail too")
	}
	g.Store.Read = func(string) ([]byte, error) { return nil, errors.New("io") }
	if _, err := g.Admit(context.Background(), "f", false); err == nil {
		t.Fatal("read error")
	}
	g = newGate(t, "")
	g.Store.Write = func(string, []byte) error { return errors.New("io") }
	if err := g.Record("f", "c"); err == nil {
		t.Fatal("write error")
	}
	g.Env.Exec = func(context.Context, string, string, ...string) ([]byte, error) { return nil, errors.New("no git") }
	if _, err := g.Admit(context.Background(), "f", false); err == nil {
		t.Fatal("git error")
	}
}

func TestCommitErrorAfterCleanStatus(t *testing.T) {
	g := newGate(t, "")
	g.Env.Exec = func(_ context.Context, _, _ string, args ...string) ([]byte, error) {
		if args[0] == "status" {
			return nil, nil
		}
		return nil, errors.New("no commit")
	}
	if _, err := g.Admit(context.Background(), "f", false); err == nil {
		t.Fatal("commit error")
	}
}
