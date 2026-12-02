package update

import (
	"context"
	"time"
)

// Relation is how the latest release compares to the running version.
type Relation int

// The possible relations. Unknown means the running version is not a semantic
// version, for example a "dev" build.
const (
	RelationUnknown Relation = iota
	RelationNewer
	RelationSame
	RelationOlder
)

// CheckResult is the answer of Check.
type CheckResult struct {
	Release   Release
	Current   Version
	Relation  Relation
	CheckedAt time.Time
}

// CheckOptions selects what to compare with.
type CheckOptions struct {
	// Current is the running version as the binary reports it.
	Current string
	// Version pins an exact release. Empty means the latest release.
	Version string
}

// Checker answers whether a newer release exists.
type Checker struct {
	Source ReleaseSource
	Clock  Clock
}

// Check asks for the latest (or the pinned) release and compares it to the
// running version. It performs no write and no download.
func (c Checker) Check(ctx context.Context, opts CheckOptions) (CheckResult, error) {
	rel, err := c.release(ctx, opts.Version)
	if err != nil {
		return CheckResult{}, err
	}
	res := CheckResult{Release: rel, CheckedAt: c.Clock.Now()}
	cur, perr := ParseVersion(opts.Current)
	if perr != nil {
		return res, nil
	}
	res.Current = cur
	switch rel.Version.Compare(cur) {
	case 1:
		res.Relation = RelationNewer
	case 0:
		res.Relation = RelationSame
	default:
		res.Relation = RelationOlder
	}
	return res, nil
}

func (c Checker) release(ctx context.Context, pinned string) (Release, error) {
	if pinned == "" {
		return c.Source.Latest(ctx)
	}
	v, err := ParseVersion(pinned)
	if err != nil {
		return Release{}, newErr(ErrUsage, "error.bad_version_flag", "value", pinned)
	}
	return c.Source.ByVersion(ctx, v)
}
