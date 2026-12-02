package update

import "github.com/lukassto/zaslon/internal/semver"

// Version is a semantic version, see internal/semver.
type Version = semver.Version

// ParseVersion parses major.minor.patch with an optional "v" prefix, a
// pre-release and ignored build metadata.
func ParseVersion(s string) (Version, error) { return semver.Parse(s) }
