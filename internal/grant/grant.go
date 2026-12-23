package grant

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/lukassto/zaslon/internal/slashpath"
)

// Scope is the directory a grant holds below. Dir is the absolute path as the
// person gave it and Real the same path with links resolved: a write is judged
// in both forms, so a link into the scope never moves a write out of it.
type Scope struct {
	Dir  string `json:"dir"`
	Real string `json:"real,omitempty"`
}

// Grant is one scoped, time-limited owner grant.
type Grant struct {
	ID    string `json:"id"`
	Scope Scope  `json:"scope"`
	// Globs are the path patterns, relative to any directory below the scope.
	Globs []string `json:"globs"`
	// Rules are the rules the grant relaxes. The rules that the configuration
	// lists now limit it further, a rule that left the list relaxes nothing.
	Rules []string `json:"rules"`
	// Created and Expires are UTC, RFC 3339. A forever grant has no Expires.
	Created string `json:"created"`
	Expires string `json:"expires,omitempty"`
	Forever bool   `json:"forever,omitempty"`
	// Kind is empty for a path grant and [KindCommand] for a command grant.
	// The three fields below belong to a command grant only. A command grant
	// has no globs, its Scope is the project it holds in and Rules names the
	// one rule whose ask it lowers.
	Kind string `json:"kind,omitempty"`
	// Pattern is a shape (see internal/approval) or, with Exact, one command.
	Pattern string `json:"pattern,omitempty"`
	Exact   bool   `json:"exact,omitempty"`
}

// KindCommand is the [Grant.Kind] of a command grant.
const KindCommand = "command"

// IsCommand says whether the grant is a command grant.
func (g Grant) IsCommand() bool { return g.Kind == KindCommand }

// ExpiresAt parses Expires. The second result is false for a forever grant and
// for a value that does not parse.
func (g Grant) ExpiresAt() (time.Time, bool) {
	t, err := time.Parse(time.RFC3339, g.Expires)
	return t, err == nil
}

// Active says whether the grant is in force at now. A value that does not parse
// is not in force.
func (g Grant) Active(now time.Time) bool {
	if g.Forever {
		return g.Expires == ""
	}
	t, ok := g.ExpiresAt()
	return ok && now.Before(t)
}

// makeID is the id of a grant: a hash of everything that gives it meaning, so
// a changed field no longer matches its id and the file is refused.
func makeID(g Grant, n int) string {
	parts := []string{g.Scope.Dir, g.Scope.Real, strings.Join(g.Globs, "\x01"), strings.Join(g.Rules, "\x01"), g.Created, g.Expires}
	if g.Forever {
		parts = append(parts, "forever")
	}
	if g.IsCommand() { // a path grant keeps the id it always had
		parts = append(parts, g.Kind, g.Pattern, strconv.FormatBool(g.Exact))
	}
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:])[:n]
}

// Covers says whether the grant covers a write to a path. forms are the
// spellings of the path the guard checks: as written and with links resolved.
// Every one of them must be absolute, lie below the scope (the directory
// itself does not count) and match a glob, and with only set also one of its
// patterns. A write that one form puts outside the scope is not covered.
func (g Grant) Covers(forms, only []string, fold bool) bool {
	if len(forms) == 0 {
		return false
	}
	for _, f := range forms {
		segs, ok := g.below(f, fold)
		if !ok || !anyGlob(g.Globs, segs, fold) || (len(only) > 0 && !anyGlob(only, segs, fold)) {
			return false
		}
	}
	return true
}

// below returns the segments of p under the scope, in either form of it.
func (g Grant) below(p string, fold bool) ([]string, bool) {
	if !slashpath.Rooted(p) {
		return nil, false
	}
	p, _ = slashpath.Resolve(p, "", "")
	for _, base := range []string{g.Scope.Dir, g.Scope.Real} {
		if base == "" {
			continue
		}
		b, _ := slashpath.Resolve(base, "", "")
		if fold {
			p, b = strings.ToLower(p), strings.ToLower(b)
		}
		rest, ok := strings.CutPrefix(p, strings.TrimSuffix(b, "/")+"/")
		if ok && rest != "" {
			return strings.Split(rest, "/"), true
		}
	}
	return nil, false
}

func anyGlob(globs, segs []string, fold bool) bool {
	return slices.ContainsFunc(globs, func(g string) bool { return matchesSuffix(g, segs, fold) })
}
