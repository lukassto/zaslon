package canary

import (
	"errors"
	"strings"
)

const (
	supportedVersion = 1
	maxHitsCeiling   = 1024
	minScanBytes     = 1024
	minAnchorBits    = 32
	maxAnchorBits    = 256
	maxHashLength    = 64
	minIDLength      = 6
	maxIDLength      = 32
)

func (c Config) validate() error {
	if c.Version != supportedVersion {
		return errors.New("unsupported version")
	}
	checks := []func() error{c.validateLimits, c.validateMatch, c.validateNames, c.validateModes}
	for _, check := range checks {
		if err := check(); err != nil {
			return err
		}
	}
	return nil
}

func (c Config) validateLimits() error {
	l := c.Limits
	switch {
	case l.MaxCanaries < 1 || l.MaxFileBytes < 1 || l.MaxRecordBytes < 1:
		return errors.New("limits must be positive")
	case l.MaxScanBytes < minScanBytes:
		return errors.New("max_scan_bytes is too small")
	case l.MaxHits < 1 || l.MaxHits > maxHitsCeiling:
		return errors.New("max_hits out of range")
	case l.MaxAnchorsPerValue < 1 || l.MaxValuesPerKind < 1:
		return errors.New("anchor and value limits must be positive")
	}
	return nil
}

func (c Config) validateMatch() error {
	m := c.Match
	if err := validateNamesOf(m.Forms, "form", func(n string) bool { _, ok := formFor(n); return ok }); err != nil {
		return err
	}
	if err := validateNamesOf(m.Views, "view", func(n string) bool { return n == ViewSplit || n == ViewPercent }); err != nil {
		return err
	}
	if m.StripChars == "" || !isASCII(m.StripChars) {
		return errors.New("strip_chars must be a non-empty ASCII set")
	}
	if m.MinAnchorBits < minAnchorBits || m.MinAnchorBits > maxAnchorBits || m.MinNeedleLength < 1 {
		return errors.New("anchor strength out of range")
	}
	return nil
}

// validateNamesOf checks that every name is known. Forms must not be empty,
// views may be.
func validateNamesOf(names []string, what string, known func(string) bool) error {
	if what == "form" && len(names) == 0 {
		return errors.New("at least one match form is needed")
	}
	for _, n := range names {
		if !known(n) {
			return errors.New("unknown match " + what + " " + n)
		}
	}
	return nil
}

func (c Config) validateNames() error {
	if err := c.validateHashAndID(); err != nil {
		return err
	}
	st := c.State
	switch {
	case !strings.HasPrefix(st.RecordSuffix, ".") || !validName(st.RecordSuffix) || !validName(st.LockName):
		return errors.New("state file names must be plain names")
	case c.Plant.GitIgnore && !validName(c.Plant.IgnoreFile):
		return errors.New("ignore_file must be a plain file name")
	}
	return nil
}

func (c Config) validateHashAndID() error {
	h, id := c.Hash, c.ID
	switch {
	case h.Prefix == "" || !isPrintableASCII(h.Prefix) || h.Length < 4 || h.Length > maxHashLength:
		return errors.New("hash reference out of range")
	case id.Prefix == "" || id.Alphabet == "" || !isFileSafe(id.Prefix+id.Alphabet):
		return errors.New("id prefix and alphabet must be file safe")
	case id.Length < minIDLength || id.Length > maxIDLength:
		return errors.New("id length out of range")
	}
	return nil
}

func (c Config) validateModes() error {
	if !c.Plant.FileMode.privateOnly() || !c.Plant.DirMode.privateOnly() {
		return errors.New("modes must not grant group or other access")
	}
	if m := c.Plant.IgnoreMode; m == 0 || m&^0o644 != 0 {
		return errors.New("ignore_mode must be at most 0644")
	}
	return nil
}
