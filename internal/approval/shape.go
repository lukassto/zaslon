package approval

import (
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/lukassto/zaslon/internal/secrets"
	"github.com/lukassto/zaslon/internal/shell"
)

// Placeholders of a shape. They are fixed words, so a shape never carries the
// value they replace.
const (
	phArg    = "<arg>"
	phPath   = "<path>"
	phFlag   = "<flag>"
	phValue  = "<value>"
	phName   = "<name>"
	phScript = "<script>"
	phURL    = "<url>"
	urlOpen  = "<url:"
	toolBash = "Bash"
)

var (
	plainWord = regexp.MustCompile(`^[a-z][a-z0-9_-]*$`)
	plainFlag = regexp.MustCompile(`^--?[A-Za-z0-9][A-Za-z0-9-]*$`)
	cmdName   = regexp.MustCompile(`^[a-z][a-z0-9_-]*$`)
	urlToken  = regexp.MustCompile(`^<url:[^<>\s]*>$`)
)

// Call is the part of a tool call a shape is made from.
type Call struct {
	Tool    string
	Command string
	// URL is the target of a WebFetch-like tool.
	URL string
	// HasPath says the call names a file path.
	HasPath bool
}

// Shaper turns calls into shapes. The shell analyser is built on first use.
type Shaper struct {
	cfg  ShapeCfg
	once sync.Once
	az   *shell.Analyzer
	err  error
	// wrappers is the user's wrapper table, so that a command behind a user
	// wrapper counts as wrapped and has no shape.
	wrappers []byte
}

// NewShaper returns a shaper with the limits of cfg.
func NewShaper(cfg Config) *Shaper { return &Shaper{cfg: cfg.Shape} }

// NewShaperWith is NewShaper for a session that has a user wrapper table, see
// [shell.Options]. A table that does not load leaves every shell command
// without a shape.
func NewShaperWith(cfg Config, wrappers []byte) *Shaper {
	return &Shaper{cfg: cfg.Shape, wrappers: wrappers}
}

func (s *Shaper) analyzer() (*shell.Analyzer, error) {
	s.once.Do(func() { s.az, s.err = shell.New(shell.Options{Wrappers: s.wrappers}) })
	return s.az, s.err
}

// Shape returns the generalised shape of the call, or false when the call has
// none. A shell command has a shape only when it is one plain, fully resolved
// command without wrapper, redirect, assignment or code string: anything else
// could hide a second action behind the same pattern, so it cannot be
// approved.
func (s *Shaper) Shape(c Call) (string, bool) {
	if c.Tool == "" || strings.ContainsAny(c.Tool, " \t\n") {
		return "", false
	}
	if c.Tool != toolBash && !slices.Contains(s.cfg.ShellTools, c.Tool) {
		if c.Command != "" {
			// A command of another tool (PowerShell) is not read as Bash, and a
			// shape without it would approve every command of that tool.
			return "", false
		}
		parts := []string{c.Tool}
		if c.HasPath {
			parts = append(parts, phPath)
		}
		if c.URL != "" {
			parts = append(parts, s.urlWord(c.URL))
		}
		return s.bound(strings.Join(parts, " "))
	}
	cmd, ok := s.plainCommand(c.Command)
	if !ok {
		return "", false
	}
	words := append([]string{toolBash, s.commandWord(cmd)}, s.argWords(cmd.Args)...)
	return s.bound(strings.Join(words, " "))
}

// plainCommand returns the one command of src when it has no wrapper,
// redirect, assignment, code string or unresolved part.
func (s *Shaper) plainCommand(src string) (shell.Command, bool) {
	az, err := s.analyzer()
	if err != nil {
		return shell.Command{}, false
	}
	an := az.Analyze(src)
	if an.Unparseable || an.Dynamic || an.Obscured || len(an.Commands) != 1 {
		return shell.Command{}, false
	}
	cmd := an.Commands[0]
	return cmd, cmd.Name != "" && !unresolved(cmd) && !wrapped(cmd) && len(cmd.Redirects) == 0 && len(cmd.Assigns) == 0
}

// unresolved says a part of the command is only known at run time.
func unresolved(c shell.Command) bool {
	return c.Dynamic || len(c.DynamicArgs) > 0 || len(c.GlobArgs) > 0
}

// wrapped says the command runs through a wrapper, an interpreter, a
// substitution or a list of arguments from stdin.
func wrapped(c shell.Command) bool {
	return len(c.Wrappers) > 0 || c.Interpreter != "" || c.Sub != "" || c.StdinArgs
}

func (s *Shaper) bound(shape string) (string, bool) {
	if len(shape) > s.cfg.MaxShape {
		return "", false
	}
	if _, findings := secrets.Redact(shape); len(findings) > 0 {
		return "", false
	}
	return shape, true
}

func (s *Shaper) commandWord(c shell.Command) string {
	if strings.Contains(c.Path, "/") || !cmdName.MatchString(c.Name) || len(c.Name) > s.cfg.MaxLiteral {
		return phScript
	}
	return c.Name
}

func (s *Shaper) argWords(args []string) []string {
	out := make([]string, 0, len(args))
	positional := 0
	for _, a := range args {
		if strings.HasPrefix(a, "-") && len(a) > 1 {
			out = append(out, s.flagWord(a))
			continue
		}
		out = append(out, s.positionalWord(a, positional))
		positional++
	}
	return out
}

func (s *Shaper) flagWord(a string) string {
	name, _, hasValue := strings.Cut(a, "=")
	if !plainFlag.MatchString(name) || len(name) > s.cfg.MaxFlag {
		return phFlag
	}
	if hasValue {
		return name + "=" + phValue
	}
	return name
}

func (s *Shaper) positionalWord(a string, index int) string {
	switch {
	case strings.Contains(a, "://"):
		return s.urlWord(a)
	case strings.ContainsAny(a, `/\`) || strings.HasPrefix(a, "~") || strings.HasPrefix(a, "."):
		return phPath
	case index < s.cfg.LiteralPositionals && plainWord.MatchString(a) && len(a) <= s.cfg.MaxLiteral:
		if _, findings := secrets.Redact(a); len(findings) == 0 {
			return a
		}
	}
	return phArg
}

// urlWord keeps the lower-case host of a URL and nothing else: no scheme,
// user information, port, path or query.
func (s *Shaper) urlWord(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" {
		return phURL
	}
	host := strings.ToLower(u.Hostname())
	if strings.ContainsAny(host, "<>") {
		return phURL
	}
	return urlOpen + host + ">"
}

// Anonymise removes what is specific to one machine or person from a shape:
// URL hosts, script names and every word that contains one of the hide terms
// (user name, host name, project name). Terms shorter than three bytes are
// ignored, they would match everything. The result is a shape too, so it can
// be compared to other anonymised shapes.
func Anonymise(shape string, hide []string) string {
	terms := make([]string, 0, len(hide))
	for _, h := range hide {
		if len(h) >= 3 {
			terms = append(terms, strings.ToLower(h))
		}
	}
	words := strings.Fields(shape)
	for i, w := range words {
		switch {
		case urlToken.MatchString(w):
			words[i] = phURL
		case i > 0 && containsAny(strings.ToLower(w), terms):
			words[i] = phName
		}
	}
	return strings.Join(words, " ")
}

func containsAny(s string, terms []string) bool {
	for _, t := range terms {
		if strings.Contains(s, t) {
			return true
		}
	}
	return false
}
