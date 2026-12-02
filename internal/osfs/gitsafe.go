package osfs

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// ErrUnsafeRepo means the repository configures a program that a read-only
// git command could start, so the measurement is refused.
var ErrUnsafeRepo = errors.New("osfs: repository configures a program git could run")

// maxConfigBytes bounds how much of a configuration or attributes file is
// read. A larger file is refused, because it cannot be vetted.
const maxConfigBytes = 1 << 20

// gitDirArg returns the value of a --git-dir=X argument.
func gitDirArg(args []string) string {
	for _, a := range args {
		if v, ok := strings.CutPrefix(a, "--git-dir="); ok {
			return v
		}
	}
	return ""
}

// checkRepo refuses a repository whose configuration or attributes could make
// a read-only git command run a program: a filter driver, an external diff,
// a file system monitor, an ssh command or an askpass program. The files are
// read as plain text, so the check itself starts nothing. Anything it cannot
// read or bound is refused.
func checkRepo(dir string, args []string) error {
	gitDir, workDir := findGitDir(dir)
	if g := gitDirArg(args); g != "" {
		gitDir = g
		if !filepath.IsAbs(gitDir) {
			gitDir = filepath.Join(dir, gitDir)
		}
	}
	if gitDir == "" {
		return nil // not a repository, git itself will fail
	}
	common := gitDir
	if b, err := readBounded(filepath.Join(gitDir, "commondir")); err == nil {
		common = strings.TrimSpace(string(b))
		if !filepath.IsAbs(common) {
			common = filepath.Join(gitDir, common)
		}
	}
	for _, f := range []string{
		filepath.Join(common, "config"), filepath.Join(gitDir, "config.worktree"),
		filepath.Join(common, "info", "attributes"),
	} {
		if err := checkConfigFile(f, true); err != nil {
			return err
		}
	}
	return checkAttributes(dir, workDir)
}

// findGitDir walks up from dir to the first .git entry and follows a
// "gitdir:" file. It returns the git dir and the directory that holds it.
func findGitDir(dir string) (gitDir, top string) {
	for d := filepath.Clean(dir); ; d = filepath.Dir(d) {
		m := filepath.Join(d, ".git")
		if fi, err := os.Lstat(m); err == nil {
			if fi.IsDir() {
				return m, d
			}
			b, rerr := readBounded(m)
			if rerr != nil {
				return m, d // unreadable marker: the config reads below fail closed
			}
			t := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(string(b)), "gitdir:"))
			if !filepath.IsAbs(t) {
				t = filepath.Join(d, t)
			}
			return t, d
		}
		if p := filepath.Dir(d); p == d {
			return "", ""
		}
	}
}

// readBounded reads a whole file or fails when it is larger than the bound.
func readBounded(name string) ([]byte, error) {
	f, err := os.Open(name) //nolint:gosec // G304: the path is a repository file named by git's own layout
	if err != nil {
		return nil, err //nolint:wrapcheck // the caller tests for not-exist
	}
	defer func() { _ = f.Close() }()
	b, err := io.ReadAll(io.LimitReader(f, maxConfigBytes+1))
	if err != nil {
		return nil, err //nolint:wrapcheck // the caller only needs to know it failed
	}
	if len(b) > maxConfigBytes {
		return nil, ErrUnsafeRepo
	}
	return b, nil
}

// checkConfigFile scans one configuration file. A missing file is fine.
func checkConfigFile(name string, config bool) error {
	b, err := readBounded(name)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return ErrUnsafeRepo
	}
	if !config {
		return nil
	}
	if unsafeConfig(string(b)) {
		return ErrUnsafeRepo
	}
	return nil
}

// unsafeConfig reports whether a git configuration text defines a section or
// key that names a program: any filter or include section, diff.external and
// diff.textconv, and core.fsmonitor, sshCommand, askPass, hooksPath, pager and
// editor. Sections are "[name]", "[name \"sub\"]" and the old "[name.sub]";
// a key may follow the header on the same line.
func unsafeConfig(text string) bool {
	section := ""
	for line := range strings.SplitSeq(text, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			end := strings.IndexByte(line, ']')
			if end < 0 {
				return true // malformed header: refuse
			}
			section = sectionName(line[1:end])
			if hit(section, "") {
				return true
			}
			line = strings.TrimSpace(line[end+1:])
		}
		if keyHit(section, line) {
			return true
		}
	}
	return false
}

// keyHit checks the key at the start of a "key = value" line.
func keyHit(section, line string) bool {
	if line == "" || line[0] == '#' || line[0] == ';' {
		return false
	}
	key := line
	if i := strings.IndexAny(key, "= \t"); i >= 0 {
		key = key[:i]
	}
	return hit(section, strings.ToLower(key))
}

func sectionName(header string) string {
	name := header
	if i := strings.IndexAny(name, " \t.\""); i >= 0 {
		name = name[:i]
	}
	return strings.ToLower(name)
}

// hit reports whether section/key names a program. With an empty key it asks
// about the whole section.
func hit(section, key string) bool {
	switch section {
	case "filter", "include", "includeif":
		return true
	case "diff":
		return key == "external" || key == "textconv"
	case "core":
		switch key {
		case "fsmonitor", "sshcommand", "askpass", "hookspath", "pager", "editor":
			return true
		}
	}
	return false
}

// checkAttributes scans the .gitattributes files from dir up to the top of
// the work tree for a filter attribute, which needs a driver to do harm but
// is refused anyway so a later config change cannot slip through.
func checkAttributes(dir, top string) error {
	if top == "" {
		return nil
	}
	for d := filepath.Clean(dir); ; d = filepath.Dir(d) {
		b, err := readBounded(filepath.Join(d, ".gitattributes"))
		switch {
		case errors.Is(err, os.ErrNotExist):
		case err != nil:
			return ErrUnsafeRepo
		case strings.Contains(strings.ToLower(string(b)), "filter="):
			return ErrUnsafeRepo
		}
		if d == top || filepath.Dir(d) == d {
			return nil
		}
	}
}
