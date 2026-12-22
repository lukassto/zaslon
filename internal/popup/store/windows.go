package store

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// File names of the time permissions.
const (
	WindowsFile = "windows.json"
	lockFile    = "windows.lock"
)

const (
	schemaVersion = 2
	legacyVersion = 1
	maxText       = 4096
	maxWindows    = 1000
	secPerMinute  = 60
	// lockWait is how long a write waits for the state lock before it gives up.
	lockWait = 5 * time.Second
	lockPoll = 20 * time.Millisecond
	// Any is stored in tool and shape of a project window: it covers every tool.
	Any = "*"
	// KindShape is a time permission for one kind of request.
	KindShape = "shape"
	// KindProject is a time permission for everything in a project.
	KindProject = "project"
)

// ErrLockBusy says another process kept the state lock for the whole wait.
var ErrLockBusy = errors.New("state lock is held by another process")

var idPattern = regexp.MustCompile(`^[0-9a-f]{8}$`)

// Window is one time permission: one tool and request shape in one project,
// or every request of a project.
type Window struct {
	ID      string  `json:"id"`
	Project string  `json:"project"`
	Tool    string  `json:"tool"`
	Shape   string  `json:"shape"`
	Created float64 `json:"created"`
	Expires float64 `json:"expires"`
	Kind    string  `json:"kind,omitempty"`
}

// MinutesLeft is the remaining time rounded up to whole minutes.
func (w Window) MinutesLeft(now float64) int {
	return int(math.Ceil(math.Max(0, w.Expires-now) / secPerMinute))
}

func (w Window) kind() string {
	if w.Kind == "" {
		return KindShape
	}
	return w.Kind
}

func (w Window) valid() bool {
	if !idPattern.MatchString(w.ID) || len(w.Project) > maxText || len(w.Tool) > maxText || len(w.Shape) > maxText {
		return false
	}
	switch w.kind() {
	case KindShape:
		return true
	case KindProject:
		return w.Tool == Any && w.Shape == Any
	}
	return false
}

type windowFile struct {
	Version int      `json:"version"`
	Windows []Window `json:"windows"`
}

// Windows is the persistent set of time permissions.
type Windows struct {
	dir     string
	clock   Clock
	maxSecs float64
	warn    func(reason string)
	// lockWait bounds the wait for the state lock; zero means the default.
	lockWait time.Duration
}

// NewWindows opens the store. maxMinutes bounds every window; warn gets the
// reason when the state file has to be ignored.
func NewWindows(dir string, clock Clock, maxMinutes int, warn func(string)) Windows {
	return Windows{dir: dir, clock: clock, maxSecs: float64(maxMinutes * secPerMinute), warn: warn}
}

// Path is the state file.
func (s Windows) Path() string { return filepath.Join(s.dir, WindowsFile) }

// List returns the active windows. Reads never take the lock: writes replace the file atomically.
func (s Windows) List() []Window { return s.read() }

// Find returns the shape window for (project, tool, shape).
func (s Windows) Find(project, tool, shape string) (Window, bool) {
	for _, w := range s.read() {
		if w.kind() == KindShape && w.Project == project && w.Tool == tool && w.Shape == shape {
			return w, true
		}
	}
	return Window{}, false
}

// FindProject returns the project window that covers project: the window of
// project itself, else the window of a folder above it. A repository nested in
// an allowed folder (a sub-repository, a worktree) is part of what the person
// allowed, so it must not ask again. The filesystem root and home never cover
// anything below them: a window there would allow every project on the Mac.
func (s Windows) FindProject(project, home string) (Window, bool) {
	var above Window
	found := false
	for _, w := range s.read() {
		if w.kind() != KindProject {
			continue
		}
		if w.Project == project {
			return w, true
		}
		if !found && covers(w.Project, project, home) {
			above, found = w, true
		}
	}
	return above, found
}

// covers reports whether dir is a folder above project that may stand for it.
func covers(dir, project, home string) bool {
	clean := filepath.Clean(dir)
	if clean == string(filepath.Separator) || clean == "." || (home != "" && clean == filepath.Clean(home)) {
		return false
	}
	return strings.HasPrefix(project, clean+string(filepath.Separator))
}

// ForProject returns every active window of a project.
func (s Windows) ForProject(project string) []Window {
	var out []Window
	for _, w := range s.read() {
		if w.Project == project {
			out = append(out, w)
		}
	}
	return out
}

// Add creates or replaces a shape window, capped at the configured maximum.
func (s Windows) Add(project, tool, shape string, minutes int) error {
	return s.store(project, tool, shape, KindShape, minutes)
}

// AddProject creates or replaces the project window, capped like Add.
func (s Windows) AddProject(project string, minutes int) error {
	return s.store(project, Any, Any, KindProject, minutes)
}

func newID() (string, error) {
	b := make([]byte, 4)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("random id: %w", err)
	}
	return hex.EncodeToString(b), nil
}

func (s Windows) store(project, tool, shape, kind string, minutes int) error {
	id, err := newID()
	if err != nil {
		return err
	}
	now := s.clock()
	w := Window{ID: id, Project: project, Tool: tool, Shape: shape, Created: now, Expires: now + math.Min(float64(minutes*secPerMinute), s.maxSecs), Kind: kind}
	return s.locked(func() error {
		kept := []Window{}
		for _, o := range s.read() {
			if o.kind() != kind || o.Project != project || o.Tool != tool || o.Shape != shape {
				kept = append(kept, o)
			}
		}
		return s.write(append(kept, w))
	})
}

// Revoke ends one window and says whether it existed.
func (s Windows) Revoke(id string) (found bool, err error) {
	err = s.locked(func() error {
		cur := s.read()
		rest := make([]Window, 0, len(cur))
		for _, w := range cur {
			if w.ID != id {
				rest = append(rest, w)
			}
		}
		found = len(rest) != len(cur)
		if !found {
			return nil
		}
		return s.write(rest)
	})
	return found, err
}

// RevokeAll ends every window and returns how many there were.
func (s Windows) RevokeAll() (count int, err error) {
	err = s.locked(func() error {
		count = len(s.read())
		return s.write(nil)
	})
	return count, err
}

func (s Windows) locked(fn func() error) error { return s.lockedBy(lockFile, fn) }

// lockedBy runs fn while holding the named lock file of the state directory.
func (s Windows) lockedBy(name string, fn func() error) error {
	if err := EnsureDir(s.dir); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(s.dir, name), os.O_CREATE|os.O_RDWR, FileMode) //nolint:gosec // fixed lock file names in the private state directory
	if err != nil {
		return fmt.Errorf("lock file: %w", err)
	}
	defer f.Close()
	if err := lockExclusive(f, s.lockTimeout()); err != nil {
		return fmt.Errorf("lock: %w", err)
	}
	return fn()
}

func (s Windows) lockTimeout() time.Duration {
	if s.lockWait > 0 {
		return s.lockWait
	}
	return lockWait
}

func (s Windows) write(ws []Window) error {
	now, live := s.clock(), []Window{}
	for _, w := range ws {
		if w.Expires > now {
			if w.Kind == "" {
				w.Kind = KindShape
			}
			live = append(live, w)
		}
	}
	return WriteJSON(s.dir, WindowsFile, windowFile{Version: schemaVersion, Windows: live})
}

// problem says why the state file must be ignored, or "" when it is acceptable.
func (s Windows) problem(info os.FileInfo) string {
	dir, err := os.Lstat(s.dir)
	switch {
	case err != nil:
		return err.Error()
	case !Safe(info):
		return "not a regular file owned by the current user, or its permissions are wider than 0600"
	case dir.Mode().Perm()&GroupOther != 0:
		return "directory permissions are wider than 0700"
	}
	return ""
}

func (s Windows) read() []Window {
	info, err := os.Lstat(s.Path())
	if err != nil {
		return nil
	}
	if p := s.problem(info); p != "" {
		return s.reject(p)
	}
	raw, err := os.ReadFile(s.Path())
	if err != nil {
		return s.reject("read error")
	}
	var f windowFile
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil || !f.valid() {
		return s.reject("invalid content")
	}
	now, out := s.clock(), []Window{}
	for _, w := range f.Windows {
		if now < w.Expires && w.Expires <= now+s.maxSecs {
			out = append(out, w)
		}
	}
	return out
}

func (f windowFile) valid() bool {
	if (f.Version != schemaVersion && f.Version != legacyVersion) || len(f.Windows) > maxWindows {
		return false
	}
	for _, w := range f.Windows {
		if !w.valid() || (f.Version == legacyVersion && w.kind() != KindShape) {
			return false
		}
	}
	return true
}

func (s Windows) reject(reason string) []Window {
	if s.warn != nil {
		s.warn(reason)
	}
	return nil
}
