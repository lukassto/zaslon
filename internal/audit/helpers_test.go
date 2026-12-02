package audit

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
	defaults   = mustDefaults()
	maxPreview = defaults.Limits.MaxPreview
	maxField   = defaults.Limits.MaxField
	maxLine    = defaults.Limits.MaxLine
	tailWindow = defaults.Limits.TailWindow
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
	if c.Limits.MaxField != 256 || c.Limits.MaxPreview != 200 || c.Limits.MaxLine != 16<<10 || c.Limits.TailWindow != 4<<10 || c.Limits.SessionHashBytes != 16 {
		t.Errorf("limits changed: %+v", c.Limits)
	}
	if c.GenesisValue() != Genesis {
		t.Errorf("Genesis constant %q differs from the data definition %q", Genesis, c.GenesisValue())
	}
	if c.TimeLayout != time.RFC3339Nano || c.Locks.Wait != 5*time.Second {
		t.Errorf("format or timing changed: %q %v", c.TimeLayout, c.Locks.Wait)
	}
}
