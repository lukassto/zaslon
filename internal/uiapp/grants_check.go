package uiapp

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/lukassto/zaslon/internal/grant"
	"github.com/lukassto/zaslon/internal/uiapi"
)

// CheckGrant judges a grant with the same service as the command line, piece by
// piece, so the page can say what is wrong with each. It writes nothing.
func (b *Backend) CheckGrant(_ context.Context, in uiapi.GrantCheck) (uiapi.GrantCheckResult, error) {
	g, err := b.grantsOn()
	if err != nil {
		return uiapi.GrantCheckResult{}, err
	}
	cfg := g.Service.Config
	res := uiapi.GrantCheckResult{Globs: []uiapi.GrantGlobCheck{}, Broad: []string{}, Lowers: []string{}, Rules: cfg.RuleIDs(), Forever: in.Forever}
	res.Scope = g.checkScope(in.Under)
	clean := g.checkGlobs(in.Globs, &res)
	res.Broad = append(res.Broad, grant.BroadGlobs(clean)...)
	if !in.Forever {
		ttl, err := cfg.ClampExpiry(time.Duration(in.ForSeconds) * time.Second)
		var ee *grant.ExpiryError
		switch {
		case errors.As(err, &ee):
			res.LifetimeReason = "too_long"
			if time.Duration(in.ForSeconds)*time.Second < ee.Min {
				res.LifetimeReason = "too_short"
			}
		default:
			res.Expires = g.Service.Now().UTC().Add(ttl).Format(time.RFC3339)
		}
	}
	res.Lowers = g.lowersOf(grant.Grant{Scope: grant.Scope{Dir: scopeDirOrSample(res.Scope)}, Globs: clean, Rules: cfg.RuleIDs()})
	res.OK = res.Scope.Reason == "" && res.GlobsIssue == "" && res.LifetimeReason == "" && !slices.ContainsFunc(res.Globs, func(c uiapi.GrantGlobCheck) bool { return c.Reason != "" })
	return res, nil
}

// scopeDirOrSample is the folder the lowers are worked out in: a sample when the real one is refused.
func scopeDirOrSample(s uiapi.GrantScopeCheck) string {
	if s.Dir != "" {
		return s.Dir
	}
	return "/scope"
}

func (g *GrantsDeps) checkScope(under string) uiapi.GrantScopeCheck {
	sc, err := g.Service.Config.ResolveScope(g.untilde(strings.TrimSpace(under)), g.Service.Scope)
	var se *grant.ScopeError
	if errors.As(err, &se) {
		return uiapi.GrantScopeCheck{Reason: se.Reason}
	}
	if err != nil {
		return uiapi.GrantScopeCheck{Reason: grant.ScopeMissing}
	}
	res := uiapi.GrantScopeCheck{Display: g.tilde(sc.Dir), Dir: sc.Dir}
	res.Projects = g.projectsBelow(sc.Dir)
	res.Wide = res.Projects >= wideProjects
	return res
}

// wideProjects is how many git projects below a folder make a grant there
// wide enough to warn about.
const (
	wideProjects = 2
	scanMax      = 200
)

// projectsBelow counts the direct subfolders that hold a .git entry.
func (g *GrantsDeps) projectsBelow(dir string) int {
	if g.Entries == nil {
		return 0
	}
	n := 0
	for i, name := range g.Entries(dir) {
		if i >= scanMax {
			break
		}
		if slices.Contains(g.Entries(strings.TrimSuffix(dir, "/")+"/"+name), ".git") {
			n++
		}
	}
	return n
}

// checkGlobs checks each glob alone, so the page can mark the one that is wrong.
func (g *GrantsDeps) checkGlobs(globs []string, res *uiapi.GrantCheckResult) []string {
	cfg := g.Service.Config
	var clean []string
	switch {
	case len(globs) == 0:
		res.GlobsIssue = grant.GlobNone
	case len(globs) > cfg.Globs.Max:
		res.GlobsIssue = grant.GlobCount
	}
	for _, raw := range globs {
		one, err := cfg.CheckGlobs([]string{raw}, false)
		c := uiapi.GrantGlobCheck{Glob: raw}
		var ge *grant.GlobError
		switch {
		case errors.As(err, &ge):
			c.Reason = ge.Reason
		case err != nil:
			c.Reason = grant.GlobSyntax
		case slices.Contains(clean, one[0]):
			c.Reason = "duplicate"
		default:
			clean = append(clean, one[0])
			c.Glob = one[0]
		}
		res.Globs = append(res.Globs, c)
	}
	return clean
}
