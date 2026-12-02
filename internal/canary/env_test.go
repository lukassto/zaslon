package canary

import (
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/canary/canarytest"
)

const (
	stateDir = "/state/canary"
	workDir  = "/work/project"
)

// env bundles a store on an in-memory file system with a fixed clock and seed.
type env struct {
	fs      *canarytest.MemFS
	store   *Store
	cfg     Config
	formats Formats
}

func mustConfig(tb testing.TB) Config {
	tb.Helper()
	cfg, err := DefaultConfig()
	if err != nil {
		tb.Fatal(err)
	}
	return cfg
}

func mustFormats(tb testing.TB, cfg Config) Formats {
	tb.Helper()
	f, err := DefaultFormats(cfg)
	if err != nil {
		tb.Fatal(err)
	}
	return f
}

func newEnv(tb testing.TB, seed uint64) *env {
	tb.Helper()
	cfg := mustConfig(tb)
	formats := mustFormats(tb, cfg)
	mem := canarytest.NewMemFS()
	mem.PutDir(workDir, 0o755)
	start := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	deps := Deps{FS: mem, Now: canarytest.Clock(start, time.Minute), Rand: canarytest.NewReader(seed)}
	store, err := NewStore(stateDir, deps, cfg, formats)
	if err != nil {
		tb.Fatal(err)
	}
	return &env{fs: mem, store: store, cfg: cfg, formats: formats}
}

// plant plants a decoy of kind under a fresh name in workDir.
func (e *env) plant(tb testing.TB, kind, name string) Canary {
	tb.Helper()
	c, err := e.store.Plant(Spec{Kind: kind, Dir: workDir, Name: name})
	if err != nil {
		tb.Fatal(err)
	}
	return c
}

// generate makes decoy material of kind with a seeded source.
func generate(tb testing.TB, kind string, seed uint64) Material {
	tb.Helper()
	cfg := mustConfig(tb)
	g := NewGenerator(mustFormats(tb, cfg), cfg, canarytest.NewReader(seed))
	m, err := g.Generate(kind)
	if err != nil {
		tb.Fatal(err)
	}
	return m
}
