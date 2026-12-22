package uiapp

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/lukassto/zaslon/internal/app"
	"github.com/lukassto/zaslon/internal/grant"
	"github.com/lukassto/zaslon/internal/uiapi"
)

// Kinds of what a grant lowers, in the words of the API. The rule ids that
// stand behind them are in the configuration of grants.
const (
	lowersConfig       = "config"
	lowersInstructions = "instructions"
	ruleConfigFile     = "persistence.config-file-write"
	ruleGuardFile      = "selfprotect.guard-file-write"
	sampleProject      = "project"
)

// GrantsDeps is what the Grants tab needs: the service of the command line, so
// both are held to the same checks, and the home directory for the ~ form.
type GrantsDeps struct {
	Service app.GrantService
	Home    string
	// Entries names what a directory holds, files and folders, empty for a missing one.
	Entries func(dir string) []string
}

// grantsOn returns the deps, or the unavailable error of a server built without them.
func (b *Backend) grantsOn() (*GrantsDeps, error) {
	if b.deps.Grants == nil {
		return nil, uiapi.Fail(uiapi.CodeUnavailable, "grants are not available in this build")
	}
	return b.deps.Grants, nil
}

// tilde writes the home directory as ~.
func (g *GrantsDeps) tilde(p string) string {
	if g.Home != "" && (p == g.Home || strings.HasPrefix(p, strings.TrimSuffix(g.Home, "/")+"/")) {
		return "~" + strings.TrimPrefix(p, strings.TrimSuffix(g.Home, "/"))
	}
	return p
}

// untilde is the other way: a typed ~/dir becomes the absolute path.
func (g *GrantsDeps) untilde(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") {
		return strings.TrimSuffix(g.Home, "/") + strings.TrimPrefix(p, "~")
	}
	return p
}

// lowersOf says what a grant lowers. The instruction files rule needs a glob
// that can match one of the files it is limited to.
func (g *GrantsDeps) lowersOf(gr grant.Grant) []string {
	out := []string{}
	if slices.Contains(gr.Rules, ruleConfigFile) {
		out = append(out, lowersConfig)
	}
	if r, ok := g.Service.Config.RuleByID(ruleGuardFile); ok && slices.Contains(gr.Rules, ruleGuardFile) {
		for _, only := range r.OnlyPaths {
			if gr.Covers([]string{strings.TrimSuffix(gr.Scope.Dir, "/") + "/" + sampleProject + "/" + only}, nil, false) {
				out = append(out, lowersInstructions)
				break
			}
		}
	}
	return out
}

func (g *GrantsDeps) itemOf(gr grant.Grant, now time.Time, use func(string) (int, string)) uiapi.GrantItem {
	it := uiapi.GrantItem{
		ID: gr.ID, Scope: g.tilde(gr.Scope.Dir), ScopeDir: gr.Scope.Dir, Globs: gr.Globs, Rules: gr.Rules,
		Lowers: g.lowersOf(gr), Created: gr.Created, Expires: gr.Expires, Forever: gr.Forever, State: "active",
	}
	if !gr.Active(now) {
		it.State = "expired"
	}
	if end, ok := gr.ExpiresAt(); ok {
		if c, err := time.Parse(time.RFC3339, gr.Created); err == nil {
			it.TotalSeconds = int(end.Sub(c) / time.Second)
		}
	}
	if gr.Base != "" {
		if base, err := time.Parse(time.RFC3339, gr.Base); err == nil {
			if c, err := time.Parse(time.RFC3339, gr.Created); err == nil && it.TotalSeconds < int(base.Sub(c)/time.Second) {
				it.TotalSeconds = int(base.Sub(c) / time.Second)
			}
		}
	}
	it.Uses, it.LastUsed = use(gr.ID)
	return it
}

// Grants lists the grants in force, the ended ones that the file still holds
// and the bounds of a lifetime.
func (b *Backend) Grants(ctx context.Context) (uiapi.GrantList, error) {
	g, err := b.grantsOn()
	if err != nil {
		return uiapi.GrantList{}, err
	}
	cfg := g.Service.Config
	out := uiapi.GrantList{Items: []uiapi.GrantItem{}, Expired: []uiapi.GrantItem{}, SuggestScopes: []string{}, Limits: uiapi.GrantLimits{
		DefaultSeconds: int(cfg.Expiry.Default / time.Second), MinSeconds: int(cfg.Expiry.Min / time.Second), MaxSeconds: int(cfg.Expiry.Max / time.Second),
	}}
	ov, err := g.Service.Overview()
	if err != nil {
		out.Problem = "unreadable"
		if errors.Is(err, grant.ErrCorrupt) {
			out.Problem = "corrupt"
		}
		return out, nil
	}
	uses, _ := b.deps.Index.GrantUses(ctx)
	use := func(id string) (int, string) {
		u, ok := uses[id]
		if !ok {
			return 0, ""
		}
		return u.Uses, time.UnixMilli(u.LastMs).UTC().Format(time.RFC3339)
	}
	now := g.Service.Now()
	active, expired := ov.Active, ov.Expired
	slices.SortStableFunc(active, byEnd)
	for _, gr := range active {
		out.Items = append(out.Items, g.itemOf(gr, now, use))
	}
	for _, gr := range expired {
		out.Expired = append(out.Expired, g.itemOf(gr, now, use))
	}
	out.SuggestScopes = g.suggest(active, expired)
	return out, nil
}

// byEnd orders grants by the soonest end, with forever grants last.
func byEnd(a, b grant.Grant) int {
	switch {
	case a.Forever != b.Forever:
		if a.Forever {
			return 1
		}
		return -1
	default:
		return strings.Compare(a.Expires, b.Expires)
	}
}

// suggest names the folders of earlier grants, the newest first, each once.
func (g *GrantsDeps) suggest(lists ...[]grant.Grant) []string {
	var all []grant.Grant
	for _, l := range lists {
		all = append(all, l...)
	}
	slices.SortStableFunc(all, func(a, b grant.Grant) int { return strings.Compare(b.Created, a.Created) })
	out := []string{}
	for _, gr := range all {
		if s := g.tilde(gr.Scope.Dir); !slices.Contains(out, s) && len(out) < suggestMax {
			out = append(out, s)
		}
	}
	return out
}

// suggestMax is how many earlier folders the sheet offers.
const suggestMax = 5

// fixedPrompter answers the two questions of a forever grant with what the
// person did on the page. The service still asks and compares, so the
// dashboard cannot skip either question.
type fixedPrompter struct{ answers []string }

func (p *fixedPrompter) Interactive() bool { return true }

func (p *fixedPrompter) Ask(string) (string, bool) {
	if len(p.answers) == 0 {
		return "", false
	}
	a := p.answers[0]
	p.answers = p.answers[1:]
	return a, true
}

// AddGrant makes a grant. The server prepares the request again with the
// checks of the command line, asks the two questions of a forever grant, proves
// presence and only then commits.
func (b *Backend) AddGrant(ctx context.Context, who *uiapi.Actor, in uiapi.GrantAdd) (uiapi.GrantResult, error) {
	g, err := b.grantsOn()
	if err != nil {
		return uiapi.GrantResult{}, err
	}
	b.grantMu.Lock()
	defer b.grantMu.Unlock()
	svc := g.Service
	plan, err := svc.Prepare(app.PathGrantRequest{Under: g.untilde(strings.TrimSpace(in.Under)), Globs: in.Globs, TTL: time.Duration(in.ForSeconds) * time.Second, Forever: in.Forever})
	if err != nil {
		return uiapi.GrantResult{}, grantFailure(err)
	}
	if plan.Forever {
		first := "no"
		if in.ConfirmForever {
			first = "yes"
		}
		plan, err = svc.ConfirmForever(plan, &fixedPrompter{answers: []string{first, g.untilde(strings.TrimSpace(in.Confirm))}})
		if err != nil {
			return uiapi.GrantResult{}, uiapi.Fail(uiapi.CodeBadRequest, "the forever grant was not confirmed: say yes and type the folder again")
		}
	}
	if err := b.deps.Prover.Prove(ctx, who, "grant "+strings.Join(plan.Globs, " ")+" below "+plan.Scope.Dir); err != nil {
		return uiapi.GrantResult{}, err
	}
	made, err := svc.Commit(plan)
	if err != nil {
		return uiapi.GrantResult{}, grantFailure(err)
	}
	return uiapi.GrantResult{Grant: g.itemOf(made, svc.Now(), noUse), GraceExpires: graceOf(who)}, nil
}

func noUse(string) (int, string) { return 0, "" }

// ExtendGrant moves the end of a timed grant.
func (b *Backend) ExtendGrant(ctx context.Context, who *uiapi.Actor, in uiapi.GrantExtend) (uiapi.GrantResult, error) {
	g, err := b.grantsOn()
	if err != nil {
		return uiapi.GrantResult{}, err
	}
	b.grantMu.Lock()
	defer b.grantMu.Unlock()
	if err := b.deps.Prover.Prove(ctx, who, "extend grant "+shortGrantID(in.ID)); err != nil {
		return uiapi.GrantResult{}, err
	}
	made, err := g.Service.Extend(in.ID, time.Duration(in.AddSeconds)*time.Second)
	if err != nil {
		return uiapi.GrantResult{}, grantFailure(err)
	}
	return uiapi.GrantResult{Grant: g.itemOf(made, g.Service.Now(), noUse), GraceExpires: graceOf(who)}, nil
}

// RevokeGrant ends a grant now. It tightens the guard, so like the revoke of an
// approval it needs the armed session but no proof of presence.
func (b *Backend) RevokeGrant(_ context.Context, who *uiapi.Actor, id string) (uiapi.GrantRevoked, error) {
	g, err := b.grantsOn()
	if err != nil {
		return uiapi.GrantRevoked{}, err
	}
	b.grantMu.Lock()
	defer b.grantMu.Unlock()
	gone, err := g.Service.Revoke(id)
	if err != nil {
		return uiapi.GrantRevoked{}, grantFailure(err)
	}
	return uiapi.GrantRevoked{Revoked: gone.ID, GraceExpires: graceOf(who)}, nil
}

// shortGrantID is the form of an id that a proof prompt shows.
func shortGrantID(id string) string {
	if len(id) > 7 {
		return id[:7]
	}
	return id
}

// grantFailure turns an error of the grant service into an API error. The
// message holds no path, the code says what to fix.
func grantFailure(err error) error {
	var se *grant.ScopeError
	var ge *grant.GlobError
	var ee *grant.ExpiryError
	switch {
	case errors.As(err, &se):
		return reasoned(uiapi.CodeRefused, "this folder cannot be the scope of a grant", se.Reason)
	case errors.As(err, &ge):
		return reasoned(uiapi.CodeBadRequest, "a glob is refused", ge.Reason)
	case errors.As(err, &ee):
		return reasoned(uiapi.CodeBadRequest, "the lifetime is out of bounds", "lifetime")
	case errors.Is(err, grant.ErrNotFound):
		return uiapi.Fail(uiapi.CodeNotFound, "no grant has this id")
	case errors.Is(err, grant.ErrAmbiguous):
		return uiapi.Fail(uiapi.CodeBadRequest, "this id starts more than one grant")
	case errors.Is(err, grant.ErrFull):
		return uiapi.Fail(uiapi.CodeConflict, "too many grants are stored, revoke some first")
	case errors.Is(err, grant.ErrForever), errors.Is(err, grant.ErrExpired), errors.Is(err, grant.ErrAtLimit):
		return reasoned(uiapi.CodeConflict, "this grant cannot be extended", extendReason(err))
	case errors.Is(err, grant.ErrCorrupt):
		return uiapi.Fail(uiapi.CodeRefused, "the grants file cannot be trusted")
	case errors.Is(err, app.ErrGrantNotConfirmed), errors.Is(err, app.ErrGrantNeedsTerminal):
		return uiapi.Fail(uiapi.CodeBadRequest, "the forever grant was not confirmed")
	}
	return uiapi.Fail(uiapi.CodeUnavailable, "the grants file could not be changed")
}

func extendReason(err error) string {
	switch {
	case errors.Is(err, grant.ErrForever):
		return "forever"
	case errors.Is(err, grant.ErrExpired):
		return "expired"
	}
	return "at_limit"
}

// reasoned is an error with a machine reason in its details.
func reasoned(code, msg, reason string) *uiapi.Error {
	e := uiapi.Fail(code, msg)
	e.Details = map[string]any{"reason": reason}
	return e
}
