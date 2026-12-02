package canary

import (
	"errors"
	"fmt"
	"math"
	"strings"
)

const (
	maxValueLength  = 4096
	checkAlgoCRC    = "crc32-plus-one"
	checkMinBits    = 32
	minAlphabetSize = 2
)

func (f Formats) validate(cfg Config) error {
	if f.Version != supportedVersion {
		return errors.New("unsupported version")
	}
	for name, a := range f.Alphabets {
		if err := checkAlphabet(name, a, cfg); err != nil {
			return err
		}
	}
	for _, name := range sortedKeys(f.Values) {
		if err := f.validateValue(name, f.Values[name], cfg); err != nil {
			return fmt.Errorf("value %s: %w", name, err)
		}
	}
	for _, name := range sortedKeys(f.Kinds) {
		if err := f.validateKind(name, cfg); err != nil {
			return fmt.Errorf("kind %s: %w", name, err)
		}
	}
	if len(f.Kinds) == 0 {
		return errors.New("no kinds defined")
	}
	return nil
}

// checkAlphabet keeps alphabets printable and free of the characters the
// split pass strips, so a value can never be changed by stripping.
func checkAlphabet(name, a string, cfg Config) error {
	switch {
	case a == "" || !isPrintableASCII(a):
		return fmt.Errorf("alphabet %s must be printable ASCII", name)
	case strings.ContainsAny(a, cfg.Match.StripChars):
		return fmt.Errorf("alphabet %s contains a stripped character", name)
	case hasDuplicate(a):
		return fmt.Errorf("alphabet %s has duplicate characters", name)
	}
	return nil
}

func hasDuplicate(s string) bool {
	var seen [256]bool
	for i := range len(s) {
		if seen[s[i]] {
			return true
		}
		seen[s[i]] = true
	}
	return false
}

func (f Formats) validateValue(_ string, v ValueSpec, cfg Config) error {
	body := f.Alphabets[v.Alphabet]
	switch {
	case len(body) < minAlphabetSize:
		return errors.New("unknown or tiny alphabet " + v.Alphabet)
	case v.Length < 1 || v.Length > maxValueLength || v.Wrap < 0:
		return errors.New("length out of range")
	case !isPrintableASCII(v.Prefix) || strings.ContainsAny(v.Prefix, cfg.Match.StripChars):
		return errors.New("prefix must be printable without stripped characters")
	case v.Length < anchorLength(len(body), cfg.Match.MinAnchorBits):
		return errors.New("value too short for the anchor strength")
	}
	if err := f.validatePoison(v); err != nil {
		return err
	}
	return f.validateCheck(v)
}

func (f Formats) validatePoison(v ValueSpec) error {
	p := v.Poison
	if p == nil {
		return nil
	}
	poison, allowed := f.Alphabets[p.Alphabet], f.Alphabets[p.Real]
	switch {
	case p.At < 0 || p.At >= v.Length:
		return errors.New("poison position outside the value")
	case poison == "" || allowed == "":
		return errors.New("poison needs both alphabets")
	case strings.ContainsAny(poison, allowed):
		return errors.New("poison alphabet overlaps the real alphabet")
	}
	return nil
}

func (f Formats) validateCheck(v ValueSpec) error {
	c := v.Check
	if c == nil {
		return nil
	}
	a := f.Alphabets[c.Alphabet]
	bits := float64(c.Length) * math.Log2(float64(max(len(a), 1)))
	switch {
	case c.Algo != checkAlgoCRC:
		return errors.New("unknown checksum algorithm " + c.Algo)
	case len(a) < minAlphabetSize || bits < checkMinBits:
		return errors.New("checksum alphabet or length too small")
	}
	return nil
}

func (f Formats) validateKind(name string, cfg Config) error {
	k := f.Kinds[name]
	if !validName(k.FileName) {
		return errors.New("file_name must be a plain file name")
	}
	ids := placeholders(k.Template)
	if len(ids) == 0 || len(ids) > cfg.Limits.MaxValuesPerKind {
		return errors.New("template needs between one and max_values_per_kind placeholders")
	}
	guarded := false
	for _, id := range ids {
		v, ok := f.Values[id]
		if !ok {
			return errors.New("template uses undefined value " + id)
		}
		guarded = guarded || v.Poison != nil || v.Check != nil
	}
	if !guarded {
		return errors.New("a kind needs a poisoned or checksummed value so it is invalid by construction")
	}
	return nil
}
