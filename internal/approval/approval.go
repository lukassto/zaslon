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
	sum := sha256.Sum256([]byte(strings.Join([]string{a.Scope.Kind, a.Scope.Value, a.Shape, a.Project.Path, a.Project.Remote, a.Created}, "\x00")))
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
	Now    time.Time
}

// Match returns the first active approval that covers the query. The caller
// has checked [Config.Eligible] and that the verdict is ask.
func (c Config) Match(list []Approval, q Query) (Approval, bool) {
	if q.Shape == "" {
		return Approval{}, false
	}
	remote := lazyRemote(q.Remote)
	for _, a := range list {
		if a.Active(q.Now) && a.Shape == q.Shape && c.coversRule(a.Scope, q.Rule) && a.Project.covers(q.Project, remote) {
			return a, true
		}
	}
	return Approval{}, false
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
	where := a.Project.Path
	if where == "" {
		where = "remote " + a.Project.Remote
	}
	return a.Scope.Kind + " " + a.Scope.Value + " | " + a.Shape + " | " + where
}

// itoa avoids importing strconv in every caller of the package.
func itoa(n int) string { return strconv.Itoa(n) }
