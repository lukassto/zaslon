package approval

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/lukassto/zaslon/internal/slashpath"
)

// KindRelease marks a scoped release: a person lowers every ask inside one
// directory tree or one session, for a limited time. It has no scope, shape or
// project of its own, [Release] says what it covers. It cannot be extended.
const KindRelease = "release"

// ErrReleaseExtend means a release cannot be extended: a new one replaces it.
var ErrReleaseExtend = errors.New("approval: a release cannot be extended, create a new one")

// Release is the extent of a release: one directory tree or one session.
type Release struct {
	// Dir is the released tree as the person named it, absolute and clean.
	// Real is the same tree with links resolved when that differs from Dir, so
	// a call that reaches the tree by either name is inside.
	Dir  string `json:"dir,omitempty"`
	Real string `json:"real,omitempty"`
	// Session is the audit hash of the session id, never the id itself.
	Session string `json:"session,omitempty"`
	// Subagents says whether the calls of subagents are lowered too.
	Subagents bool `json:"subagents,omitempty"`
}

// Scope names what the release covers for lists and the audit log: "dir" or "session".
func (r Release) Scope() string {
	if r.Session != "" {
		return "session"
	}
	return "dir"
}

// Describe is a one-line summary for lists: what is released and for whom.
func (r Release) Describe() string {
	who := "main session"
	if r.Subagents {
		who = "with subagents"
	}
	if r.Session != "" {
		return "session " + r.Session + " | " + who
	}
	return "dir " + r.Dir + " | " + who
}

// ReleaseReason is the stable reason code an audit entry of a release carries:
// "release.dir" or "release.session" on a call a release lowered, and
// "release.dir.cli" or "release.session.ui" on the entry of its creation, with
// who confirmed it. The audit entry has no field of its own for a release,
// because an older binary re-encodes every line to verify the hash chain and
// would call a line with an unknown field broken.
func ReleaseReason(scope string, confirmedBy ...string) string {
	return strings.Join(append([]string{"release", scope}, confirmedBy...), ".")
}

// NewRelease is what a person asks for.
type NewRelease struct {
	Release Release
	TTL     time.Duration
}

// AddRelease stores a new release. Exactly one of a directory and a session
// is required, the directory must be absolute and not the file system root,
// and the lifetime must be inside the release bounds.
func (s *Store) AddRelease(n NewRelease, now time.Time) (Approval, error) {
	ttl, err := s.cfg.ClampRelease(n.TTL)
	if err != nil {
		return Approval{}, err
	}
	if err := checkRelease(n.Release); err != nil {
		return Approval{}, err
	}
	list, err := s.List()
	if err != nil {
		return Approval{}, err
	}
	if len(list) >= s.cfg.MaxActive {
		return Approval{}, fmt.Errorf("approval: %d approvals are stored, prune or revoke some first", len(list))
	}
	rel := n.Release
	a := Approval{Kind: KindRelease, Release: &rel}
	a.Created, a.Expires = now.UTC().Format(time.RFC3339), now.UTC().Add(ttl).Format(time.RFC3339)
	a.ID = makeID(a, s.cfg.IDLength)
	return a, s.save(replaceByID(list, a))
}

func checkRelease(r Release) error {
	switch {
	case (r.Dir == "") == (r.Session == ""):
		return errors.New("approval: a release covers one directory or one session")
	case r.Dir != "" && (!slashpath.Rooted(r.Dir) || isFSRoot(r.Dir)):
		return errors.New("approval: a released directory must be absolute and not the file system root")
	}
	return nil
}

// isFSRoot says whether p is the root of a file system: "/" or a drive root,
// which the folded Windows form writes as "/c".
func isFSRoot(p string) bool {
	f, _ := slashpath.Resolve(p, "", "")
	return f == "/" || (slashpath.IsWindows(p) && strings.Count(f, "/") == 1)
}

// Footprint is where a call works and what it touches. Each place is listed in
// every form the guard knows: as written and with links resolved. Known is
// false when any place could not be determined, such as a command that
// computes a path or changes into a directory it does not name.
//
// The other fields describe what the call runs, for [Config.TouchesGuard]:
// the base names of its commands, whether a command word or an argument is
// computed, whether a command runs code from its command line, the command and code texts, and whether a rule of the guard
// matched.
type Footprint struct {
	Known        bool
	Places       [][]string
	Commands     []string
	ComputedWord bool
	Computed     bool
	InlineCode   bool
	Texts        []string
	GuardRule    bool
}

// ReleaseQuery describes one call to match against the releases. The caller
// has checked that the verdict is ask and that the session is not tainted.
type ReleaseQuery struct {
	Rule string
	// Session is the audit hash of the session id of the call.
	Session  string
	Subagent bool
	Foot     Footprint
	// Suspended selects the suspended releases, see [Query.Suspended].
	Suspended bool
	Now       time.Time
}

// MatchRelease returns the first active release that covers the call.
func (c Config) MatchRelease(list []Approval, q ReleaseQuery) (Approval, bool) {
	if !c.ReleaseEligible(q.Rule) || c.TouchesGuard(q.Foot) {
		return Approval{}, false
	}
	for _, a := range list {
		r := a.Release
		if a.Kind != KindRelease || r == nil || (a.Suspended != nil) != q.Suspended || !a.Active(q.Now) || (q.Subagent && !r.Subagents) {
			continue
		}
		if r.covers(q) {
			return a, true
		}
	}
	return Approval{}, false
}

func (r Release) covers(q ReleaseQuery) bool {
	if r.Session != "" {
		return q.Session == r.Session
	}
	return r.Dir != "" && q.Foot.insideTree(r)
}

// insideTree says whether every form of every place lies in the tree, as
// written or with links resolved. One form outside is enough to say no: a
// link that leads out of the tree, a path that leads in from outside and a
// place that is unknown all keep the ask.
func (f Footprint) insideTree(r Release) bool {
	if !f.Known || len(f.Places) == 0 {
		return false
	}
	for _, forms := range f.Places {
		if len(forms) == 0 {
			return false
		}
		for _, p := range forms {
			if !slashpath.Inside(p, r.Dir) && (r.Real == "" || !slashpath.Inside(p, r.Real)) {
				return false
			}
		}
	}
	return true
}
