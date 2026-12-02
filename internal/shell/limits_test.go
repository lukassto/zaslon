package shell

import (
	"strings"
	"testing"
)

func TestLimitOverrides(t *testing.T) {
	az, err := New(Options{Limits: Limits{MaxInput: 2048, MaxCommands: 3}})
	if err != nil {
		t.Fatal(err)
	}
	if lim := az.Limits(); lim.MaxInput != 2048 || lim.MaxCommands != 3 || lim.MaxReason != MaxReason {
		t.Errorf("effective limits %+v", lim)
	}
	a := az.Analyze(strings.Repeat("a", 2049))
	if !a.Unparseable || len(a.Notes) != 1 || a.Notes[0] != "input is larger than the 2 KiB limit" {
		t.Errorf("oversized input: %+v", a)
	}
	a = az.Analyze("true; true; true; true")
	if !a.Unparseable || len(a.Commands) != 3 || a.Notes[0] != "the command has more simple commands than the limit of 3" {
		t.Errorf("too many commands: %+v", a)
	}
	if a := az.Analyze("ls"); a.Unparseable || a.Dynamic {
		t.Errorf("a small input must pass: %+v", a)
	}
}

func TestNegativeLimitIsRejected(t *testing.T) {
	if _, err := New(Options{Limits: Limits{MaxFields: -1}}); err == nil || !strings.Contains(err.Error(), "max_fields") {
		t.Errorf("err = %v", err)
	}
}

func TestHumanBytes(t *testing.T) {
	for n, want := range map[int]string{1 << 20: "1 MiB", 4 << 20: "4 MiB", 2048: "2 KiB", 1000: "1000 bytes", 1536: "1536 bytes"} {
		if got := humanBytes(n); got != want {
			t.Errorf("humanBytes(%d) = %q, want %q", n, got, want)
		}
	}
}
