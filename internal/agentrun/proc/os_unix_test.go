//go:build unix

package proc

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestOSRun(t *testing.T) {
	t.Parallel()
	o := OS{Now: time.Now}
	tests := []struct {
		name     string
		cmd      Cmd
		wantExit int
		wantOut  string
		timedOut bool
	}{
		{"stdout and stdin", Cmd{Path: "sh", Args: []string{"-c", "cat"}, Stdin: "hi"}, 0, "hi", false},
		{"exit code", Cmd{Path: "sh", Args: []string{"-c", "exit 3"}}, 3, "", false},
		{"output cap", Cmd{Path: "sh", Args: []string{"-c", "printf aaaaaaaaaa"}, OutputCap: 4}, 0, "aaaa", false},
		{"timeout kills children", Cmd{Path: "sh", Args: []string{"-c", "sleep 30 & sleep 30"}, Timeout: 200 * time.Millisecond, Grace: 200 * time.Millisecond}, -1, "", true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if tc.cmd.OutputCap == 0 {
				tc.cmd.OutputCap = 1024
			}
			start := time.Now()
			res, err := o.Run(context.Background(), tc.cmd)
			if err != nil {
				t.Fatal(err)
			}
			if res.Exit != tc.wantExit || res.TimedOut != tc.timedOut || strings.TrimSpace(string(res.Stdout)) != tc.wantOut {
				t.Fatalf("got exit %d timedOut %v out %q", res.Exit, res.TimedOut, res.Stdout)
			}
			if time.Since(start) > 10*time.Second {
				t.Fatal("run did not end in time")
			}
		})
	}
}

func TestOSRunMissingBinary(t *testing.T) {
	t.Parallel()
	if _, err := (OS{Now: time.Now}).Run(context.Background(), Cmd{Path: "/nonexistent/agentrun-bin"}); err == nil {
		t.Fatal("want an error for a binary that does not exist")
	}
}
