package hosts

import (
	"path"
	"strings"
)

// SessionRoot is the folder the Claude Code session runs in, which is the folder of its window.
// It is the folder the host names in its variable when that is a folder on the disk. Without it,
// it is the folder above the call's cwd whose transcript slug is the folder name of the
// transcript, which is checked against the disk too. The cwd of a single call is not the session
// folder (a call may run in a worktree or a scratch folder), so it is never returned itself
// unless the transcript names it. "" means unknown.
func SessionRoot(fromEnv, cwd, transcript string, isDir func(string) bool) string {
	if dir, ok := Cwd(fromEnv); ok && isDir(dir) {
		return dir
	}
	slug := transcriptSlug(transcript)
	dir, ok := Cwd(cwd)
	for ok && slug != "" {
		if Slug(dir) == slug && isDir(dir) {
			return dir
		}
		parent := path.Dir(dir)
		if parent == dir {
			break
		}
		dir, ok = Cwd(parent)
	}
	return ""
}

// Slug is the folder name Claude Code gives a project: every character that is not a letter or
// a digit becomes a hyphen.
func Slug(dir string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			return r
		}
		return '-'
	}, dir)
}

// transcriptSlug is the project folder name in ".../projects/<slug>/<session>.jsonl".
func transcriptSlug(transcript string) string {
	dir := path.Dir(transcript)
	if !strings.HasPrefix(transcript, "/") || path.Base(path.Dir(dir)) != "projects" {
		return ""
	}
	return path.Base(dir)
}
