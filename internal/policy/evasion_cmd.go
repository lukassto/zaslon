package policy

import (
	"strings"
	"unicode"
)

// globCommand finds a glob character in the command word of an absolute
// path, as in /???/rm or /bin/r?. The shell expands it to a real command at
// run time, so no rule that names the command can match the text. The
// patterns of the rule select the spelling, so a glob in an argument
// (ls /usr/*) or in a relative script name never matches.
func (r *evasionRule) globCommand(u *unit) (string, bool) {
	for _, w := range commandWords(u.cmd.Raw, len(u.cmd.Wrappers)) {
		if r.matchesAny(w) {
			return w, true
		}
	}
	return "", false
}

// commandWords returns the words of a simple command that can be the command
// word: the first one that is not an assignment, plus the next ones when
// wrappers (sudo, env, nohup) stand in front of it.
func commandWords(raw string, wrappers int) []string {
	var out []string
	for _, f := range strings.Fields(raw) {
		if strings.Contains(f, "=") && !strings.HasPrefix(f, "/") {
			continue
		}
		out = append(out, f)
		if len(out) > wrappers {
			break
		}
	}
	return out
}

// mixedScriptHost finds a host name with letters of two scripts in one name,
// such as a Cyrillic a inside an otherwise Latin host. It is the way a look-alike
// of a trusted host is written. A host of one script, with or without
// non-ASCII letters, passes.
func (r *evasionRule) mixedScriptHost(u *unit) (string, bool) {
	var ops []operand
	if av := parseArgv(u.cmd, argvStyle{}); av != nil {
		ops = av.pos
	}
	for _, h := range u.hosts(true, ops) {
		if mixesScripts(h) {
			return h, true
		}
	}
	return "", false
}

func mixesScripts(host string) bool {
	if !hasNonASCII(host) {
		return false
	}
	for _, label := range strings.Split(host, ".") {
		var first *unicode.RangeTable
		for _, r := range label {
			if !unicode.IsLetter(r) {
				continue
			}
			t := scriptOf(r)
			switch {
			case t == nil:
			case first == nil:
				first = t
			case first != t:
				return true
			}
		}
	}
	return false
}

// scriptOf returns the script table of a letter, nil when it belongs to none.
func scriptOf(r rune) *unicode.RangeTable {
	for _, t := range unicode.Scripts {
		if unicode.Is(t, r) {
			return t
		}
	}
	return nil
}
