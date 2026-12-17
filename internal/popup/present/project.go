package present

import (
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

const (
	maxParents    = 64
	maxBranchChar = 60
	branchPrefix  = "ref: refs/heads/"
	gitdirPrefix  = "gitdir:"
)

// FindProjectRoot returns the git root above cwd (no subprocess), else cwd
// itself. An empty cwd gives an empty string: the project is unknown.
func FindProjectRoot(cwd string) string {
	if cwd == "" {
		return ""
	}
	start := filepath.Clean(cwd)
	cur := start
	for i := 0; i <= maxParents; i++ {
		if _, err := os.Stat(filepath.Join(cur, ".git")); err == nil {
			return cur
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		cur = parent
	}
	return start
}

// ProjectName is the last folder of the root, or the root itself.
func ProjectName(root string) string {
	if base := filepath.Base(root); base != "." {
		return base
	}
	return root
}

// DisplayPath shortens a folder path: home becomes the marker, a very long
// path loses its middle.
func DisplayPath(path, home, homeMarker string, maxChars int, cutMarker string) string {
	shown := path
	if home != "" && home != "/" && (path == home || strings.HasPrefix(path, home+"/")) {
		shown = homeMarker + path[len(home):]
	}
	r := []rune(shown)
	if len(r) <= maxChars {
		return shown
	}
	room := max(maxChars-utf8.RuneCountInString(cutMarker), 2)
	head := room / 3
	return string(r[:head]) + cutMarker + string(r[len(r)-(room-head):])
}

// GitBranch returns the current branch of the checkout at root, read from
// .git/HEAD. It follows a .git file (worktrees). A detached head, a missing
// file or anything odd gives "".
func GitBranch(root string) string {
	if root == "" {
		return ""
	}
	git := filepath.Join(root, ".git")
	if info, err := os.Stat(git); err == nil && !info.IsDir() {
		raw, rerr := os.ReadFile(git) //nolint:gosec // reads the .git file of the project the request names
		if rerr != nil {
			return ""
		}
		first, _, _ := strings.Cut(string(raw), "\n")
		if !strings.HasPrefix(first, gitdirPrefix) {
			return ""
		}
		git = filepath.Join(root, strings.TrimSpace(strings.TrimPrefix(first, gitdirPrefix)))
	}
	raw, err := os.ReadFile(filepath.Join(git, "HEAD")) //nolint:gosec // the HEAD file of the project the request names
	if err != nil {
		return ""
	}
	head := strings.TrimSpace(string(raw))
	if !strings.HasPrefix(head, branchPrefix) {
		return ""
	}
	name := []rune(strings.TrimPrefix(head, branchPrefix))
	return string(name[:min(maxBranchChar, len(name))])
}
