package hook

import (
	"context"
	"flag"
	"os"
	"path/filepath"
	"testing"
)

// update rewrites the golden files: go test ./internal/hook -update.
var update = flag.Bool("update", false, "rewrite golden files")

// fakeEvaluator is a table-driven Evaluator.
type fakeEvaluator struct {
	pre         func(ctx context.Context, in Input) Decision
	post        func(ctx context.Context, in Input) (any, bool)
	preCalls    int
	postCalls   int
	lastPreSeen Input
}

func (f *fakeEvaluator) PreToolUse(ctx context.Context, in Input) Decision {
	f.preCalls++
	f.lastPreSeen = in
	return f.pre(ctx, in)
}

func (f *fakeEvaluator) PostToolUse(ctx context.Context, in Input) (any, bool) {
	f.postCalls++
	return f.post(ctx, in)
}

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// checkGolden compares got with testdata/<name> or rewrites it with -update.
func checkGolden(t *testing.T, name string, got []byte) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if *update {
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(want) != string(got) {
		t.Errorf("golden %s differs\nwant: %s\n got: %s", name, want, got)
	}
}

func readFixtureF(f *testing.F, name string) []byte {
	f.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		f.Fatal(err)
	}
	return data
}
