package version

import "testing"

func TestString(t *testing.T) {
	defer func(v, c, d string) { Version, Commit, Date = v, c, d }(Version, Commit, Date)

	Version, Commit, Date = "dev", "none", "unknown"
	if got, want := String(), "zaslon dev"; got != want {
		t.Errorf("dev build: got %q, want %q", got, want)
	}

	Version, Commit, Date = "0.1.0", "abc1234", "2026-12-07"
	if got, want := String(), "zaslon 0.1.0 (abc1234, 2026-12-07)"; got != want {
		t.Errorf("release build: got %q, want %q", got, want)
	}
}
