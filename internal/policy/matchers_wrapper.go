package policy

import "strings"

// assignsNoneMatcher requires that no assignment of the command matches a
// pattern. It is the exemption of assignsAnyMatcher: a command without
// assignments, or a unit that is no command, passes. An assignment whose value
// could not be resolved is matched as written, so a value the rule does not
// spell out keeps the rule in force.
type assignsNoneMatcher struct {
	pats []string
	ci   bool
}

func (a assignsNoneMatcher) match(m *matchCtx) bool {
	if m.u.kind != unitCommand || m.u.cmd == nil {
		return true
	}
	for _, as := range m.u.cmd.Assigns {
		if anyWildCI(a.ci, a.pats, as) {
			return false
		}
	}
	return true
}

// wrapperOptsMatcher reads the options that wrappers were given before their
// command. Each list that is set needs one option that matches it, and the
// options are those of the wrappers named by wrappers_any, or of every wrapper
// when none is named. The chain check itself is wrappersMatcher.
type wrapperOptsMatcher struct {
	wrappers map[string]struct{}
	flags    []string
	values   []string
	ci       bool
}

func (w wrapperOptsMatcher) match(m *matchCtx) bool {
	if m.u.kind != unitCommand || m.u.cmd == nil {
		return false
	}
	c := m.u.cmd
	if len(w.flags) == 0 && len(w.values) == 0 {
		return true
	}
	flagHit, valueHit := len(w.flags) == 0, len(w.values) == 0
	for _, o := range c.WrapperOpts {
		if w.wrappers != nil {
			if _, ok := w.wrappers[strings.ToLower(o.Wrapper)]; !ok {
				continue
			}
		}
		if !flagHit && anyWildCI(w.ci, w.flags, o.Flag) {
			flagHit = true
			m.factArg = o.Normal()
		}
		if !valueHit && anyWildCI(w.ci, w.values, o.Normal()) {
			valueHit = true
			m.factArg = o.Normal()
		}
	}
	return flagHit && valueHit
}

// normaliseOptionPattern turns a pattern written "--as admin" into the
// normalised form "--as=admin" that recorded options have.
func normaliseOptionPattern(p string) string {
	if strings.Contains(p, "=") {
		return p
	}
	flag, value, ok := strings.Cut(p, " ")
	if !ok {
		return p
	}
	return flag + "=" + strings.TrimSpace(value)
}
