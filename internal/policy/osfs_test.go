package policy

import (
	"runtime"
	"testing"
)

func TestOSFSDoesNotResolveLinksOnWindows(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "windows" {
		t.Skip("links are resolved on this system")
	}
	if _, err := (OSFS{}).EvalSymlinks("/c/Windows"); err == nil {
		t.Error("a folded Windows path was resolved")
	}
}
