package shell

import (
	"fmt"
	"strings"
)

// nameSet is a set of words: option names, command names, note ids.
type nameSet map[string]bool

// validWord reports whether s can be a command name or note id: not empty and
// free of white space.
func validWord(s string) bool {
	return s != "" && !strings.ContainsAny(s, " \t\r\n")
}

// validFlag reports whether s looks like an option: a dash or plus followed by
// at least one character, without white space.
func validFlag(s string) bool {
	return validWord(s) && len(s) > 1 && (s[0] == '-' || s[0] == '+')
}

// buildSet makes a set of the words in list. Every word must satisfy valid
// and appear once, so a duplicated or malformed entry fails at load time.
// what names the table in the error message.
func buildSet(what string, list []string, valid func(string) bool) (nameSet, error) {
	out := make(nameSet, len(list))
	for _, w := range list {
		if !valid(w) {
			return nil, fmt.Errorf("%s: malformed entry %q", what, w)
		}
		if out[w] {
			return nil, fmt.Errorf("%s: duplicate entry %q", what, w)
		}
		out[w] = true
	}
	return out, nil
}

// flagSet is buildSet for option names.
func flagSet(what string, list []string) (nameSet, error) {
	return buildSet(what, list, validFlag)
}

// wordSet is buildSet for command names.
func wordSet(what string, list []string) (nameSet, error) {
	return buildSet(what, list, validWord)
}

// nonEmptyFlags is flagSet for tables that must not be empty.
func nonEmptyFlags(what string, list []string) (nameSet, error) {
	if len(list) == 0 {
		return nil, fmt.Errorf("%s: the list must not be empty", what)
	}
	return flagSet(what, list)
}
