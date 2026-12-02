package update

import (
	"context"
	"strings"
	"time"
)

// VersionChecker runs a binary and compares what it prints with the version
// that was verified. It guards against a binary that does not start (wrong
// architecture, truncated file) and against one that is another version than
// the release says.
type VersionChecker struct {
	Runner  Runner
	Args    []string
	Timeout time.Duration
}

// Check runs path with the configured arguments. The expected version must
// appear as a whole whitespace separated word in the output.
func (v VersionChecker) Check(ctx context.Context, path string, want Version) error {
	ctx, cancel := context.WithTimeout(ctx, v.Timeout)
	defer cancel()
	out, err := v.Runner.Run(ctx, path, v.Args)
	if err != nil {
		return newErr(ErrVersionCheck, "error.version_check_run", "detail", err.Error())
	}
	for _, word := range strings.Fields(string(out)) {
		if got, perr := ParseVersion(word); perr == nil && got.Compare(want) == 0 {
			return nil
		}
	}
	return newErr(ErrVersionCheck, "error.version_check_output", "want", want.String(), "got", truncate(strings.TrimSpace(string(out)), 120))
}
