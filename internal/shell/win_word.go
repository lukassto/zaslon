package shell

import (
	"strings"
)

// bashWord builds one word of the shell line that a Windows command string is
// read as. Literal text is quoted, so nothing in it expands; variables and
// command substitutions stay live, so the analysis sees them as values that
// are not known; wildcards stay unquoted, because cmdlets and cmd built-ins
// expand them themselves.
//
// Backslashes become slashes. In PowerShell and cmd.exe a backslash is never
// an escape, it separates path segments, and the path rules read slashes: a
// "..\.." would otherwise be one odd file name in the working directory.
type bashWord struct {
	sb strings.Builder
	// raw is the literal text as written, kept while the word is static.
	raw    strings.Builder
	static bool
	parts  int
}

func newBashWord() *bashWord { return &bashWord{static: true} }

// safeBare are the characters a literal may have to stay unquoted. Quoting
// every word would make each command word look quoted, which some rules
// read as an attempt to hide a command name.
func safeBare(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		ok := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte("_./:@%+,-", c) >= 0
		if !ok {
			return false
		}
	}
	return s != ""
}

// quoteLit returns s as a single-quoted shell word, or bare when that is safe.
func quoteLit(s string) string {
	if safeBare(s) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// literal appends text that does not expand.
func (w *bashWord) literal(s string) {
	if s == "" {
		return
	}
	w.raw.WriteString(s)
	w.sb.WriteString(quoteLit(strings.ReplaceAll(s, `\`, "/")))
	w.parts++
}

// glob appends wildcard characters that the program expands.
func (w *bashWord) glob(c byte) {
	w.raw.WriteByte(c)
	w.sb.WriteByte(c)
	w.parts++
}

// tilde appends a home directory prefix.
func (w *bashWord) tilde() {
	w.raw.WriteByte('~')
	w.sb.WriteByte('~')
	w.parts++
}

// variable appends the value of a shell variable.
func (w *bashWord) variable(name string) {
	w.static = false
	w.sb.WriteString(`"${` + name + `}"`)
	w.parts++
}

// substitution appends the output of shell text.
func (w *bashWord) substitution(text string) {
	w.static = false
	w.sb.WriteString(`"$(` + text + "\n" + `)"`)
	w.parts++
}

// String returns the word, or an empty quoted word when nothing was written.
func (w *bashWord) String() string {
	if w.parts == 0 {
		return "''"
	}
	return w.sb.String()
}

// envVar appends a Windows environment variable: a known one as the shell
// variable that names the same place, any other as a shell variable whose
// value is not known.
func (t *winTables) envVar(w *bashWord, name string) {
	if v, ok := t.vars[strings.ToLower(name)]; ok {
		w.variable(v.Var)
		w.literal(v.Suffix)
		return
	}
	if validName(name) {
		w.variable(name)
		return
	}
	w.variable("WINDOWS_VAR")
}

// psVariable appends a PowerShell variable, see psVarRef.
func (t *winTables) psVariable(w *bashWord, name string) {
	if env, ok := psEnvName(name); ok {
		t.envVar(w, env)
		return
	}
	ref, constant := t.psVarRef(name)
	if constant {
		w.literal("$" + name)
		return
	}
	w.variable(ref)
}

// psEnvName returns the variable name of $env:NAME.
func psEnvName(name string) (string, bool) {
	scope, rest, scoped := strings.Cut(name, ":")
	return rest, scoped && strings.EqualFold(scope, "env")
}

// psVarRef returns the shell variable a PowerShell variable is read as.
// Scope prefixes ($script:x) are dropped, a few automatic variables mean what
// a shell variable means, and every other variable gets a name of its own, so
// it never takes the value of a shell variable with the same name. constant
// is set for $true, $false and $null.
func (t *winTables) psVarRef(name string) (ref string, constant bool) {
	if _, rest, scoped := strings.Cut(name, ":"); scoped {
		name = rest
	}
	low := strings.ToLower(name)
	if t.psConsts[low] {
		return "", true
	}
	if v, ok := t.psAutomatic[low]; ok {
		return v, false
	}
	return psSafeName(low), false
}

// psSafeName returns a shell variable name for a PowerShell variable: the
// prefix PS_ and the name with every other character replaced.
func psSafeName(low string) string {
	var sb strings.Builder
	sb.WriteString("PS_")
	for _, r := range low {
		if r < 128 && (r == '_' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9') {
			sb.WriteRune(r)
			continue
		}
		sb.WriteByte('_')
	}
	return sb.String()
}

// commandWord returns the shell text of a command name. The shell keywords
// below only parse inside their compound command, so a Windows command of
// that name is quoted to stay a plain command name.
func commandWord(s string) string {
	switch s {
	case "if", "then", "else", "elif", "fi", "do", "done", "case", "esac",
		"while", "until", "for", "select", "function", "coproc", "in":
		return "'" + s + "'"
	}
	return s
}
