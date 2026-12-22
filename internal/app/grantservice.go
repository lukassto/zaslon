package app

import (
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/grant"
	"github.com/lukassto/zaslon/internal/messages"
)

// Errors of the grant service that a client words for a person.
var (
	// ErrGrantNeedsTerminal means a forever grant was asked for and nobody can
	// answer on a terminal. No flag and no client can skip the questions.
	ErrGrantNeedsTerminal = errors.New("app: a forever grant needs a person at a terminal")
	// ErrGrantNotConfirmed means a question of a forever grant was not answered as asked.
	ErrGrantNotConfirmed = errors.New("app: the forever grant was not confirmed")
)

// Audit events of grants. The reason holds the kind and the id.
const (
	eventGrant = "grant"
	grantMade  = "created:"
	grantGone  = "revoked:"
	grantUsed  = "used:"
	grantMore  = "extended:"
)

// GrantStore is the grants file. [grant.Store] satisfies it.
type GrantStore interface {
	GrantSource
	Add(n grant.New, now time.Time) (grant.Grant, error)
	Revoke(id string) (grant.Grant, error)
	Extend(id string, add time.Duration, now time.Time) (grant.Grant, error)
	Prune(now time.Time) (int, error)
}

// Prompter asks a person a question and reads the answer line. A client with
// no terminal returns false from Interactive and so can never create a forever
// grant.
type Prompter interface {
	// Interactive says whether a person can answer on a terminal.
	Interactive() bool
	// Ask shows the question and returns the answer. The second result is
	// false when no answer could be read.
	Ask(question string) (string, bool)
}

// GrantService creates, lists, extends and revokes grants. The command line
// and the dashboard use it, so both are held to the same checks. It does not
// decide whether the caller is a person: the caller proves that before it
// commits, as for approvals.
type GrantService struct {
	Config grant.Config
	Store  GrantStore
	// Scope is what the check of a directory needs from the machine.
	Scope grant.ScopeEnv
	Audit AuditSink
	Msg   messages.Messages
	Now   func() time.Time
	// By names the client in the audit entries: "cli" or "ui".
	By string
}

// PathGrantRequest is what a person asks for.
type PathGrantRequest struct {
	// Under is the directory scope as typed.
	Under string
	Globs []string
	// TTL is the lifetime, zero for the default. It is ignored with Forever.
	TTL     time.Duration
	Forever bool
}

// GrantPlan is a checked request. Only [GrantService.Prepare] makes one.
type GrantPlan struct {
	Scope   grant.Scope
	Globs   []string
	TTL     time.Duration
	Forever bool
	// Rules are the rules the grant will relax.
	Rules []string
	// Broad are the globs that name no file, like "*" or "*.md". They are
	// allowed and the client warns about them.
	Broad []string

	confirmed bool
}

// Prepare checks a request without changing anything: the scope, the globs and
// the lifetime. Its error is a [*grant.ScopeError], a [*grant.GlobError] or a
// [*grant.ExpiryError].
func (s GrantService) Prepare(req PathGrantRequest) (GrantPlan, error) {
	scope, err := s.Config.ResolveScope(req.Under, s.Scope)
	if err != nil {
		return GrantPlan{}, err
	}
	globs, err := s.Config.CheckGlobs(req.Globs, false)
	if err != nil {
		return GrantPlan{}, err
	}
	plan := GrantPlan{Scope: scope, Globs: globs, Forever: req.Forever, Rules: s.Config.RuleIDs(), Broad: grant.BroadGlobs(globs)}
	if !req.Forever {
		if plan.TTL, err = s.Config.ClampExpiry(req.TTL); err != nil {
			return GrantPlan{}, err
		}
	}
	return plan, nil
}

// ConfirmForever asks the two questions of a forever grant: a yes, then the
// scope typed out. It returns an error unless a person answered both on a
// terminal. A plan that is not forever needs no confirmation and is returned
// as it is.
func (s GrantService) ConfirmForever(plan GrantPlan, p Prompter) (GrantPlan, error) {
	if !plan.Forever {
		return plan, nil
	}
	if p == nil || !p.Interactive() {
		return plan, ErrGrantNeedsTerminal
	}
	scope := plan.Scope.Dir
	first, ok := p.Ask(s.Msg.Text("app.grant.forever_first", "scope", scope, "globs", strings.Join(plan.Globs, " ")))
	if !ok || !slices.Contains([]string{"y", "yes"}, strings.ToLower(strings.TrimSpace(first))) {
		return plan, ErrGrantNotConfirmed
	}
	second, ok := p.Ask(s.Msg.Text("app.grant.forever_second", "scope", scope))
	if !ok || strings.TrimSpace(second) != scope {
		return plan, ErrGrantNotConfirmed
	}
	plan.confirmed = true
	return plan, nil
}

// Commit stores the grant of a plan and records it in the audit log. A forever
// plan that [GrantService.ConfirmForever] did not confirm is refused here too.
func (s GrantService) Commit(plan GrantPlan) (grant.Grant, error) {
	if plan.Forever && !plan.confirmed {
		return grant.Grant{}, ErrGrantNotConfirmed
	}
	g, err := s.Store.Add(grant.New{Scope: plan.Scope, Globs: plan.Globs, TTL: plan.TTL, Forever: plan.Forever}, s.Now())
	if err != nil {
		return grant.Grant{}, err
	}
	s.record(grantMade+g.ID, strings.Join(g.Rules, ","), grantDigest(g))
	return g, nil
}

// Revoke removes one grant and records it.
func (s GrantService) Revoke(id string) (grant.Grant, error) {
	g, err := s.Store.Revoke(id)
	if err != nil {
		return grant.Grant{}, err
	}
	s.record(grantGone+g.ID, strings.Join(g.Rules, ","), grantDigest(g))
	return g, nil
}

// Extend moves the end of a timed grant, see [grant.Store.Extend], and records it.
func (s GrantService) Extend(id string, add time.Duration) (grant.Grant, error) {
	g, err := s.Store.Extend(id, add, s.Now())
	if err != nil {
		return grant.Grant{}, err
	}
	s.record(grantMore+g.ID, strings.Join(g.Rules, ","), grantDigest(g))
	return g, nil
}

// List returns the grants in force, newest last, and the number of expired
// ones that it removed from the file. A file that cannot be trusted is an
// error and lists nothing.
func (s GrantService) List() ([]grant.Grant, int, error) {
	o, err := s.Overview()
	return o.Active, o.Pruned, err
}

// GrantOverview is the file as the dashboard shows it.
type GrantOverview struct {
	Active  []grant.Grant
	Expired []grant.Grant
	// Pruned is how many expired grants this call removed from the file.
	Pruned int
}

// Overview returns the grants in force and the expired ones that the file
// still holds for display, newest first.
func (s GrantService) Overview() (GrantOverview, error) {
	now := s.Now()
	pruned, err := s.Store.Prune(now)
	if err != nil {
		return GrantOverview{}, err
	}
	all, err := s.Store.List()
	if err != nil {
		return GrantOverview{}, err
	}
	o := GrantOverview{Pruned: pruned}
	for _, g := range all {
		if g.Active(now) {
			o.Active = append(o.Active, g)
		} else {
			o.Expired = append(o.Expired, g)
		}
	}
	slices.SortStableFunc(o.Expired, func(a, b grant.Grant) int { return strings.Compare(b.Expires, a.Expires) })
	return o, nil
}

// RecordUse writes the audit entry of a use of a grant.
func (s GrantService) RecordUse(u GrantUse) {
	s.record(grantUsed+u.Grant, u.Rule, u.PathSHA256)
}

// record appends an entry with ids and a hash, never a path or a glob.
func (s GrantService) record(reason, rule, digest string) {
	if s.Audit == nil {
		return
	}
	_ = s.Audit.Append(audit.Entry{Version: 1, Event: eventGrant, Reason: reason, Rule: rule, InputSHA256: digest, ConfirmedBy: s.By})
}

// grantDigest is the hash of the scope and the globs of a grant.
func grantDigest(g grant.Grant) string {
	return audit.HashInput([]byte(g.Scope.Dir + "\x00" + strings.Join(g.Globs, "\x01")))
}
