package presence

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"time"
)

// Kinds of a grace record: what the proof is bound to.
const (
	// KindTTY binds to a controlling terminal, see the binding of the CLI.
	KindTTY = "tty"
	// KindToken binds to a secret that only an approval client holds in memory.
	// The record keeps the SHA-256 of the token and never the token.
	KindToken = "token"
)

// graceVersion is the format of the record file.
const graceVersion = 1

// Record is one proof that is still good.
type Record struct {
	Kind     string   `json:"kind"`
	Bind     string   `json:"bind"`
	Strength Strength `json:"strength"`
	// Via names what gave the proof: a provider or "factor". A window made by
	// a prompt does not stand in for the code of an enabled possession factor.
	Via     string    `json:"via"`
	Created time.Time `json:"created"`
	Expires time.Time `json:"expires"`
}

type graceFile struct {
	V       int      `json:"v"`
	Records []Record `json:"records"`
}

// FS is the file access of the store.
type FS interface {
	ReadFile(name string) ([]byte, error)
	WriteFile(name string, data []byte, perm fs.FileMode) error
}

// Grace keeps the records in one private file of the guard state. A file that
// cannot be read or parsed holds no record: damage never grants anything.
type Grace struct {
	FS   FS
	Path string
	Mode fs.FileMode
	Cfg  GraceConfig
	Now  func() time.Time
}

func (g Grace) load() []Record {
	raw, err := g.FS.ReadFile(g.Path)
	if err != nil {
		return nil
	}
	var f graceFile
	if json.Unmarshal(raw, &f) != nil || f.V != graceVersion {
		return nil
	}
	return f.Records
}

// good says that a record can be used now: bound to what is asked, strong
// enough, not expired, not longer than the longest window and not made in the
// future. A record that fails any of these counts as absent.
func (g Grace) good(r Record, kind, bind string, floor Strength, via string) bool {
	now := g.Now()
	return r.Kind == kind && (via == "" || r.Via == via) &&
		subtle.ConstantTimeCompare([]byte(r.Bind), []byte(bind)) == 1 &&
		r.Strength.Rank() >= floor.Rank() && r.Strength.Rank() <= Strong.Rank() &&
		now.Before(r.Expires) && !r.Created.After(now.Add(g.Cfg.ClockSkew)) &&
		r.Expires.Sub(r.Created) <= g.Cfg.Max
}

// Valid says whether a record for this binding is good right now. Using it
// changes nothing: the window is fixed when the record is made.
func (g Grace) Valid(kind, bind string, floor Strength, via string) (Record, bool) {
	for _, r := range g.load() {
		if g.good(r, kind, bind, floor, via) {
			return r, true
		}
	}
	return Record{}, false
}

// Grant records a proof of the given strength for window. A window of 0 or a
// weak proof records nothing. A binding that is already good keeps its record,
// so asking again never moves the end. Expired records and the oldest beyond
// MaxRecords are dropped.
func (g Grace) Grant(kind, bind, via string, strength Strength, window time.Duration) (Record, error) {
	window = min(window, g.Cfg.Max)
	if window <= 0 || strength != Strong || bind == "" {
		return Record{}, nil
	}
	if r, ok := g.Valid(kind, bind, strength, via); ok {
		return r, nil
	}
	now := g.Now()
	rec := Record{Kind: kind, Bind: bind, Strength: strength, Via: via, Created: now.UTC(), Expires: now.Add(window).UTC()}
	if err := g.store(append(g.kept(now, kind, bind), rec)); err != nil {
		return Record{}, err
	}
	return rec, nil
}

// kept returns the records that stay when a new one for the binding is made:
// the unexpired ones of other bindings, the oldest cut so that the new record
// fits into MaxRecords.
func (g Grace) kept(now time.Time, kind, bind string) []Record {
	var keep []Record
	for _, r := range g.load() {
		if now.Before(r.Expires) && (r.Kind != kind || r.Bind != bind) {
			keep = append(keep, r)
		}
	}
	if over := len(keep) + 1 - g.Cfg.MaxRecords; over > 0 {
		keep = keep[over:]
	}
	return keep
}

// store writes the record file.
func (g Grace) store(records []Record) error {
	data, err := json.Marshal(graceFile{V: graceVersion, Records: records})
	if err != nil {
		return fmt.Errorf("grace record: %w", err)
	}
	if err := g.FS.WriteFile(g.Path, data, g.Mode); err != nil {
		return fmt.Errorf("grace record: %w", err)
	}
	return nil
}

// NewToken returns a random token for an approval client. The client keeps it
// in memory only.
func (g Grace) NewToken() (string, error) {
	b := make([]byte, g.Cfg.TokenBytes)
	if _, err := rand.Read(b); err != nil {
		return "", errors.New("no random source for a grace token")
	}
	return hex.EncodeToString(b), nil
}

// TokenBind is what a token record stores: the hash, never the token.
func TokenBind(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
