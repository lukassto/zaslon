package approval

import (
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"
	"time"
)

// Scope kinds: a rule id or a whole pack.
const (
	KindRule = "rule"
	KindPack = "pack"
)

// Scope names the action class an approval covers.
type Scope struct {
	Kind  string `json:"kind"`
	Value string `json:"value"`
}

// Project names where an approval holds: a directory, or a git remote that
// several clones share. At least one is set.
type Project struct {
	Path   string `json:"path,omitempty"`
	Remote string `json:"remote,omitempty"`
}

// Approval is one typed, expiring approval.
type Approval struct {
	ID      string  `json:"id"`
	Scope   Scope   `json:"scope"`
	Shape   string  `json:"shape"`
	Project Project `json:"project"`
	// Created and Expires are UTC, RFC 3339.
	Created string `json:"created"`
	Expires string `json:"expires"`
	// Kind is empty for an approval a person typed and [KindLearned] for one
	// made from a learn suggestion. Only the second kind carries the fields below.
	Kind string `json:"kind,omitempty"`
	// Basis names the rules the approval was made under, see [Query.Basis].
	Basis string `json:"basis,omitempty"`
	// Suggestion is the id of the learn suggestion the approval came from.
	Suggestion string `json:"suggestion,omitempty"`
	// Evidence is what the suggestion showed when it was accepted.
	Evidence *Evidence `json:"evidence,omitempty"`
	// Release is set for a scoped release, see [KindRelease].
	Release *Release `json:"release,omitempty"`
	// Suspended is set when the probation found drift, see [Suspension]. A
	// suspended approval never lowers an ask again.
	Suspended *Suspension `json:"suspended,omitempty"`
}

// Suspension records why and when the probation suspended an approval.
type Suspension struct {
	// At is UTC, RFC 3339.
	At string `json:"at"`
	// Signal is the drift signal that caused it, see [KnownSignals].
	Signal string `json:"signal"`
}

// KindLearned marks an approval that was created from a learn suggestion. It
// lives longer than a typed one because it needs the evidence of the audit
// log, and it stops counting when the rules it was made under change.
const KindLearned = "learned"

// Evidence is the audit log evidence behind a learned approval.
type Evidence struct {
	Runs  int    `json:"runs"`
	Days  int    `json:"days"`
	First string `json:"first"`
	Last  string `json:"last"`
}

// ExpiresAt parses Expires. An unreadable value counts as expired.
func (a Approval) ExpiresAt() (time.Time, bool) {
	t, err := time.Parse(time.RFC3339, a.Expires)
	return t, err == nil
}

// Active reports whether the approval has not expired at now.
func (a Approval) Active(now time.Time) bool {
	t, ok := a.ExpiresAt()
	return ok && !now.IsZero() && now.Before(t)
}

// makeID derives a short stable id from the content and the creation time.
func makeID(a Approval, n int) string {
	parts := []string{a.Scope.Kind, a.Scope.Value, a.Shape, a.Project.Path, a.Project.Remote, a.Created}
	if a.Kind != "" { // a typed approval keeps the id it always had
		parts = append(parts, a.Kind)
	}
	if r := a.Release; r != nil {
		parts = append(parts, r.Dir, r.Session, strconv.FormatBool(r.Subagents))
	}
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:])[:n]
}

// Query describes one call to match against the approvals.
type Query struct {
	Rule    string
	Shape   string
	Project string
	// Remote returns the git remote of the project, called only when a
	// remote-scoped approval is the last chance to match.
	Remote func() string
	// Basis names the rules in force now. A learned approval made under other
	// rules is ignored, and so is every learned approval when Basis is empty:
	// an unknown basis never matches.
	Basis string
	// Suspended selects the approvals the probation suspended instead of the
	// ones in force, so a caller can tell the person why a call asks again.
	Suspended bool
	Now       time.Time
}

// Match returns the first active approval that covers the query. The caller
// has checked [Config.Eligible] and that the verdict is ask.
func (c Config) Match(list []Approval, q Query) (Approval, bool) {
	if q.Shape == "" {
		return Approval{}, false
	}
	remote := lazyRemote(q.Remote)
	for _, a := range list {
		if a.Kind != KindRelease && (a.Suspended != nil) == q.Suspended && a.Active(q.Now) && a.basisOK(q.Basis) && a.Shape == q.Shape && c.coversRule(a.Scope, q.Rule) && a.Project.covers(q.Project, remote) {
			return a, true
		}
	}
	return Approval{}, false
}

// basisOK says whether the approval may match under the rules in force.
func (a Approval) basisOK(basis string) bool {
	return a.Kind != KindLearned || (basis != "" && a.Basis == basis)
}

// covers says whether the project of an approval is the project of the call.
func (p Project) covers(dir string, remote func() string) bool {
	if p.Path != "" && p.Path == dir {
		return true
	}
	if p.Remote == "" {
		return false
	}
	r := remote()
	return r != "" && r == p.Remote
}

// lazyRemote calls f at most once, and only when a remote-scoped approval needs it.
func lazyRemote(f func() string) func() string {
	done, value := false, ""
	return func() string {
		if !done && f != nil {
			value = f()
		}
		done = true
		return value
	}
}

func (c Config) coversRule(s Scope, rule string) bool {
	switch s.Kind {
	case KindRule:
		return s.Value == rule
	case KindPack:
		return s.Value != "" && c.Pack(rule) == s.Value
	}
	return false
}

// Describe is a one-line summary for lists: scope, shape and project.
func (a Approval) Describe() string {
	if r := a.Release; a.Kind == KindRelease && r != nil {
		return r.Describe()
	}
	where := a.Project.Path
	if where == "" {
		where = "remote " + a.Project.Remote
	}
	return a.Scope.Kind + " " + a.Scope.Value + " | " + a.Shape + " | " + where
}

// itoa avoids importing strconv in every caller of the package.
func itoa(n int) string { return strconv.Itoa(n) }
