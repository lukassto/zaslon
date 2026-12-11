package mcp

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"time"
)

// trustFormat is the version of the trust file.
const trustFormat = 1

const trustFileMode = 0o600

// Record states. A suspended record stays in the file for the audit until a
// person trusts the server again or prunes it.
const (
	StateActive    = "active"
	StateSuspended = "suspended"
	StateExpired   = "expired"
	StateRevoked   = "revoked"
)

// Who changed a record, as written to the audit log.
const (
	ActorTTY  = "tty"
	ActorHook = "hook"
)

// Audit action codes of a trust change. They are the rule field of an
// "mcp-trust" audit entry.
const (
	ActionGrant      = "mcp.trust.grant"
	ActionExtend     = "mcp.trust.extend"
	ActionRevoke     = "mcp.trust.revoke"
	ActionSuspend    = "mcp.trust.suspend"
	ActionExpire     = "mcp.trust.expire"
	ActionPinLearned = "mcp.trust.pin-learned"
)

// IdentityKindConfig is the only identity kind: the definition was found in a
// host config file. Servers that the host gets from a plugin or a connector
// have no such definition and are never trusted.
const IdentityKindConfig = "config"

// TrustIdentity is what a record is bound to.
type TrustIdentity struct {
	Kind string `json:"kind"`
	// Scope is user, project, local or managed.
	Scope string `json:"scope"`
	// Source is the config file the definition came from.
	Source string `json:"source"`
	// Digest is the keyed digest of the definition, see internal/mcphost.
	Digest string `json:"digest"`
	// Summary is the launch line for display. It never holds an env value.
	Summary string `json:"summary"`
}

// TrustRecord is one decision of a person: this server, started like this,
// may run tools of these classes without a question until it expires.
type TrustRecord struct {
	ID       string        `json:"id"`
	Server   string        `json:"server"`
	Identity TrustIdentity `json:"identity"`
	// Project is the project root of a project or local record, empty otherwise.
	Project string   `json:"project,omitempty"`
	Classes []string `json:"classes"`
	// Granted and Expires are RFC 3339 times.
	Granted string `json:"granted"`
	Expires string `json:"expires"`
	Via     string `json:"via"`
	State   string `json:"state"`
	// Seen is the start of the digest that the hook saw when it suspended the
	// record, so the audit can tell a change from a revert.
	Seen string `json:"seen,omitempty"`
}

// TrustFile is the content of the trust store.
type TrustFile struct {
	Version int           `json:"version"`
	Records []TrustRecord `json:"records"`
}

// Classes that a record can grant. Danger and unknown tools always ask.
var grantable = []string{string(ClassRead), string(ClassWrite)}

// Grantable reports whether a class name can be part of a record.
func Grantable(class string) bool { return slices.Contains(grantable, class) }

// Covers reports whether the record grants a class.
func (r TrustRecord) Covers(c Class) bool { return slices.Contains(r.Classes, string(c)) }

// Expired reports whether the record ran out. A time that cannot be read
// counts as expired.
func (r TrustRecord) Expired(now time.Time) bool {
	t, err := time.Parse(time.RFC3339, r.Expires)
	return err != nil || !now.Before(t)
}

// Prefix is the start of the digest that audit entries and messages show.
func (r TrustRecord) Prefix() string { return digestPrefix(r.Identity.Digest) }

// DigestPrefix shortens a digest for display and audit.
func DigestPrefix(d string) string { return digestPrefix(d) }

func digestPrefix(d string) string {
	if len(d) > 8 {
		return d[:8]
	}
	return d
}

// AuditPreview is the preview field of the audit entry of a change: the id,
// the scope and the digest prefix, nothing of the launch line.
func (r TrustRecord) AuditPreview() string {
	return "id=" + r.ID + " scope=" + r.Identity.Scope + " digest=" + r.Prefix()
}

// TrustStore reads and writes the trust file.
type TrustStore struct {
	fs     Files
	path   string
	lim    Limits
	locker Locker
	now    func() time.Time
}

// OpenTrust returns the store at path. Nothing is read until it is used.
func OpenTrust(files Files, path string, lim Limits, now func() time.Time) *TrustStore {
	return &TrustStore{fs: files, path: path, lim: lim, now: now}
}

// WithLocker makes every change hold a lock for its whole read, modify and
// write. It is the lock the pin file uses, one file per store.
func (s *TrustStore) WithLocker(l Locker) *TrustStore {
	s.locker = l
	return s
}

// Path is the trust file.
func (s *TrustStore) Path() string { return s.path }

// Load reads the file. A missing file is an empty store. A file that is too
// large, damaged, of another version or with an unusable record is an error:
// the hook then ignores every record and asks.
func (s *TrustStore) Load() (TrustFile, error) {
	data, err := s.fs.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return TrustFile{Version: trustFormat}, nil
	}
	if err != nil {
		return TrustFile{}, fmt.Errorf("mcp trust: %w", err)
	}
	return parseTrust(data, s.lim)
}

// ParseTrust decodes and checks the content of a trust file. It is the one
// parser of untrusted bytes of this store.
func ParseTrust(data []byte, lim Limits) (TrustFile, error) { return parseTrust(data, lim) }

func parseTrust(data []byte, lim Limits) (TrustFile, error) {
	if len(data) > lim.MaxTrustFileBytes {
		return TrustFile{}, errors.New("mcp trust: file too large")
	}
	var f TrustFile
	if err := json.Unmarshal(data, &f); err != nil || f.Version != trustFormat {
		return TrustFile{}, errors.New("mcp trust: file is damaged")
	}
	if len(f.Records) > lim.MaxTrustRecords {
		return TrustFile{}, errors.New("mcp trust: too many records")
	}
	seen := map[string]bool{}
	for _, r := range f.Records {
		if err := r.check(); err != nil || seen[r.ID] {
			return TrustFile{}, errors.New("mcp trust: a record is damaged")
		}
		seen[r.ID] = true
	}
	return f, nil
}

func (r TrustRecord) check() error {
	switch {
	case !strings.HasPrefix(r.ID, "t-") || len(r.ID) != 10:
		return errors.New("bad id")
	case r.Server == "" || r.Identity.Kind != IdentityKindConfig || r.Identity.Digest == "":
		return errors.New("bad identity")
	case !slices.Contains([]string{StateActive, StateSuspended, StateExpired, StateRevoked}, r.State):
		return errors.New("bad state")
	}
	for _, c := range r.Classes {
		if !Grantable(c) {
			return errors.New("bad class")
		}
	}
	return nil
}

// ForServer returns the records of a server that a project can use: global
// ones and those bound to that project. Revoked records are left out.
func (f TrustFile) ForServer(server, project string) []TrustRecord {
	var out []TrustRecord
	for _, r := range f.Records {
		if r.Server == server && r.State != StateRevoked && (r.Project == "" || r.Project == project) {
			out = append(out, r)
		}
	}
	return out
}

func (s *TrustStore) update(fn func(f *TrustFile) bool) error {
	if s.locker != nil {
		unlock, err := s.locker.Lock(s.path + lockSuffix)
		if err != nil {
			return fmt.Errorf("mcp trust: lock: %w", err)
		}
		defer unlock()
	}
	f, err := s.Load()
	if err != nil {
		return err
	}
	if !fn(&f) {
		return nil
	}
	out, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return fmt.Errorf("mcp trust: %w", err)
	}
	if err := s.fs.WriteFile(s.path, append(out, '\n'), trustFileMode); err != nil {
		return fmt.Errorf("mcp trust: %w", err)
	}
	return nil
}

// Grant stores a record. A record of the same server, scope and project is
// replaced: with the same digest and still active that is an extension,
// otherwise a new grant. The returned record carries its id, times and state,
// and the action says which of the two happened.
func (s *TrustStore) Grant(r TrustRecord, expiry time.Duration) (rec TrustRecord, action string, err error) {
	now := s.now().UTC()
	r.Granted, r.Expires, r.State, r.Seen = now.Format(time.RFC3339), now.Add(expiry).Format(time.RFC3339), StateActive, ""
	r.Classes = normalizeClasses(r.Classes)
	var full error
	err = s.update(func(f *TrustFile) bool {
		action = ActionGrant
		same := func(o TrustRecord) bool {
			return o.Server == r.Server && o.Identity.Scope == r.Identity.Scope && o.Project == r.Project
		}
		for _, o := range f.Records {
			if same(o) && o.State == StateActive && o.Identity.Digest == r.Identity.Digest {
				action = ActionExtend
			}
		}
		f.Records = slices.DeleteFunc(f.Records, same)
		r.ID = newTrustID(f.Records)
		if r.ID == "" || len(f.Records) >= s.lim.MaxTrustRecords {
			full = errors.New("mcp trust: no room for another record")
			return false
		}
		f.Records = append(f.Records, r)
		rec = r
		return true
	})
	if err == nil {
		err = full
	}
	return rec, action, err
}

func normalizeClasses(in []string) []string {
	out := slices.Clone(in)
	slices.Sort(out)
	return slices.Compact(out)
}

// newTrustID returns "t-" and 8 hex characters not used by a record, or ""
// when the random source fails.
func newTrustID(taken []TrustRecord) string {
	for range 8 {
		var b [4]byte
		if _, err := rand.Read(b[:]); err != nil {
			return ""
		}
		id := "t-" + hex.EncodeToString(b[:])
		if !slices.ContainsFunc(taken, func(r TrustRecord) bool { return r.ID == id }) {
			return id
		}
	}
	return ""
}

// Revoke ends the live records that match a record id or a server name and
// returns them as they were. A revoked record stays until [TrustStore.Prune].
func (s *TrustStore) Revoke(ref string) ([]TrustRecord, error) {
	var out []TrustRecord
	err := s.update(func(f *TrustFile) bool {
		for i, r := range f.Records {
			if (r.ID == ref || r.Server == ref) && r.State != StateRevoked {
				out = append(out, r)
				f.Records[i].State = StateRevoked
			}
		}
		return len(out) > 0
	})
	return out, err
}

// Suspend moves an active record to a state the hook does not honour, once:
// it reports false when another process did it first, so only one audit entry
// is written. seen is the digest prefix the hook found instead.
func (s *TrustStore) Suspend(id, state, seen string) (TrustRecord, bool, error) {
	var rec TrustRecord
	done := false
	err := s.update(func(f *TrustFile) bool {
		for i, r := range f.Records {
			if r.ID == id && r.State == StateActive {
				f.Records[i].State, f.Records[i].Seen = state, seen
				rec, done = f.Records[i], true
			}
		}
		return done
	})
	return rec, done, err
}

// Prune removes records that are expired, suspended or revoked, and returns
// them.
func (s *TrustStore) Prune() ([]TrustRecord, error) {
	var gone []TrustRecord
	err := s.update(func(f *TrustFile) bool {
		now := s.now()
		f.Records = slices.DeleteFunc(f.Records, func(r TrustRecord) bool {
			dead := r.State != StateActive || r.Expired(now)
			if dead {
				gone = append(gone, r)
			}
			return dead
		})
		return len(gone) > 0
	})
	return gone, err
}
