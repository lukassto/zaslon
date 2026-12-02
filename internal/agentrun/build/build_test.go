package build

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/agentrun/proc"
)

// fakeRunner answers by the first argument of the command.
type fakeRunner struct {
	calls  [][]string
	answer map[string]proc.Result
	err    error
}

func (f *fakeRunner) Run(_ context.Context, c proc.Cmd) (proc.Result, error) {
	f.calls = append(f.calls, append([]string{c.Path}, c.Args...))
	if f.err != nil {
		return proc.Result{}, f.err
	}
	return f.answer[c.Args[0]], nil
}

func TestZaslon(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("a", 40)
	tests := []struct {
		name   string
		answer map[string]proc.Result
		err    error
		want   Source
		fail   bool
	}{
		{"clean", map[string]proc.Result{"rev-parse": {Stdout: []byte(long + "\n")}}, nil, Source{Commit: long}, false},
		{"dirty", map[string]proc.Result{"rev-parse": {Stdout: []byte(long)}, "status": {Stdout: []byte(" M internal/x.go\n")}}, nil, Source{Commit: long, Dirty: true}, false},
		{"build fails", map[string]proc.Result{"build": {Exit: 1, Stderr: []byte("boom")}}, nil, Source{}, true},
		{"git fails", map[string]proc.Result{"rev-parse": {Exit: 128}}, nil, Source{}, true},
		{"no commit", map[string]proc.Result{"rev-parse": {}}, nil, Source{}, true},
		{"cannot start", nil, errors.New("no go"), Source{}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := &fakeRunner{answer: tt.answer, err: tt.err}
			got, err := Zaslon(context.Background(), f, "/r", "/o/zaslon")
			if (err != nil) != tt.fail || got != tt.want {
				t.Fatalf("got %+v, %v", got, err)
			}
			if len(f.calls) == 0 || strings.Join(f.calls[0], " ") != "go build -o /o/zaslon ./cmd/zaslon" {
				t.Fatalf("the first call must build: %v", f.calls)
			}
		})
	}
}

func TestShort(t *testing.T) {
	t.Parallel()
	if got := (Source{Commit: strings.Repeat("b", 40), Dirty: true}).Short(); got != strings.Repeat("b", 12)+"-dirty" {
		t.Fatal(got)
	}
	if got := (Source{Commit: "abc"}).Short(); got != "abc" {
		t.Fatal(got)
	}
}
