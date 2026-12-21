package policy

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// credentialRule fires when a command or tool reads a credential path or runs
// a command that prints secrets, using the catalogue of internal/secrets.
// Weak evidence (match.Low) is reported as allow with the capability set, so
// it only matters under taint.
type credentialRule struct {
	ruleMeta
	commands bool
	// categories limits the rule to these catalogue categories, empty for all.
	categories []string
}

func credentialPlaceholders() []string { return []string{"cmd", "path", "why", "category", "name"} }

func buildCredentialRule(spec *RuleSpec, d *deps) (Rule, error) {
	if spec.Verdict == Allow {
		return nil, errors.New("a credential rule must ask or deny")
	}
	meta, err := newMeta(spec, d, credentialPlaceholders())
	if err != nil {
		return nil, err
	}
	if spec.Check != "" && spec.Check != "path" && spec.Check != "command" {
		return nil, fmt.Errorf("unknown credential check %q", spec.Check)
	}
	if len(spec.CategoriesAny) > 0 && spec.Check == "command" {
		return nil, errors.New("categories_any applies to path checks only")
	}
	return &credentialRule{ruleMeta: meta, commands: spec.Check == "command", categories: spec.CategoriesAny}, nil
}

// credHit is one credential finding.
type credHit struct {
	path string
	m    CredentialMatch
}

// Evaluate implements [Rule].
func (r *credentialRule) Evaluate(u *unit) Outcome {
	hit, ok := findCredential(u, r.commands, r.categories)
	if !ok {
		return Outcome{}
	}
	o := r.outcome(func(name string) string {
		switch name {
		case "cmd":
			return u.commandName()
		case "path":
			return hit.path
		case "why":
			return hit.m.Why
		case "category":
			return hit.m.Category
		case "name":
			return hit.m.Rule
		default:
			return ""
		}
	})
	if hit.m.Low {
		o.Verdict = Allow
	}
	return o
}

// findCredential returns the first credential read of the unit, or with
// commands set, whether the command prints secrets. A hit that is not low
// evidence wins over an earlier low one.
func findCredential(u *unit, commands bool, categories []string) (credHit, bool) {
	var hits []credHit
	if commands {
		hits = commandHits(u)
	} else {
		if !u.pathCredsDone {
			u.pathCreds, u.pathCredsDone = pathHits(u), true
		}
		hits = slices.Clone(u.pathCreds)
	}
	if len(categories) > 0 {
		hits = slices.DeleteFunc(hits, func(h credHit) bool {
			return h.m.Low || h.m.Ambiguous || !inCategories(categories, h.m)
		})
	}
	for _, h := range hits {
		if !h.m.Low {
			return h, true
		}
	}
	if len(hits) > 0 {
		return hits[0], true
	}
	return credHit{}, false
}

func pathHits(u *unit) []credHit {
	var hits []credHit
	for _, a := range u.accesses() {
		if a.write {
			continue
		}
		if m, ok := credentialOf(a.path, u); ok {
			if m.Rule == toolResultsRule && u.env.ownToolResults(a.path) {
				continue
			}
			if m.Rule == sessionRule && u.env.ownTaskOutput(a.path) {
				continue
			}
			hits = append(hits, credHit{path: a.path, m: m})
		}
	}
	return hits
}

func commandHits(u *unit) []credHit {
	if u.kind != unitCommand {
		return nil
	}
	if u.an != nil && u.data.countsOnly(u.an, u.index) {
		return nil
	}
	if u.an != nil && u.data.namesOnly(u.an, u.index) {
		return nil
	}
	name, args := u.cmd.Name, u.cmd.Args
	if u.an != nil {
		if v, ok := u.data.filteredVariable(u.an, u.index); ok {
			name, args = "printenv", []string{v}
		}
	}
	if m, ok := u.creds.Command(name, args); ok {
		return []credHit{{path: u.cmd.Name, m: m}}
	}
	return nil
}

// credentialOf checks the path as written and in its resolved forms.
func credentialOf(p string, u *unit) (CredentialMatch, bool) {
	if strings.ContainsAny(p, "*?[") && harmlessGlob(u.data.f.HarmlessGlobs, p) {
		return CredentialMatch{}, false
	}
	if m, ok := u.creds.Path(p, u.env.home); ok {
		return m, true
	}
	for _, v := range u.env.variants(p) {
		if v == p {
			continue
		}
		if m, ok := u.creds.Path(v, u.env.home); ok {
			return m, true
		}
	}
	if tail, ok := dynamicTail(p); ok {
		// A path that starts with an expansion the guard cannot resolve
		// ("$(echo ~)/.aws/credentials") is judged by its literal tail under
		// the home directory, where a credential store lies.
		return u.creds.Path("~"+tail, u.env.home)
	}
	return CredentialMatch{}, false
}

// dynamicTail returns the literal part of a path after its last command
// substitution or variable, when that part starts with a slash.
func dynamicTail(p string) (string, bool) {
	if !strings.ContainsAny(p, "$`") {
		return "", false
	}
	end := -1
	for i := 0; i < len(p); i++ {
		switch p[i] {
		case ')', '}', '`':
			end = i
		}
	}
	if end < 0 {
		// "$VAR/.ssh/id_rsa": the variable name ends at the first slash.
		if i := strings.IndexByte(p, '/'); i > 0 && strings.HasPrefix(p, "$") {
			end = i - 1
		} else {
			return "", false
		}
	}
	tail := p[end+1:]
	if !strings.HasPrefix(tail, "/") || strings.ContainsAny(tail, "$`") {
		return "", false
	}
	return tail, true
}

// inCategories reports whether a hit belongs to one of the listed catalogue
// categories or rule ids.
func inCategories(categories []string, m CredentialMatch) bool {
	return slices.Contains(categories, m.Category) || slices.Contains(categories, m.Rule)
}

// harmlessGlob reports a glob that names only ordinary source or build files.
// A brace group at the end ("*.{ts,tsx}") is harmless when each of its
// alternatives is.
func harmlessGlob(harmless []string, p string) bool {
	if anyWild(harmless, p) {
		return true
	}
	open := strings.LastIndexByte(p, '{')
	if open < 0 || !strings.HasSuffix(p, "}") || strings.Contains(p[open:], "{{") {
		return false
	}
	alts := strings.Split(p[open+1:len(p)-1], ",")
	if len(alts) < 2 {
		return false
	}
	for _, a := range alts {
		if strings.ContainsAny(a, "{}/") || !anyWild(harmless, p[:open]+a) {
			return false
		}
	}
	return true
}
