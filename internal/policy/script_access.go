//go:build !zaslon_bootstrap

package policy

// PathAccess is one file path that the code of an inline script names, and
// whether the script can write it.
type PathAccess struct {
	Path  string
	Write bool
}

// maxScriptPath is the longest path ScriptAccesses reports, the same cap the
// rules use for a path they judge.
const maxScriptPath = 4096

// ScriptAccesses lists the file paths that interpreter code names in calls
// that take a file (open, Path, readFileSync), as the rules see them. A path
// that the code builds at run time is not seen. A path the code can write is
// reported with Write set and again without it, so a caller that only wants
// the strongest access keeps the Write entry. The result is for display: it
// never feeds a verdict. Nil means the data could not be loaded. The tables
// are built on every call, which costs a regular expression and keeps the
// package free of global state.
func ScriptAccesses(code string) []PathAccess {
	d, err := newAccessData(generatedAccess())
	if err != nil {
		return nil
	}
	found := codeAccesses(code, d, maxScriptPath)
	out := make([]PathAccess, 0, len(found))
	for _, a := range found {
		out = append(out, PathAccess{Path: a.path, Write: a.write})
	}
	return out
}
