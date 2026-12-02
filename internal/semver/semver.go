// Package semver parses and orders semantic versions (major.minor.patch with
// an optional pre-release). The update command and the rules bundle loader
// share it.
package semver

import (
	"fmt"
	"strconv"
	"strings"
)

// Version is a semantic version without build metadata, which has no
// precedence.
type Version struct {
	Major, Minor, Patch uint64
	Pre                 []string
}

// Parse reads "1.2.3", "v1.2.3-rc.1" and "1.2.3+build". Leading zeros,
// missing parts and empty identifiers are errors.
func Parse(s string) (Version, error) {
	rest := strings.TrimPrefix(s, "v")
	rest, _, _ = strings.Cut(rest, "+")
	core, pre, hasPre := strings.Cut(rest, "-")
	parts := strings.Split(core, ".")
	if len(parts) != 3 {
		return Version{}, fmt.Errorf("version %q is not major.minor.patch", s)
	}
	var nums [3]uint64
	for i, p := range parts {
		n, err := parseNumeric(p)
		if err != nil {
			return Version{}, fmt.Errorf("version %q: %w", s, err)
		}
		nums[i] = n
	}
	v := Version{Major: nums[0], Minor: nums[1], Patch: nums[2]}
	if hasPre {
		ids, err := parsePre(pre)
		if err != nil {
			return Version{}, fmt.Errorf("version %q: %w", s, err)
		}
		v.Pre = ids
	}
	return v, nil
}

func parseNumeric(p string) (uint64, error) {
	if p == "" || (len(p) > 1 && p[0] == '0') {
		return 0, fmt.Errorf("%q is not a number without leading zeros", p)
	}
	n, err := strconv.ParseUint(p, 10, 63)
	if err != nil {
		return 0, fmt.Errorf("%q is not a number", p)
	}
	return n, nil
}

func parsePre(pre string) ([]string, error) {
	ids := strings.Split(pre, ".")
	for _, id := range ids {
		if id == "" || !alnumDash(id) {
			return nil, fmt.Errorf("pre-release identifier %q is invalid", id)
		}
		if isNumeric(id) && len(id) > 1 && id[0] == '0' {
			return nil, fmt.Errorf("pre-release identifier %q has a leading zero", id)
		}
	}
	return ids, nil
}

func alnumDash(s string) bool {
	for _, r := range s {
		if !idRune(r) {
			return false
		}
	}
	return true
}

func isNumeric(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return s != ""
}

// String renders the version without a leading v.
func (v Version) String() string {
	s := fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch)
	if len(v.Pre) > 0 {
		s += "-" + strings.Join(v.Pre, ".")
	}
	return s
}

// Compare returns -1, 0 or 1 by semver precedence.
func (v Version) Compare(o Version) int {
	for _, p := range [][2]uint64{{v.Major, o.Major}, {v.Minor, o.Minor}, {v.Patch, o.Patch}} {
		if c := cmpUint(p[0], p[1]); c != 0 {
			return c
		}
	}
	return comparePre(v.Pre, o.Pre)
}

func cmpUint(a, b uint64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// comparePre ranks a release above any of its pre-releases.
func comparePre(a, b []string) int {
	switch {
	case len(a) == 0 && len(b) == 0:
		return 0
	case len(a) == 0:
		return 1
	case len(b) == 0:
		return -1
	}
	for i := 0; i < len(a) && i < len(b); i++ {
		if c := compareID(a[i], b[i]); c != 0 {
			return c
		}
	}
	return cmpUint(uint64(len(a)), uint64(len(b)))
}

func compareID(a, b string) int {
	an, bn := isNumeric(a), isNumeric(b)
	switch {
	case an && bn:
		if len(a) != len(b) {
			return cmpUint(uint64(len(a)), uint64(len(b)))
		}
		return strings.Compare(a, b)
	case an:
		return -1
	case bn:
		return 1
	}
	return strings.Compare(a, b)
}

// idRune reports whether r may appear in a pre-release identifier: letters,
// digits and dash.
func idRune(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-'
}
