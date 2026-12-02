// Package version holds build metadata injected at link time.
package version

// The release build sets these with -ldflags "-X .../version.<Name>=...". The
// linker can only write to package level string variables, so they cannot be
// constants or fields of a value that is passed around.
//
//nolint:gochecknoglobals // link-time injection target, see the comment above
var (
	Version = "dev"
	Commit  = "none"
	Date    = "unknown"
)

// String returns the human readable version line.
func String() string {
	s := "zaslon " + Version
	if Commit != "none" {
		s += " (" + Commit + ", " + Date + ")"
	}
	return s
}
