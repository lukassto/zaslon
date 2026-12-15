package policy

import (
	"runtime"
	"testing"
)

// skipOnWindows skips a test whose fixtures are Unix paths. The fake file
// systems of these tests are keyed by literal slash paths such as /home/u, which
// are not absolute on Windows, so the engine refuses or ignores them there by
// design. The reason must say which of those facts applies.
func skipOnWindows(t *testing.T, reason string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip(reason)
	}
}
