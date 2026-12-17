package notify

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Kind is the type of an event. The set is closed: an outbox file with another
// kind is discarded unread.
type Kind string

// The kinds of events.
const (
	// KindAskWaiting is a call that needs a decision of the person.
	KindAskWaiting Kind = "ask_waiting"
	// KindSecretRedacted is a secret that was removed from a tool output.
	KindSecretRedacted Kind = "secret_redacted"
	// KindReleaseExpiring is a scoped release that ends soon.
	KindReleaseExpiring Kind = "release_expiring"
	// KindApprovalSuspended is an approval that was suspended.
	KindApprovalSuspended Kind = "approval_suspended"
	// KindWeeklyDigest is the weekly summary of one channel. A flush creates
	// it, see [Sender.Flush]: it has no route, the digest settings of the
	// channel decide who gets it.
	KindWeeklyDigest Kind = "weekly_digest"
)

// Kinds lists every kind in a fixed order.
func Kinds() []Kind {
	return []Kind{KindAskWaiting, KindSecretRedacted, KindReleaseExpiring, KindApprovalSuspended, KindWeeklyDigest}
}

func kindNames() []string {
	out := make([]string, 0, len(Kinds()))
	for _, k := range Kinds() {
		out = append(out, string(k))
	}
	return out
}

// Valid reports whether k is one of the kinds.
func (k Kind) Valid() bool { return slices.Contains(Kinds(), k) }

// Event is the only thing the hook writes. It has no field for free text: the
// rule id and the project name pass [Config]-bound filters, the rest is a
// closed kind and a time.
type Event struct {
	// ID is the file name without the extension: the creation time in
	// milliseconds and a random part, so a name list sorts by age.
	ID      string `json:"id"`
	Kind    Kind   `json:"kind"`
	Rule    string `json:"rule,omitempty"`
	Project string `json:"project,omitempty"`
	// Channel names the one channel a weekly digest is for. Other kinds have
	// none: their channels come from the routes.
	Channel string    `json:"channel,omitempty"`
	At      time.Time `json:"at"`
}

// Entry is an outbox file: the event and what the sender has done with it. The
// hook writes the event only.
type Entry struct {
	Event
	// Done lists the channels that took the event.
	Done []string `json:"done,omitempty"`
	// Attempts counts the flushes in which a channel failed.
	Attempts int `json:"attempts,omitempty"`
}

// Fields filters the two text fields of an event.
type Fields struct{ cfg Config }

// NewFields returns the filter for the limits of cfg.
func NewFields(cfg Config) Fields { return Fields{cfg: cfg} }

// Rule returns a rule id when it is a plain lower case identifier of at most
// the configured length, and "" for anything else. A rule id comes from a
// policy file, so it is not trusted to be harmless.
func (f Fields) Rule(s string) string {
	if s == "" || utf8.RuneCountInString(s) > f.cfg.Limits.FieldRunes["rule"] {
		return ""
	}
	for i, r := range s {
		if !isRuleRune(r, i == 0) {
			return ""
		}
	}
	return s
}

// isRuleRune accepts lower case letters and digits, and dot, underscore and
// dash after the first character.
func isRuleRune(r rune, first bool) bool {
	return r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || !first && (r == '.' || r == '_' || r == '-')
}

// Project turns the base name of a project directory into a safe name: ASCII
// letters, digits, dot, dash and underscore stay, every other character
// (spaces included, so no sentence survives) becomes an underscore, and the
// result is cut to the configured length. A directory name is chosen by
// whoever made the directory.
func (f Fields) Project(s string) string {
	var b strings.Builder
	n := 0
	for _, r := range s {
		if n == f.cfg.Limits.FieldRunes["project"] {
			break
		}
		switch {
		case r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune("._-", r)):
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
		n++
	}
	return b.String()
}

// NewEvent builds an event of the given kind. rule and project are filtered.
func NewEvent(cfg Config, rnd io.Reader, now time.Time, kind Kind, rule, project string) (Event, error) {
	var suffix [4]byte
	if _, err := io.ReadFull(rnd, suffix[:]); err != nil {
		return Event{}, fmt.Errorf("notify: random id: %w", err)
	}
	f := NewFields(cfg)
	return Event{ID: eventID(now, hex.EncodeToString(suffix[:])), Kind: kind, Rule: f.Rule(rule), Project: f.Project(project), At: now.UTC()}, nil
}

// eventID joins the time and the random part, the shape every file name has.
func eventID(at time.Time, suffix string) string {
	return fmt.Sprintf("%012x-%s", at.UnixMilli(), suffix)
}

// KeyedID makes the id of an event that can be created again and again, such
// as the end of a release: the same key gives the same id.
func KeyedID(at time.Time, key string) string {
	sum := sha256.Sum256([]byte(key))
	return eventID(at, hex.EncodeToString(sum[:4]))
}

// errEvent marks an outbox file that is not a valid event.
var errEvent = errors.New("notify: invalid event")

// ParseEntry decodes and validates one outbox file. Unknown fields, a kind
// outside the set, a field that does not pass its filter and a name that does
// not match the id are all errors: the file is data from a place the agent
// might reach, even though the guard protects it.
func ParseEntry(cfg Config, name string, data []byte) (Entry, error) {
	if int64(len(data)) > cfg.Limits.EventBytes {
		return Entry{}, errEvent
	}
	var e Entry
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&e); err != nil {
		return Entry{}, errEvent
	}
	f := NewFields(cfg)
	switch {
	case !e.Kind.Valid(), name != e.ID+".json", !validID(e.ID), e.At.IsZero():
	case f.Rule(e.Rule) != e.Rule, f.Project(e.Project) != e.Project:
	case (e.Kind == KindWeeklyDigest) != (e.Channel != "") || e.Channel != "" && !validName(e.Channel, cfg.Credentials.NameMaxRunes):
	case e.Attempts < 0, len(e.Done) > cfg.Limits.StateEntries, slices.ContainsFunc(e.Done, func(n string) bool { return !validName(n, cfg.Credentials.NameMaxRunes) }):
	default:
		return e, nil
	}
	return Entry{}, errEvent
}

// validID accepts the shape eventID writes: 12 hex digits, a dash, 8 hex digits.
func validID(id string) bool {
	const timeDigits, suffixDigits = 12, 8
	if len(id) != timeDigits+1+suffixDigits || id[timeDigits] != '-' {
		return false
	}
	for i, r := range id {
		if i != timeDigits && (r < '0' || r > '9') && (r < 'a' || r > 'f') {
			return false
		}
	}
	return true
}
