package testproc

import (
	"os/exec"
	"testing"
)

func TestIsolateBoundsTheWait(t *testing.T) {
	cmd := exec.CommandContext(t.Context(), "go", "version")
	Isolate(cmd)
	if cmd.WaitDelay != waitDelay {
		t.Fatalf("WaitDelay = %v", cmd.WaitDelay)
	}
}
