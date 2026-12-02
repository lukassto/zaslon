package taint

import (
	"testing"
	"time"
)

// clockFunc turns a function into a [Clock].
type clockFunc func() time.Time

func (f clockFunc) Now() time.Time { return f() }

// The limits the tests refer to are read from the embedded data, so they
// follow it. TestDefaultsArePinned fixes the literal values.
var (
	defaults          = mustDefaults()
	maxSources        = defaults.Limits.MaxSources
	maxKind           = defaults.Limits.MaxKind
	maxRef            = defaults.Limits.MaxRef
	maxFileSize       = int(defaults.Limits.MaxFileSize)
	tmpPrefix         = defaults.Files.TmpPrefix
	refOutsideProject = defaults.Classify.Read.Ref
)

func mustDefaults() Config {
	cfg, err := DefaultConfig()
	if err != nil {
		panic(err)
	}
	return cfg
}

func TestDefaultsArePinned(t *testing.T) {
	c := defaults
	if c.Limits.MaxSources != 64 || c.Limits.MaxFileSize != 128<<10 || c.Limits.MaxKind != 32 || c.Limits.MaxRef != 128 {
		t.Errorf("limits changed: %+v", c.Limits)
	}
	if c.Locks.Wait != 5*time.Second || c.Locks.StaleAfter != 10*time.Second {
		t.Errorf("lock timing changed: %+v", c.Locks)
	}
	if c.Classify.Read.Ref != "outside-project" || KindWeb != "web" || KindMCP != "mcp" || KindFile != "file" {
		t.Errorf("classification changed: %+v", c.Classify)
	}
}
