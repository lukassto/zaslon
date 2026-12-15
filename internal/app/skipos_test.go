package app

import (
	"runtime"
	"testing"
)

// skipOnWindows skips a test whose expectations are literal Unix paths such as
// /srv/acct. They are not absolute on Windows, where the product refuses them
// by design, so the case cannot be expressed there. The reason must say why.
func skipOnWindows(t *testing.T, reason string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip(reason)
	}
}
