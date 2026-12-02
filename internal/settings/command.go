package settings

import (
	"path/filepath"
	"slices"
	"strings"
	"unicode"
)

// shellSafeExtra are the punctuation characters that need no quoting.
const shellSafeExtra = "_@%+=:,./-"

// CommandLine builds the command string for a hook: the absolute binary path
// (quoted for the shell if it needs it), the hook word and the subcommand.
func (c *Config) CommandLine(binary, arg string) string {
	return shellQuote(binary) + " " + c.Hook.CommandWord + " " + arg
}

// Argv returns the argument vector that runs a registered hook without a
// shell: the binary, the hook word and the subcommand.
func (c *Config) Argv(binary, arg string) []string {
	return []string{binary, c.Hook.CommandWord, arg}
}

func isShellSafe(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune(shellSafeExtra, r)
}

func shellQuote(s string) string {
	if s != "" && !strings.ContainsFunc(s, func(r rune) bool { return !isShellSafe(r) }) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// splitter splits a command string into words, honouring single and double
// quotes and backslash escapes outside single quotes.
type splitter struct {
	words   []string
	cur     strings.Builder
	inWord  bool
	escaped bool
	quote   rune
}

func (s *splitter) flush() {
	if s.inWord {
		s.words = append(s.words, s.cur.String())
		s.cur.Reset()
		s.inWord = false
	}
}

func (s *splitter) feed(r rune) {
	switch {
	case s.escaped:
		s.cur.WriteRune(r)
		s.escaped = false
	case s.quote == '\'':
		s.single(r)
	case s.quote == '"':
		s.double(r)
	default:
		s.bare(r)
	}
}

func (s *splitter) single(r rune) {
	if r == '\'' {
		s.quote = 0
		return
	}
	s.cur.WriteRune(r)
}

func (s *splitter) double(r rune) {
	switch r {
	case '"':
		s.quote = 0
	case '\\':
		s.escaped = true
	default:
		s.cur.WriteRune(r)
	}
}

func (s *splitter) bare(r rune) {
	switch {
	case r == '\\':
		s.escaped, s.inWord = true, true
	case r == '\'' || r == '"':
		s.quote, s.inWord = r, true
	case unicode.IsSpace(r):
		s.flush()
	default:
		s.cur.WriteRune(r)
		s.inWord = true
	}
}

// splitCommand is just enough shell parsing to recognise Zaslon's own
// command line.
func splitCommand(command string) []string {
	var s splitter
	for _, r := range command {
		s.feed(r)
	}
	s.flush()
	return s.words
}

// ParseOwn recognises a Zaslon hook command. It accepts the shell form
// ("/path/zaslon hook pre") and the exec form (command is the binary and args
// are "hook", "pre"). It returns the binary and the subcommand.
func (c *Config) ParseOwn(command string, args []string) (binary, arg string, ok bool) {
	var words []string
	if len(args) > 0 {
		words = append([]string{command}, args...)
	} else {
		words = splitCommand(command)
	}
	if len(words) != 3 || words[1] != c.Hook.CommandWord || c.EventFor(words[2]) == "" {
		return "", "", false
	}
	if !slices.Contains(c.Hook.BinaryNames, baseName(words[0])) {
		return "", "", false
	}
	return words[0], words[2], true
}

// Printable makes text safe to show in an error message.
func Printable(s string) string {
	return strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) {
			return '?'
		}
		return r
	}, s)
}

// UsesExecForm reports whether hooks are written in exec form on goos.
func (c *Config) UsesExecForm(goos string) bool {
	return slices.Contains(c.Hook.ExecFormGOOS, goos)
}

// HasModeBits reports whether file permission bits mean something on goos.
func (c *Config) HasModeBits(goos string) bool {
	return !slices.Contains(c.ModelessGOOS, goos)
}

// IsExecutableName reports whether a file name has an executable extension.
// It is the executable test on platforms without mode bits.
func (c *Config) IsExecutableName(name string) bool {
	return slices.Contains(c.ExecutableExtensions, strings.ToLower(filepath.Ext(name)))
}

// baseName is the last element of a path written with either separator, so a
// Windows settings file is read the same way on every platform.
func baseName(p string) string {
	if i := strings.LastIndexAny(p, `/\`); i >= 0 {
		return p[i+1:]
	}
	return p
}
