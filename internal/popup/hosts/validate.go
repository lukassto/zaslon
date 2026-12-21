package hosts

import (
	"path"
	"regexp"
	"strings"
	"unicode/utf8"
)

const (
	maxCwdBytes = 4096
	rootPath    = "/"
)

var (
	sessionPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,63}$`)
	uuidPattern    = regexp.MustCompile(`^[0-9A-Fa-f]{8}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{12}$`)
	panePattern    = regexp.MustCompile(`^[0-9]{1,9}$`)
	// ITERM_SESSION_ID is "w0t0p0:" and the unique id of the session, a UUID.
	itermPattern = regexp.MustCompile(`^(?:w[0-9]{1,4}t[0-9]{1,4}p[0-9]{1,4}:)?([0-9A-Fa-f]{8}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{12})$`)
)

// SessionID returns id when it is a plausible Claude Code session id: letters,
// digits and hyphens, at most 64 characters.
func SessionID(id string) (string, bool) {
	return id, sessionPattern.MatchString(id)
}

// SessionUUID returns id when it is a UUID, the form of a Claude Code session id and the only one the
// VS Code extension opens by link. It is the raw id of the hook input, never a key derived from it.
func SessionUUID(id string) (string, bool) {
	return id, uuidPattern.MatchString(id)
}

// PaneID returns id when it is a pane number.
func PaneID(id string) (string, bool) {
	return id, panePattern.MatchString(id)
}

// ItermGUID returns the unique id inside an ITERM_SESSION_ID value.
func ItermGUID(value string) (string, bool) {
	m := itermPattern.FindStringSubmatch(value)
	if m == nil {
		return "", false
	}
	return m[1], true
}

// Cwd returns the cleaned working directory when it is an absolute path of
// printable characters that is not the root. A newline, a control character, a
// NUL or invalid UTF-8 anywhere rejects it. The popup runs on macOS only, so the
// directory is a slash path on every build: path, not filepath, keeps the check
// the same when the tests run on Windows.
func Cwd(dir string) (string, bool) {
	if dir == "" || len(dir) > maxCwdBytes || !utf8.ValidString(dir) || !strings.HasPrefix(dir, rootPath) {
		return "", false
	}
	if strings.ContainsFunc(dir, func(r rune) bool { return r < ' ' || r == 0x7f || (r >= 0x80 && r < 0xa0) }) {
		return "", false
	}
	clean := path.Clean(dir)
	if clean == rootPath {
		return "", false
	}
	return clean, true
}
