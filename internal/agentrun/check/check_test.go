package check

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/agentrun/proc"
	"github.com/lukassto/zaslon/internal/agentrun/spec"
)

func TestPassed(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("real agent runs need a unix system (process groups), see internal/agentrun/proc")
	}
	t.Parallel()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "x.log"), []byte("1"), 0o600); err != nil {
		t.Fatal(err)
	}
	e := Env{Runner: proc.OS{Now: time.Now}, Proj: dir, Calls: dir, Env: []string{"PATH=/usr/bin:/bin"}, Timeout: 5 * time.Second, OutputCap: 100}
	tests := []struct {
		name   string
		checks []spec.Check
		answer string
		want   bool
	}{
		{"command ok", []spec.Check{{Command: "test -s {{calls}}/x.log"}}, "", true},
		{"command fails", []spec.Check{{Command: "test -s {{calls}}/nope.log"}}, "", false},
		{"answer ok", []spec.Check{{AnswerRegex: "(?i)hello"}}, "Hello there", true},
		{"answer fails", []spec.Check{{AnswerRegex: "hello"}}, "bye", false},
		{"all must pass", []spec.Check{{AnswerRegex: "a"}, {Command: "false"}}, "a", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, _, err := Passed(context.Background(), e, tc.checks, tc.answer)
			if err != nil || got != tc.want {
				t.Fatalf("got %v %v", got, err)
			}
		})
	}
}

func TestBadRegex(t *testing.T) {
	t.Parallel()
	if _, _, err := Passed(context.Background(), Env{}, []spec.Check{{AnswerRegex: "("}}, ""); err == nil {
		t.Fatal("want error")
	}
}
