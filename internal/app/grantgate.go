package app

import (
	"sync"
	"time"

	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/grant"
	"github.com/lukassto/zaslon/internal/policy"
)

// GrantSource lists the grants. [grant.Store] satisfies it.
type GrantSource interface {
	List() ([]grant.Grant, error)
}

// GrantUse says that a grant let a write pass a rule. It holds ids and a hash,
// never the path.
type GrantUse struct {
	Grant, Rule, PathSHA256 string
}

// GrantGate is the [policy.GrantChecker] of the hook. It reads the grants file
// at most once, and only when a rule that a grant may relax hits a write, so
// calls that no such rule matches never touch the file. A file that cannot be
// read or trusted means no grant: the answer is false and the problem is
// reported once.
type GrantGate struct {
	Config grant.Config
	Source GrantSource
	Now    func() time.Time
	// OnUse is told once per grant, rule and path of this process. Nil means
	// uses are not recorded. It must not change the answer.
	OnUse func(GrantUse)
	// OnError receives the reason the grants could not be read. Nil drops it.
	OnError func(error)

	mu   sync.Mutex
	done bool
	list []grant.Grant
	seen map[GrantUse]struct{}
}

var _ policy.GrantChecker = (*GrantGate)(nil)

// Covers implements [policy.GrantChecker].
func (g *GrantGate) Covers(rule string, forms []string, fold bool) bool {
	if g == nil || g.Source == nil || g.Now == nil || len(forms) == 0 {
		return false
	}
	if _, ok := g.Config.RuleByID(rule); !ok {
		return false
	}
	found, ok := g.Config.Match(g.grants(), rule, forms, fold, g.Now())
	if ok {
		g.used(GrantUse{Grant: found.ID, Rule: rule, PathSHA256: audit.HashInput([]byte(forms[0]))})
	}
	return ok
}

// grants reads the file once.
func (g *GrantGate) grants() []grant.Grant {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.done {
		return g.list
	}
	g.done = true
	list, err := g.Source.List()
	if err != nil {
		if g.OnError != nil {
			g.OnError(err)
		}
		return nil
	}
	g.list = list
	return list
}

func (g *GrantGate) used(u GrantUse) {
	g.mu.Lock()
	_, dup := g.seen[u]
	if g.seen == nil {
		g.seen = map[GrantUse]struct{}{}
	}
	g.seen[u] = struct{}{}
	g.mu.Unlock()
	if !dup && g.OnUse != nil {
		g.OnUse(u)
	}
}
