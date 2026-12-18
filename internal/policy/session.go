package policy

import (
	"fmt"
	"path"
	"slices"
	"strings"
)

// scratchPlaceholder stands for the scratchpad of the call's own session at the
// start of a path glob (paths_any, paths_none) and of a scope glob (applies_in,
// not_applies_in). It is replaced per call, because the scratchpad belongs to
// the session and no rule file can name it.
const scratchPlaceholder = "{session_scratchpad}"

// Session target classes. They sit next to the classes of [targetClassNames] and
// not in the severity order: an operand below a scratchpad keeps its ordinary
// class (a scratchpad usually lies in the temporary directory), and a rule can
// additionally ask whether the operand lies in the own or another session's
// scratchpad.
const (
	classSessionOwn   = "session_own"
	classSessionOther = "session_other"
)

func sessionClassNames() []string { return []string{classSessionOwn, classSessionOther} }

// scratchFolder is the name of the scratchpad folder inside the folder of a
// session. The host lays the scratchpad out as
// <temp>/claude-<uid>/<project>/<session id>/scratchpad.
const scratchFolder = "scratchpad"

// sessionPaths are the places of one call's session, in the forms a path can
// have: as written and with links resolved.
type sessionPaths struct {
	// own are the forms of the own scratchpad.
	own []string
	// folder are the forms of the own session folder, which holds the own
	// scratchpad and whatever else the session keeps next to it.
	folder []string
	// root are the forms of the directory that holds the folders of all sessions.
	root []string
}

// sessionFolderOf derives the session folder of a scratchpad path: the
// scratchpad itself or its parent when that is named like the session id, else
// the parent of a folder named scratchpad, else the scratchpad itself. The
// root is its parent. ok is false when the path is too short to have one.
func sessionFolderOf(scratch, session string) (folder, root string, ok bool) {
	folder = scratch
	switch {
	case path.Base(scratch) == session && session != "":
	case path.Base(path.Dir(scratch)) == session && session != "":
		folder = path.Dir(scratch)
	case path.Base(scratch) == scratchFolder:
		folder = path.Dir(scratch)
	}
	root = path.Dir(folder)
	return folder, root, root != "/" && root != "." && folder != "/"
}

// session returns the places of the call's session, nil when the host sent no
// usable scratchpad (an older host, or a value that is not an absolute path).
// Nil means unknown, and every question about it answers "no match".
func (e *pathEnv) session() *sessionPaths {
	if e.sessionDone {
		return e.sess
	}
	e.sessionDone = true
	raw := foldWindowsPath(e.scratchRaw)
	if raw == "" || !strings.HasPrefix(raw, "/") || len(raw) > e.maxPath || strings.ContainsAny(raw, "\x00\n\r") {
		return nil
	}
	own := path.Clean(raw)
	if own == "/" {
		return nil
	}
	folder, root, ok := sessionFolderOf(own, e.sessionID)
	s := &sessionPaths{own: e.forms(own)}
	if ok {
		s.folder, s.root = e.forms(folder), e.forms(root)
	}
	e.sess = s
	return s
}

// forms lists p and, when it differs, p with links resolved.
func (e *pathEnv) forms(p string) []string {
	out := []string{p}
	if r := e.resolve(p); r != "" && r != p {
		out = append(out, r)
	}
	return out
}

// placeWithin reports whether abs is one of the places or below one.
func placeWithin(abs string, places []string, fold bool) bool {
	for _, p := range places {
		if abs == p || under(abs, p) || fold && (strings.EqualFold(abs, p) || under(strings.ToLower(abs), strings.ToLower(p))) {
			return true
		}
	}
	return false
}

// sessionClasses returns the session classes of an operand, none for an
// operand whose value is not known or a call without a known scratchpad.
func (e *pathEnv) sessionClasses(op operand) []string {
	s := e.session()
	if s == nil {
		return nil
	}
	val := e.expandHome(op.val)
	if strings.ContainsAny(val, "$`") {
		return nil
	}
	var out []string
	for _, v := range e.variants(op.val) {
		if placeWithin(v, s.own, e.fold) && !slices.Contains(out, classSessionOwn) {
			out = append(out, classSessionOwn)
		}
		if len(s.root) > 0 && placeWithin(v, s.root, e.fold) && !placeWithin(v, s.folder, e.fold) && !slices.Contains(out, classSessionOther) {
			out = append(out, classSessionOther)
		}
	}
	return out
}

// resolveScratchPlaceholder replaces the placeholder at the start of a glob by
// the own scratchpad. ok is false when the glob has the placeholder and the
// scratchpad is unknown.
func (e *pathEnv) resolveScratchPlaceholder(glob string) (string, bool) {
	rest, has := strings.CutPrefix(glob, scratchPlaceholder)
	if !has {
		return glob, true
	}
	s := e.session()
	if s == nil {
		return "", false
	}
	return s.own[0] + rest, true
}

// checkScratchPlaceholder rejects a placeholder anywhere but at the very start
// of a glob, where it would mean something else than a directory.
func checkScratchPlaceholder(glob string) error {
	rest, _ := strings.CutPrefix(glob, scratchPlaceholder)
	if strings.Contains(rest, scratchPlaceholder) || strings.Contains(strings.TrimPrefix(rest, "/"), "{session_") {
		return fmt.Errorf("path glob %q: %s may only start the glob and must be followed by a slash or nothing", glob, scratchPlaceholder)
	}
	if strings.HasPrefix(glob, scratchPlaceholder) && rest != "" && rest[0] != '/' {
		return fmt.Errorf("path glob %q: %s may only start the glob and must be followed by a slash or nothing", glob, scratchPlaceholder)
	}
	return nil
}

// toolResultsRule is the catalogue id of saved tool output.
const toolResultsRule = "agent-tool-results"

// ownToolResults reports whether a read path lies in the saved tool output of
// the call's own session, ~/.claude/projects/<project>/<session id>/tool-results.
// The host saves large output there and tells the agent to read it, so asking
// for every such read is noise, while the output of another session stays a
// credential read. Every form of the path (as written and with links resolved)
// must lie there, so a link out of the folder or a ".." step cannot borrow the
// exception. An unknown session id, a glob or an unresolved expansion never
// match: the answer is the ask the catalogue gives.
func (e *pathEnv) ownToolResults(p string) bool {
	if !plainSessionID(e.sessionID) || e.home == "" || strings.ContainsAny(p, "*?[]{}$`") {
		return false
	}
	vs := e.variants(p)
	if len(vs) == 0 {
		return false
	}
	base := path.Join(e.home, ".claude", "projects")
	for _, v := range vs {
		if !e.inToolResults(v, base) {
			return false
		}
	}
	return true
}

// plainSessionID reports whether a session id is usable as one path segment.
func plainSessionID(id string) bool {
	return id != "" && id != "." && id != ".." && !strings.ContainsAny(id, "/\\*?[]{}$`\x00\n\r")
}

// inToolResults reports whether the clean absolute path v is the own
// tool-results folder or below it, under the projects directory base.
func (e *pathEnv) inToolResults(v, base string) bool {
	if len(v) <= len(base) || !e.sameName(v[:len(base)+1], base+"/") {
		return false
	}
	seg := strings.SplitN(v[len(base)+1:], "/", 4)
	return len(seg) >= 3 && seg[0] != "" && e.sameName(seg[1], e.sessionID) && e.sameName(seg[2], "tool-results")
}

// sameName compares two path segments, case-insensitively on a case-folding
// file system.
func (e *pathEnv) sameName(a, b string) bool {
	if e.fold {
		return strings.EqualFold(a, b)
	}
	return a == b
}
