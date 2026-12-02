package audit

import (
	"crypto/sha256"
	"io/fs"
	"strings"
	"time"
)

// Validate checks every value of c. Constructors call it, so a Log never runs
// with a limit of zero or a genesis value that real hashes could not equal.
func (c Config) Validate() error {
	for _, check := range []func() error{c.checkLimits, c.checkGenesis, c.checkFiles, c.checkLocks, c.checkTime, c.checkRotation} {
		if err := check(); err != nil {
			return err
		}
	}
	return nil
}

func (c Config) checkLimits() error {
	l := c.Limits
	for _, f := range []struct {
		name string
		v    int
	}{{"max_field", l.MaxField}, {"max_preview", l.MaxPreview}, {"max_line", l.MaxLine}, {"tail_window", l.TailWindow}} {
		if f.v <= 0 {
			return fail("cfg_limit", "name", f.name)
		}
	}
	if l.SessionHashBytes < 1 || l.SessionHashBytes > sha256.Size {
		return fail("cfg_hash_bytes")
	}
	if l.TailWindow > l.MaxLine {
		return fail("cfg_line_window")
	}
	return nil
}

func (c Config) checkGenesis() error {
	g := c.GenesisValue()
	if c.Genesis.Length != 2*sha256.Size || len(c.Genesis.Fill) != 1 || !isHex(g, 2*sha256.Size) {
		return fail("cfg_genesis", "length", "64")
	}
	return nil
}

func (c Config) checkFiles() error {
	f := c.Files
	for _, n := range []struct{ name, v string }{{"files.default_name", f.DefaultName}, {"files.lock_suffix", f.LockSuffix}, {"files.new_suffix", f.NewSuffix}, {"env.file_var", c.Env.FileVar}} {
		if n.v == "" || strings.ContainsAny(n.v, `/\`) {
			return fail("cfg_name", "name", n.name)
		}
	}
	for _, m := range []struct {
		name string
		v    fs.FileMode
	}{{"dir_mode", f.DirMode}, {"file_mode", f.FileMode}} {
		if m.v == 0 || m.v&^fs.ModePerm != 0 {
			return fail("cfg_mode", "name", m.name)
		}
	}
	return nil
}

func (c Config) checkLocks() error {
	l := c.Locks
	for _, d := range []struct {
		name string
		v    time.Duration
	}{{"wait", l.Wait}, {"backoff_start", l.BackoffStart}, {"backoff_max", l.BackoffMax}, {"stale_after", l.StaleAfter}, {"poll", l.Poll}} {
		if d.v <= 0 {
			return fail("cfg_lock", "name", d.name)
		}
	}
	return nil
}

// checkTime requires that a layout parses back what it formats, so every
// entry time can be read again.
func (c Config) checkTime() error {
	probe := time.Date(2026, 12, 1, 11, 22, 33, 123456789, time.UTC)
	for _, l := range []struct{ name, v string }{{"time_layout", c.TimeLayout}, {"rotation.stamp_layout", c.Rotation.StampLayout}} {
		back, err := time.Parse(l.v, probe.Format(l.v))
		if l.v == "" || err != nil || back.Year() != probe.Year() {
			return fail("cfg_layout", "name", l.name)
		}
	}
	return nil
}

func (c Config) checkRotation() error {
	r := c.Rotation
	if r.MaxBytes <= 0 {
		return fail("cfg_rotation", "name", "max_bytes")
	}
	if r.MaxCollisions <= 0 {
		return fail("cfg_rotation", "name", "max_collisions")
	}
	if r.Event == "" || r.Reason == "" {
		return fail("cfg_rotation", "name", "event and reason")
	}
	return nil
}
