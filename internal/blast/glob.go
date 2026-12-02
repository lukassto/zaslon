package blast

import (
	"fmt"
	"path"
	"strings"
)

// globChars are the characters that make a path a pattern.
const globChars = "*?["

// IsGlob reports whether p contains a pattern character.
func IsGlob(p string) bool { return strings.ContainsAny(p, globChars) }

// Expand replaces every pattern in targets by the entries it matches. Only
// the last path element may be a pattern, which covers `*`, `./*`, `dir/*`,
// `.*` and `**`; anything else is ErrNotApplicable. It lists the directory
// names and nothing more: no file is opened and no entry is inspected. Like a
// shell, a pattern that does not start with a dot skips hidden entries, and
// `**` without globstar means `*`. More matches than the entry cap stop the
// listing and set atLeast.
func (m Measurer) Expand(targets []string) (out []string, atLeast bool, err error) {
	for _, t := range targets {
		if !IsGlob(t) {
			out = append(out, t)
			continue
		}
		var capped bool
		if out, capped, err = m.expandOne(out, t); err != nil || capped {
			return out, capped, err
		}
	}
	return out, false, nil
}

// expandOne appends the matches of one pattern to out.
func (m Measurer) expandOne(out []string, t string) (res []string, atLeast bool, err error) {
	dir, pat := path.Split(t)
	if IsGlob(dir) || pat == "" {
		return nil, false, ErrNotApplicable
	}
	if strings.Trim(pat, "*") == "" {
		pat = "*"
	}
	room := m.Limits.MaxEntries - len(out)
	entries, lerr := m.FS.ReadDirN(path.Clean(dir), room+1)
	if lerr != nil {
		return nil, false, fmt.Errorf("blast: %w", lerr)
	}
	for _, e := range entries {
		match, merr := matches(pat, e.Name())
		if merr != nil {
			return nil, false, merr
		}
		if !match {
			continue
		}
		if len(out) >= m.Limits.MaxEntries {
			return out, true, nil
		}
		out = append(out, path.Join(dir, e.Name()))
	}
	return out, len(entries) > room, nil
}

// matches applies the shell rule for hidden entries on top of path.Match.
func matches(pat, name string) (bool, error) {
	ok, err := path.Match(pat, name)
	if err != nil {
		return false, ErrNotApplicable
	}
	hidden := name[0] == '.' && pat[0] != '.'
	return ok && !hidden && name != "." && name != "..", nil
}
