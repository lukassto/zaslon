package longopts

import (
	"slices"
	"sort"
	"strings"
)

// longPrefix starts every long option.
const longPrefix = "--"

// Session expands the options of one command line. A nil Session expands
// nothing, so a caller needs no check for a tool that reads its options as
// written.
type Session struct {
	opts []string
	// from is the index of the first argument whose options are expanded.
	from int
}

// Session starts the expansion for a command line of tool with the given
// arguments. It returns nil when the tool does not abbreviate, when it has
// commands and the command word is missing or unknown, or when the data
// cannot be read.
func (r *Resolver) Session(tool string, args []string) *Session {
	if !hasLongOption(args) {
		return nil
	}
	t := r.tableOf(tool)
	if t == nil {
		return nil
	}
	if !t.hasCommands() {
		return &Session{opts: t.common}
	}
	i := t.commandIndex(args)
	if i < 0 {
		return nil
	}
	opts, ok := r.commandOptions(t, args[i])
	if !ok {
		return nil
	}
	return &Session{opts: opts, from: i + 1}
}

// hasLongOption reports whether any argument looks like a long option, so a
// command line without one never reads a table.
func hasLongOption(args []string) bool {
	for _, a := range args {
		if len(a) > len(longPrefix) && strings.HasPrefix(a, longPrefix) {
			return true
		}
	}
	return false
}

// commandIndex finds the command word: the first argument that is not an
// option, after the global options. Global options that take a value
// consume the next word. It returns -1 when there is none.
func (t *table) commandIndex(args []string) int {
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == longPrefix:
			return -1
		case !strings.HasPrefix(a, "-") || a == "-":
			return i
		case t.globalValue[a]:
			i++
		}
	}
	return -1
}

// Expand returns the full long options the spelling name (such as "--forc",
// without a value) at argument index i may stand for. An exact option name,
// a name no option starts with, a short option and a spelling before the
// command word are returned unchanged. certain is false when several options
// share the prefix: a caller must then treat the command as carrying all of
// them. The options are sorted.
func (s *Session) Expand(i int, name string) (names []string, certain bool) {
	if !s.expands(i, name) {
		return []string{name}, true
	}
	cands := s.candidates(name)
	switch len(cands) {
	case 0:
		return []string{name}, true
	case 1:
		return cands, true
	}
	return cands, false
}

// expands reports whether the spelling at index i is a long option that may
// be an abbreviation.
func (s *Session) expands(i int, name string) bool {
	return s != nil && i >= s.from && strings.HasPrefix(name, longPrefix) && len(name) > len(longPrefix)
}

// candidates returns the options that start with name. An option that equals
// name is the only candidate: an exact name wins over longer ones.
func (s *Session) candidates(name string) []string {
	at := sort.SearchStrings(s.opts, name)
	if at < len(s.opts) && s.opts[at] == name {
		return []string{name}
	}
	var out []string
	for _, o := range s.opts[at:] {
		if !strings.HasPrefix(o, name) {
			break
		}
		out = append(out, o)
	}
	return slices.Clone(out)
}
