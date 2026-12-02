package policy

import (
	"errors"
	"slices"
	"strings"

	"github.com/lukassto/zaslon/internal/shell"
)

// AccessFile is the data that tells the engine which arguments of a command
// are file paths and whether they are read or written (data/access.yaml).
type AccessFile struct {
	Version int `yaml:"version"`
	// SkipRead lists commands whose arguments are never read as files, such as
	// echo or ssh (which uses a key without printing it).
	SkipRead []string `yaml:"skip_read"`
	// WriteAll lists commands that write or destroy every path argument.
	WriteAll []string `yaml:"write_all"`
	// WriteLast lists commands that read their sources and write the last path.
	WriteLast []string `yaml:"write_last"`
	// WriteWithFlag maps a command to the flags that turn its operands into writes.
	WriteWithFlag map[string][]string `yaml:"write_with_flag"`
	// TextFlags maps a command to the flags whose value is text, not a path.
	TextFlags map[string][]string `yaml:"text_flags"`
	// PatternFirst maps a search command to the flags that take a value. The
	// first operand of such a command is the pattern, not a file, unless
	// PatternFlags gives the pattern, so `grep process.env src/` does not read
	// a file called process.env.
	PatternFirst map[string][]string `yaml:"pattern_first"`
	// PatternFlags are the flags that give the pattern or a file of patterns,
	// in which case no operand is the pattern.
	PatternFlags []string `yaml:"pattern_flags"`
	// OutputCounters maps a command to the flags that make it print only a
	// count or an exit status of what it reads. An empty list means it always
	// does. `env | grep -c .` shows no secret, so it is not a dump of them.
	OutputCounters map[string][]string `yaml:"output_counters"`
	// WritePrefixes mark "key=path" operands that are written, such as dd's of=.
	WritePrefixes  []string `yaml:"write_prefixes"`
	WriteRedirects []string `yaml:"write_redirects"`
	ReadRedirects  []string `yaml:"read_redirects"`
	// CodeWriteWords are substrings of interpreter code that mean the code writes
	// files, so the paths it names count as written.
	CodeWriteWords []string `yaml:"code_write_words"`
	// CodeDelimiters are the characters that separate path-like tokens in code.
	CodeDelimiters string `yaml:"code_delimiters"`
	// HarmlessPaths are device files that are neither read nor written in a way that matters.
	HarmlessPaths []string `yaml:"harmless_paths"`
	// HarmlessGlobs are path patterns of ordinary source files. A glob such as
	// "**/*.go" could expand to a credential file by the letter of the
	// catalogue, which would make every source search a question.
	HarmlessGlobs []string `yaml:"harmless_globs"`
}

// accessData is AccessFile with set lookups.
type accessData struct {
	f        AccessFile
	skip     map[string]struct{}
	writeAll map[string]struct{}
	last     map[string]struct{}
}

func newAccessData(f AccessFile) (*accessData, error) {
	if len(f.WriteRedirects) == 0 {
		return nil, errors.New("policy: access data has no write_redirects")
	}
	return &accessData{f: f, skip: toSet(f.SkipRead), writeAll: toSet(f.WriteAll), last: toSet(f.WriteLast)}, nil
}

func toSet(items []string) map[string]struct{} {
	m := make(map[string]struct{}, len(items))
	for _, s := range items {
		m[s] = struct{}{}
	}
	return m
}

// commandAccesses lists the paths a simple command reads and writes,
// including its redirections. It over-approximates on purpose: every
// path-shaped argument of a command that is not in SkipRead counts as read.
func commandAccesses(c *shell.Command, d *accessData, maxPath int) []access {
	var out []access
	for _, r := range c.Redirects {
		if r.Target == "" || slices.Contains(d.f.HarmlessPaths, r.Target) {
			continue
		}
		if slices.Contains(d.f.WriteRedirects, r.Op) {
			out = append(out, access{path: unquote(r.Target), write: true})
		} else if slices.Contains(d.f.ReadRedirects, r.Op) {
			out = append(out, access{path: unquote(r.Target)})
		}
	}
	name := strings.TrimSuffix(strings.ToLower(c.Name), ".exe")
	if _, skip := d.skip[name]; skip && c.Sub == "" {
		// Inside a substitution the output is an argument of another command,
		// so `cat $(echo ~/.ssh/id_rsa)` still names the file it reads.
		return out
	}
	out = append(out, argAccesses(c, name, d, maxPath)...)
	if c.Code != "" {
		out = append(out, codeAccesses(c.Code, d, maxPath)...)
	}
	return out
}

// codeAccesses treats every token of an interpreter one-liner as a path that
// may be read, and written too when the code contains a write word. Most tokens are
// no paths at all, which is harmless: only guard and credential globs match.
func codeAccesses(code string, d *accessData, maxPath int) []access {
	write := false
	for _, w := range d.f.CodeWriteWords {
		if strings.Contains(code, w) {
			write = true
			break
		}
	}
	var out []access
	for _, t := range strings.FieldsFunc(code, func(r rune) bool {
		return r <= ' ' || strings.ContainsRune(d.f.CodeDelimiters, r)
	}) {
		if len(t) < minTokenLen || len(t) > maxPath {
			continue
		}
		out = append(out, access{path: t})
		if write {
			out = append(out, access{path: t, write: true})
		}
		if strings.HasPrefix(t, "/.") {
			// Code that builds a path from an environment variable leaves the
			// home directory out of the literal, as in "$ENV{HOME}/.aws/credentials".
			out = append(out, access{path: "~" + t})
		}
	}
	return out
}

// minTokenLen is the shortest token of interpreter code worth treating as a
// path: the shortest guard or credential file name has three characters.
const minTokenLen = 3

func argAccesses(c *shell.Command, name string, d *accessData, maxPath int) []access {
	args := c.Args
	if vf, ok := d.f.PatternFirst[name]; ok {
		args = withoutPattern(args, vf, d.f.PatternFlags)
	}
	cands := candidates(args, d.f.TextFlags[name], maxPath)
	_, all := d.writeAll[name]
	_, last := d.last[name]
	withFlag := hasAnyFlag(c.Args, d.f.WriteWithFlag[name])
	out := make([]access, 0, len(cands))
	for i, cd := range cands {
		w := all || withFlag || (last && i == len(cands)-1) || hasPrefix(cd.raw, d.f.WritePrefixes)
		out = append(out, access{path: cd.path, write: w})
	}
	return out
}

// countsOnly reports whether the command that follows the unit in its pipeline
// prints only a count of the lines it reads, so the output of the unit does not
// leave the pipeline.
func (d *accessData) countsOnly(an *shell.Analysis, index int) bool {
	for _, pl := range an.Pipelines {
		for j, idx := range pl {
			if idx != index || j+1 >= len(pl) {
				continue
			}
			next := &an.Commands[pl[j+1]]
			flags, ok := d.f.OutputCounters[strings.ToLower(next.Name)]
			if !ok {
				return false
			}
			return len(flags) == 0 || hasAnyFlag(next.Args, flags)
		}
	}
	return false
}

// withoutPattern drops the first operand of a search command, which is the
// pattern. Nothing is dropped when a flag gives the pattern, or when a
// flag cluster such as -ie may end in one.
func withoutPattern(args, valueFlags, patternFlags []string) []string {
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--":
			return slices.Delete(slices.Clone(args), i+1, min(i+2, len(args)))
		case givesPattern(a, patternFlags):
			return args
		case slices.Contains(valueFlags, a):
			i++
		case strings.HasPrefix(a, "-") && len(a) > 1:
			continue
		default:
			return slices.Delete(slices.Clone(args), i, i+1)
		}
	}
	return args
}

// givesPattern reports whether a flag token carries the pattern: -e, -f, their
// long forms with =, or a short cluster that ends in e or f such as -ie.
func givesPattern(a string, patternFlags []string) bool {
	if slices.Contains(patternFlags, a) || hasFlagWithValue(a, patternFlags) {
		return true
	}
	return strings.HasPrefix(a, "-") && !strings.HasPrefix(a, "--") && len(a) > 1 && strings.ContainsAny(a[len(a)-1:], "ef")
}

// hasFlagWithValue reports whether a is "--flag=value" for one of the flags.
func hasFlagWithValue(a string, flags []string) bool {
	name, _, ok := strings.Cut(a, "=")
	return ok && slices.Contains(flags, name)
}

// candidate is an argument that may name a file.
type candidate struct {
	raw, path string
}

// candidates picks the arguments that can be paths. Values of text flags are
// skipped, "--flag=value", "@file" and "key=value" forms yield their value.
func candidates(args, textFlags []string, maxPath int) []candidate {
	var out []candidate
	for i := 0; i < len(args); i++ {
		a := args[i]
		if slices.Contains(textFlags, a) {
			i++
			continue
		}
		if p, ok := pathOfArg(a, maxPath); ok {
			out = append(out, candidate{raw: a, path: p})
		}
	}
	return out
}

func pathOfArg(a string, maxPath int) (string, bool) {
	if a == "" || a == "-" || len(a) > maxPath {
		return "", false
	}
	if a[0] == '-' {
		v, ok := flagValue(a)
		if !ok {
			return "", false
		}
		a = v
	} else if k, v, ok := strings.Cut(a, "="); ok && !strings.Contains(k, "/") {
		a = v
	}
	a = unquote(strings.TrimPrefix(a, "@"))
	if a == "" || strings.ContainsAny(a, "\n\r\t") {
		return "", false
	}
	return a, true
}

// flagValue returns the value attached to a flag token: "--out=file" or
// "-d@file". A flag without an attached value has none.
func flagValue(a string) (string, bool) {
	if strings.HasPrefix(a, "--") {
		_, v, ok := strings.Cut(a, "=")
		return v, ok
	}
	if i := strings.IndexByte(a, '@'); i > 0 {
		return a[i:], true
	}
	return "", false
}

func hasAnyFlag(args, flags []string) bool {
	for _, a := range args {
		for _, f := range flags {
			if a == f || (len(f) == 2 && strings.HasPrefix(a, "-") && !strings.HasPrefix(a, "--") && strings.Contains(a[1:], f[1:])) {
				return true
			}
		}
	}
	return false
}

func hasPrefix(s string, prefixes []string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}
