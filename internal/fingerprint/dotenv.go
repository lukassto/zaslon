package fingerprint

import (
	"slices"
	"strings"
)

// CredentialTokens returns the eligible values of the text of a credential file.
//
// Many credential files are dotenv files, and those also hold values that are no
// secret: a public API URL, a variable that the build ships to every browser, a
// path or a shell expansion in an Xcode environment file. A fingerprint of such
// a value denies every later command that mentions it. So a line of the form
// KEY=VALUE is read as one: the key is never fingerprinted, the value of a key
// with a public prefix is skipped, and the value of any other key is cut into
// the parts that are public by shape (a host, a path, a shell expansion) and the
// rest, which keeps the plain [Tokens] rule.
//
// Anything that does not parse as such a line, including a comment line, a
// line with a stray closing quote and every line of a PEM block, a JSON file or
// a keystore, keeps the plain rule. The result never holds text outside a
// token that [Tokens] would have returned.
func CredentialTokens(text string, cfg Config) []string {
	lines := strings.Split(text, "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		out = append(out, lineTokens(line, cfg)...)
	}
	return out
}

// PublicValues returns the values of the KEY=VALUE lines of a credential file
// that CredentialTokens records nothing of. The secret redactor reports the
// values of a file that looks like an environment dump, public ones included, so
// the caller uses this list to drop those reports as well. A value that also
// stays recorded through another line is not listed.
func PublicValues(text string, cfg Config) []string {
	kept := strings.Join(CredentialTokens(text, cfg), "\n")
	var out []string
	for _, line := range strings.Split(text, "\n") {
		key, rest, ok := splitAssignment(line, cfg)
		if !ok {
			continue
		}
		value, _, ok := splitValue(rest)
		if !ok || value == "" || strings.Contains(kept, value) {
			continue
		}
		if hasPublicPrefix(key, cfg) || len(valueTokens(value, cfg)) == 0 {
			out = append(out, value)
		}
	}
	return out
}

// lineTokens applies the dotenv rules to one line.
func lineTokens(line string, cfg Config) []string {
	plain := func() []string { return Tokens(line, ClassCredentialFile, cfg) }
	key, rest, ok := splitAssignment(line, cfg)
	if !ok {
		return plain()
	}
	value, comment, ok := splitValue(rest)
	if !ok {
		return plain()
	}
	// A comment can hold a secret too, so it keeps the plain rule.
	out := Tokens(comment, ClassCredentialFile, cfg)
	if hasPublicPrefix(key, cfg) {
		return withinPlain(out, plain())
	}
	return withinPlain(append(out, valueTokens(value, cfg)...), plain())
}

// withinPlain keeps the tokens that lie inside one of the plain tokens of the
// line. A part of a value can be eligible alone while the plain token around it
// is not, for example when an unclosed expansion joins it to other text, and the
// dotenv rules never record more than the plain rule would.
func withinPlain(toks, plain []string) []string {
	return slices.DeleteFunc(toks, func(tok string) bool {
		return !slices.ContainsFunc(plain, func(p string) bool { return strings.Contains(p, tok) })
	})
}

// splitAssignment splits "KEY=rest" and "export KEY=rest". The key must look like
// a variable name and must not itself be a token worth fingerprinting: a line of
// base64 that ends in "=" has the same shape, and it is a secret.
func splitAssignment(line string, cfg Config) (key, rest string, ok bool) {
	s := strings.TrimSpace(line)
	if after, found := strings.CutPrefix(s, "export"); found && after != "" && (after[0] == ' ' || after[0] == '\t') {
		s = strings.TrimLeft(after, " \t")
	}
	k, r, found := strings.Cut(s, "=")
	if !found {
		return "", "", false
	}
	k = strings.TrimRight(k, " \t")
	if !isVarName(k) || Eligible(k, ClassCredentialFile, cfg) {
		return "", "", false
	}
	return k, strings.TrimLeft(r, " \t"), true
}

func isVarName(k string) bool {
	if k == "" || isDigit(k[0]) {
		return false
	}
	for i := range len(k) {
		if c := k[i]; c != '_' && c != '.' && !isLetter(c) && !isDigit(c) {
			return false
		}
	}
	return true
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// splitValue cuts the value of an assignment from a trailing comment. A quoted
// value ends at its closing quote, and only a comment may follow it. An unquoted
// value ends at the first "#" that follows white space, as dotenv reads it.
func splitValue(rest string) (value, comment string, ok bool) {
	if rest == "" {
		return "", "", true
	}
	if q := rest[0]; q == '"' || q == '\'' {
		return splitQuoted(rest, q)
	}
	i := strings.IndexAny(rest, " \t")
	if i < 0 {
		return rest, "", true
	}
	if j := strings.Index(rest[i:], "#"); j >= 0 && strings.TrimLeft(rest[i:i+j], " \t") == "" {
		return rest[:i], rest[i+j:], true
	}
	// A second word is not a dotenv value, so the plain rule reads the line.
	return "", "", false
}

// splitQuoted reads a value that opens with the quote q.
func splitQuoted(rest string, q byte) (value, comment string, ok bool) {
	for i := 1; i < len(rest); i++ {
		switch {
		case rest[i] == '\\' && q == '"':
			i++
		case rest[i] == q:
			tail := strings.TrimSpace(rest[i+1:])
			if tail != "" && tail[0] != '#' {
				return "", "", false
			}
			return rest[1:i], tail, true
		}
	}
	// No closing quote: the value goes on in the next lines.
	return "", "", false
}

func hasPublicPrefix(key string, cfg Config) bool {
	return slices.ContainsFunc(cfg.Values.Dotenv.PublicPrefixes, func(p string) bool {
		return p != "" && strings.HasPrefix(key, p)
	})
}

// valueTokens returns the eligible tokens of a value after its public parts are
// taken out.
func valueTokens(value string, cfg Config) []string {
	toks, _ := cutValue(value, ClassCredentialFile, cfg)
	return toks
}

// cutValue cuts a value into its public parts and the rest. It returns the
// eligible tokens of the rest, judged by class, and whether any part was public
// by shape. The path segments of a URL or a path always follow the credential
// file rule, which skips words, because a segment such as "build-cache" is no
// secret in any class.
func cutValue(value string, class Class, cfg Config) (toks []string, public bool) {
	stripped := stripExpansions(value)
	public = stripped != value
	fields := strings.Fields(stripped)
	toks = make([]string, 0, len(fields))
	for _, field := range fields {
		t, pub := fieldTokens(field, class, cfg)
		toks = append(toks, t...)
		public = public || pub
	}
	return toks, public
}

// DumpValueTokens returns what to record of a value that the secret redactor
// reported inside an environment dump. The redactor reports every value of such
// a dump that looks random, a path or a URL host as well as a token, and a
// fingerprint of a path denies every later command that names it. A value with
// no public part is recorded whole, as before. A value with one is recorded as
// its remaining tokens: a random path segment (a webhook key) stays, and so does
// any other part that is not public by shape. The result never holds text
// outside the value, and nothing when the value is not eligible as a finding.
func DumpValueTokens(value string, cfg Config) []string {
	if !Eligible(value, ClassFinding, cfg) {
		return nil
	}
	toks, public := cutValue(value, ClassFinding, cfg)
	if !public {
		return []string{value}
	}
	return slices.DeleteFunc(toks, func(tok string) bool { return !strings.Contains(value, tok) })
}

// fieldTokens handles one white-space free part of a value and reports whether
// it is public by shape. A URL, a host or a path is read segment by segment: the
// host is public, a path segment is checked alone, so a random segment (a
// webhook key) stays recorded. Everything else keeps the plain rule of class.
func fieldTokens(field string, class Class, cfg Config) (toks []string, public bool) {
	plain := func() []string { return Tokens(field, class, cfg) }
	segs := func(path string) []string {
		var out []string
		for seg := range strings.SplitSeq(path, "/") {
			out = append(out, Tokens(seg, ClassCredentialFile, cfg)...)
		}
		return out
	}
	if scheme, rest, found := strings.Cut(field, "://"); found && slices.Contains(cfg.Values.Dotenv.URLSchemes, strings.ToLower(scheme)) {
		host, path, _ := strings.Cut(rest, "/")
		// User info, a query or a fragment can carry a secret.
		if strings.ContainsAny(rest, "@?#") || !hostShaped(host, cfg) {
			return plain(), false
		}
		return segs(path), true
	}
	switch {
	case hostShaped(field, cfg):
		return nil, true
	case pathShaped(field):
		return segs(field), true
	}
	return plain(), false
}

// hostShaped reports whether s is a DNS name with an optional port, none of whose
// labels is a token worth fingerprinting. A name needs a dot and an alphabetic
// last label, which a random token rarely has.
func hostShaped(s string, cfg Config) bool {
	name, port, hasPort := strings.Cut(s, ":")
	if hasPort && (port == "" || strings.Trim(port, "0123456789") != "") {
		return false
	}
	labels := strings.Split(name, ".")
	if len(labels) < 2 {
		return false
	}
	for _, l := range labels {
		if l == "" || strings.Trim(l, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-") != "" || Eligible(l, ClassCredentialFile, cfg) {
			return false
		}
	}
	last := labels[len(labels)-1]
	return len(last) >= 2 && strings.Trim(last, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ") == ""
}

// pathShaped reports whether s starts like a file path and holds only path
// characters. Base64 has "+" and "=", so a secret of that alphabet is not one.
func pathShaped(s string) bool {
	if !strings.HasPrefix(s, "/") && !strings.HasPrefix(s, "./") && !strings.HasPrefix(s, "../") && !strings.HasPrefix(s, "~/") {
		return false
	}
	return strings.Trim(s, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789._~/-") == ""
}

// stripExpansions replaces shell expansions by a space: "$(...)", "${...}",
// backticks and "$NAME" of an upper case name. A lower case or digit name stays,
// because a password hash such as "$2b$12$..." has the same shape. An expansion
// that is not closed stays too.
func stripExpansions(v string) string {
	if !strings.Contains(v, "$") && !strings.Contains(v, "`") {
		return v
	}
	var b strings.Builder
	for i := 0; i < len(v); {
		end := expansionEnd(v, i)
		if end > i {
			b.WriteByte(' ')
			i = end
			continue
		}
		b.WriteByte(v[i])
		i++
	}
	return b.String()
}

// expansionEnd returns the index after the expansion that starts at i, or i when
// none starts there.
func expansionEnd(v string, i int) int {
	switch {
	case strings.HasPrefix(v[i:], "$("):
		return closing(v, i+2, '(', ')')
	case strings.HasPrefix(v[i:], "${"):
		return closing(v, i+2, '{', '}')
	case v[i] == '`':
		if j := strings.IndexByte(v[i+1:], '`'); j >= 0 {
			return i + j + 2
		}
	case v[i] == '$':
		return variableEnd(v, i)
	}
	return i
}

// variableEnd returns the index after "$NAME" of an upper case name at i, or i.
func variableEnd(v string, i int) int {
	j := i + 1
	for j < len(v) && (v[j] == '_' || (v[j] >= 'A' && v[j] <= 'Z') || (j > i+1 && isDigit(v[j]))) {
		j++
	}
	// "$Gb..." is the tail of a password hash, not the variable "$G".
	if j > i+1 && (j == len(v) || !isLetter(v[j])) {
		return j
	}
	return i
}

func isLetter(c byte) bool { return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') }

// closing finds the bracket that closes an expansion opened before from, counting
// nested pairs. It returns the index after it, or from-2 when there is none.
func closing(v string, from int, open, shut byte) int {
	depth := 1
	for j := from; j < len(v); j++ {
		switch v[j] {
		case open:
			depth++
		case shut:
			if depth--; depth == 0 {
				return j + 1
			}
		}
	}
	return from - 2
}
