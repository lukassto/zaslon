package provenance

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"

	"github.com/lukassto/zaslon/internal/taint"
)

// formatVersion is the version of the on-disk layout, owned by the code.
const formatVersion = 1

// errCorrupt marks a state file that cannot be trusted.
var errCorrupt = errors.New("provenance state is corrupt")

type entry struct {
	Kind Kind   `json:"k"`
	FP   string `json:"f"`
	Seq  int    `json:"n"`
	Tool string `json:"t"`
}

type file struct {
	Version int      `json:"v"`
	Key     string   `json:"key"`
	Seq     int      `json:"seq"`
	Entries []entry  `json:"entries"`
	User    []string `json:"user"`
	// Tokens are keyed fingerprints of the words of the user's prompts. A
	// version that does not know the field ignores it and keeps today's strictness.
	Tokens []string `json:"tokens,omitempty"`
	// Fetched has one fingerprint per fetch of an origin, repeated per fetch.
	// A version that does not know the field ignores it and applies no stance.
	Fetched []string `json:"fetched,omitempty"`
}

// Deps is the outside world of a [Store]. It reuses the ports of the taint
// store: the state lives in the same directory, behind the same lock.
type Deps struct {
	taint.Deps
	// Rand supplies the bytes of the per-session key.
	Rand io.Reader
}

// Store keeps the fingerprints of one state directory.
type Store struct {
	dir  string
	cfg  Config
	tcfg taint.Config
	deps Deps
}

// NewStore returns a store for the state directory dir, which the taint store
// has already checked.
func NewStore(dir string, cfg Config, tcfg taint.Config, deps Deps) *Store {
	return &Store{dir: filepath.Clean(dir), cfg: cfg, tcfg: tcfg, deps: deps}
}

func (s *Store) path(session string) string {
	return filepath.Join(s.dir, taint.SessionID(session)+s.cfg.Files.Suffix)
}

func (s *Store) fingerprint(key []byte, k Kind, text string) string {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(k))
	m.Write([]byte{0})
	m.Write([]byte(text))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil)[:s.cfg.Limits.FingerprintLen])
}

// load reads a session file. A missing file is an empty state.
func (s *Store) load(session string) (file, []byte, error) {
	data, err := s.deps.FS.ReadLimited(s.path(session), s.cfg.Limits.MaxFile)
	if errors.Is(err, fs.ErrNotExist) {
		return file{Version: formatVersion}, nil, nil
	}
	if err != nil {
		return file{}, nil, fmt.Errorf("provenance: read: %w", err)
	}
	if int64(len(data)) > s.cfg.Limits.MaxFile {
		return file{}, nil, fmt.Errorf("%w: too large", errCorrupt)
	}
	var f file
	if err := json.Unmarshal(data, &f); err != nil || f.Version != formatVersion {
		return file{}, nil, fmt.Errorf("%w: bad content", errCorrupt)
	}
	key, err := base64.RawURLEncoding.DecodeString(f.Key)
	if err != nil || len(key) != s.cfg.Limits.KeyLen {
		return file{}, nil, fmt.Errorf("%w: bad key", errCorrupt)
	}
	return f, key, nil
}

// update runs fn on the state under the lock and stores the result.
func (s *Store) update(session string, fn func(f *file, key []byte)) error {
	unlock, err := s.deps.Locker.Lock(filepath.Join(s.dir, s.cfg.Files.LockName))
	if err != nil {
		return fmt.Errorf("provenance: lock: %w", err)
	}
	defer unlock()
	f, key, err := s.load(session)
	if errors.Is(err, errCorrupt) {
		f, key, err = file{Version: formatVersion}, nil, nil // a damaged file is replaced, its values are lost
	}
	if err != nil {
		return err
	}
	if key == nil {
		key = make([]byte, s.cfg.Limits.KeyLen)
		if _, err := io.ReadFull(s.deps.Rand, key); err != nil {
			return fmt.Errorf("provenance: key: %w", err)
		}
		f.Key = base64.RawURLEncoding.EncodeToString(key)
	}
	fn(&f, key)
	data, err := json.Marshal(f)
	if err != nil {
		return fmt.Errorf("provenance: encode: %w", err)
	}
	if err := s.deps.FS.ReplaceFile(s.dir, s.cfg.Files.TmpPrefix, s.path(session), data); err != nil {
		return fmt.Errorf("provenance: write: %w", err)
	}
	return nil
}

// Record remembers the values of one untrusted output. Values whose
// fingerprint is already stored keep their first origin.
func (s *Store) Record(session string, o Origin, vals []Value) error {
	if len(vals) == 0 {
		return nil
	}
	return s.update(session, func(f *file, key []byte) {
		f.Seq++
		tool := truncate(o.Tool, s.cfg.Limits.MaxTool)
		for _, v := range vals {
			fp := s.fingerprint(key, v.Kind, v.Text)
			if !slices.ContainsFunc(f.Entries, func(e entry) bool { return e.FP == fp && e.Kind == v.Kind }) {
				f.Entries = append(f.Entries, entry{Kind: v.Kind, FP: fp, Seq: f.Seq, Tool: tool})
			}
		}
		if over := len(f.Entries) - s.cfg.Limits.MaxEntries; over > 0 {
			f.Entries = slices.Clone(f.Entries[over:])
		}
	})
}

// NoteUser remembers values the user wrote, so that they are not new.
func (s *Store) NoteUser(session string, vals []Value) error {
	if len(vals) == 0 {
		return nil
	}
	return s.update(session, func(f *file, key []byte) {
		for _, v := range vals {
			fp := string(v.Kind) + ":" + s.fingerprint(key, v.Kind, v.Text)
			if !slices.Contains(f.User, fp) {
				f.User = append(f.User, fp)
			}
		}
		if over := len(f.User) - s.cfg.Limits.MaxUser; over > 0 {
			f.User = slices.Clone(f.User[over:])
		}
	})
}

// NoteTokens remembers the words of a prompt the user wrote. The caller must
// only pass text that the host reported as typed by the human: nothing the
// agent writes may reach this record.
func (s *Store) NoteTokens(session string, words []string) error {
	if len(words) == 0 {
		return nil
	}
	return s.update(session, func(f *file, key []byte) {
		for _, w := range words {
			fp := s.fingerprint(key, kindToken, w)
			if !slices.Contains(f.Tokens, fp) {
				f.Tokens = append(f.Tokens, fp)
			}
		}
		if over := len(f.Tokens) - s.cfg.Limits.MaxTokens; over > 0 {
			f.Tokens = slices.Clone(f.Tokens[over:])
		}
	})
}

// typed reports whether the user wrote every significant word of a package
// name or command. A value without such words is never typed.
func (s *Store) typed(f file, key []byte, v Value) bool {
	shortest := s.cfg.Tokens.Min
	switch v.Kind {
	case KindPackage:
	case KindCommand:
		shortest = s.cfg.Tokens.CommandMin
	case KindURL, KindHost, KindIP, KindEmail, KindPath, kindToken:
		return false
	}
	n := 0
	for _, w := range words(v.Text, s.cfg.Tokens.Separators, shortest) {
		if v.Kind == KindCommand && (strings.HasPrefix(w, "-") || slices.Contains(s.cfg.Tokens.GenericWords, w)) {
			continue
		}
		n++
		if !slices.Contains(f.Tokens, s.fingerprint(key, kindToken, w)) {
			return false
		}
	}
	return n > 0
}

// NoteFetched counts one fetch of an origin. A session that has no state yet
// has no search result to match, so it gets no file from this: a fetch alone
// must not create state.
func (s *Store) NoteFetched(session, origin string) error {
	if _, err := s.deps.FS.ReadLimited(s.path(session), 1); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return s.update(session, func(f *file, key []byte) {
		f.Fetched = append(f.Fetched, s.fingerprint(key, KindURL, origin))
		if over := len(f.Fetched) - s.cfg.Limits.MaxUser; over > 0 {
			f.Fetched = slices.Clone(f.Fetched[over:])
		}
	})
}

// Fetched returns how often an origin was fetched in the session.
func (s *Store) Fetched(session, origin string) (int, error) {
	f, key, err := s.load(session)
	if err != nil || key == nil {
		return 0, err
	}
	fp := s.fingerprint(key, KindURL, origin)
	n := 0
	for _, e := range f.Fetched {
		if e == fp {
			n++
		}
	}
	return n, nil
}

// Match returns the values of vals that were recorded from untrusted output and
// that the user did not write. A missing state matches nothing, a damaged one
// is an error, which the caller must treat as a match.
func (s *Store) Match(session string, vals []Value) ([]Hit, error) {
	if len(vals) == 0 {
		return nil, nil
	}
	f, key, err := s.load(session)
	if err != nil || key == nil {
		return nil, err
	}
	var hits []Hit
	for _, v := range vals {
		fp := s.fingerprint(key, v.Kind, v.Text)
		if slices.Contains(f.User, string(v.Kind)+":"+fp) {
			continue
		}
		if s.typed(f, key, v) {
			continue
		}
		for _, e := range f.Entries {
			if e.FP == fp && e.Kind == v.Kind {
				hits = append(hits, Hit{Kind: v.Kind, Tool: e.Tool, Seq: e.Seq, ID: fp[:min(8, len(fp))], val: v})
				break
			}
		}
	}
	return hits, nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
