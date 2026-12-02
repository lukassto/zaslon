package secrets

import "strings"

// expansion is the result of expanding a leading variable.
type expansion struct {
	path string
	// unknownRoot is set when the path starts with a variable that could not be
	// resolved, so its location is unknown.
	unknownRoot bool
}

// expandVars resolves a leading ~, ~user, $VAR, ${VAR} or %VAR%. The variables
// that stand for a location come from env_paths in paths.yml, never from the
// environment of the process.
func (m *pathMatcher) expandVars(p, home string) expansion {
	switch {
	case p == "~" || strings.HasPrefix(p, "~/"):
		return expansion{path: homeOrTilde(home) + p[1:]}
	case strings.HasPrefix(p, "~"):
		// ~user: another account's home, location unknown.
		if i := strings.IndexByte(p, '/'); i > 0 {
			return expansion{path: "~" + p[i:]}
		}
		return expansion{path: "~"}
	case strings.HasPrefix(p, "$"):
		name, rest, ok := splitDollar(p)
		if !ok {
			return expansion{path: p, unknownRoot: true}
		}
		return m.expandNamed(name, rest, home)
	case strings.HasPrefix(p, "%"):
		return m.expandPercent(p, home)
	}
	return expansion{path: p}
}

// expandPercent handles %VAR% and the Windows %HOMEDRIVE%%HOMEPATH% pair.
func (m *pathMatcher) expandPercent(p, home string) expansion {
	end := strings.IndexByte(p[1:], '%')
	if end <= 0 {
		return expansion{path: p}
	}
	name := p[1 : 1+end]
	rest := p[2+end:]
	if name == "HOMEDRIVE" && strings.HasPrefix(rest, "%HOMEPATH%") {
		return m.expandNamed("HOMEPATH", rest[len("%HOMEPATH%"):], home)
	}
	return m.expandNamed(name, rest, home)
}

func (m *pathMatcher) expandNamed(name, rest, home string) expansion {
	if base, ok := m.p.EnvPaths[strings.ToUpper(name)]; ok {
		return expansion{path: strings.Replace(base, "~", homeOrTilde(home), 1) + rest}
	}
	return expansion{path: rest, unknownRoot: true}
}

// splitDollar splits $NAME/rest and ${NAME}/rest.
func splitDollar(p string) (name, rest string, ok bool) {
	if strings.HasPrefix(p, "${") {
		end := strings.IndexByte(p, '}')
		if end < 3 {
			return "", "", false
		}
		return p[2:end], p[end+1:], true
	}
	i := 1
	for i < len(p) && (p[i] == '_' || isAlnum(p[i])) {
		i++
	}
	if i == 1 {
		return "", "", false
	}
	return p[1:i], p[i:], true
}

// homeOrTilde returns home, or the literal "~" when the caller gave none, in
// which case normalise still recognises the tilde form.
func homeOrTilde(home string) string {
	if home == "" {
		return "~"
	}
	return strings.ReplaceAll(home, `\`, "/")
}
