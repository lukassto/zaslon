package archtest

import (
	"fmt"
	"slices"
	"strings"
)

// short removes the module prefix so messages stay readable.
func (r rules) short(p string) string {
	return strings.TrimPrefix(p, r.Module+"/")
}

func (r rules) shortChain(c []string) string {
	parts := make([]string, len(c))
	for i, p := range c {
		parts[i] = r.short(p)
	}
	return strings.Join(parts, " -> ")
}

// checkLayers returns one message per violated layering rule: a package with
// no entry, an entry without a package, an import against the layer order, an
// import that is not in may_import, an import of a group nobody may import and
// a production import of "testing".
func checkLayers(g graph, r rules) []string {
	var out []string
	seen := map[string]bool{}
	for _, p := range g.ownPackages(r.Module) {
		grp, _ := groupOf(r.Module, p)
		seen[grp] = true
		entry, known := r.Packages[grp]
		if !known {
			out = append(out, fmt.Sprintf("rule unknown_package: %s belongs to %s, which has no entry in internal/archtest/data/layers.yml: choose a layer and may_import", r.short(p), grp))
			continue
		}
		out = append(out, r.checkImports(g, p, grp, entry)...)
		if slices.Contains(g[p], "testing") && !slices.Contains(r.Rules.TestingAllowed, grp) {
			out = append(out, fmt.Sprintf("rule no_testing_in_prod: %s imports \"testing\" in a non-test file", r.short(p)))
		}
	}
	for _, grp := range sortedKeys(r.Packages) {
		if !seen[grp] {
			out = append(out, fmt.Sprintf("rule stale_entry: layers.yml lists %s but no such package exists: remove the entry", grp))
		}
	}
	return slices.Compact(out)
}

func (r rules) checkImports(g graph, p, grp string, entry groupRule) []string {
	var out []string
	for _, imp := range g[p] {
		target, ok := groupOf(r.Module, imp)
		if !ok || target == grp {
			continue
		}
		edge := fmt.Sprintf("%s -> %s", r.short(p), r.short(imp))
		if slices.Contains(r.Rules.NoImporters, target) {
			out = append(out, fmt.Sprintf("rule no_importers: %s: nothing may import %s", edge, target))
			continue
		}
		te, known := r.Packages[target]
		if !known {
			continue // reported as unknown_package for the imported package itself
		}
		if r.rank(te.Layer) >= r.rank(entry.Layer) {
			out = append(out, fmt.Sprintf("rule layer_order: %s: layer %s (%s) may not import layer %s (%s), dependencies only point down",
				edge, entry.Layer, grp, te.Layer, target))
			continue
		}
		if !slices.Contains(entry.MayImport, anyGroup) && !slices.Contains(entry.MayImport, target) {
			out = append(out, fmt.Sprintf("rule may_import: %s: %s does not list %s in may_import", edge, grp, target))
		}
	}
	return out
}

func set(items []string) map[string]bool {
	m := make(map[string]bool, len(items))
	for _, i := range items {
		m[i] = true
	}
	return m
}

// checkHookPath returns a violation with the full import chain for every
// package of a hook path group that reaches a forbidden network package.
func checkHookPath(g graph, r rules) []string {
	var out []string
	forbidden := set(r.Rules.Network.Forbidden)
	hook := set(r.Rules.Network.HookPath)
	for _, p := range g.ownPackages(r.Module) {
		grp, _ := groupOf(r.Module, p)
		if !hook[grp] {
			continue
		}
		if c := g.findPath(p, forbidden, nil); c != nil {
			out = append(out, fmt.Sprintf("rule hook_path_no_network: %s is on the hook path and reaches %s: %s",
				r.short(p), c[len(c)-1], r.shortChain(c)))
		}
	}
	return out
}

// checkNetworkReachers is the claim the other way round. It looks at every
// package of the module and lists those that reach the network although they
// are not allowed to: a group in network_via_update may reach it only through
// the update package, any other group not at all.
func checkNetworkReachers(g graph, r rules) []string {
	var out []string
	n := r.Rules.Network
	forbidden := set(n.Forbidden)
	updateBlocked := func(p string) bool {
		grp, ok := groupOf(r.Module, p)
		return ok && grp == n.UpdatePackage
	}
	for _, p := range g.ownPackages(r.Module) {
		grp, _ := groupOf(r.Module, p)
		var blocked func(string) bool
		switch {
		case slices.Contains(n.NetworkAny, grp):
			continue
		case slices.Contains(n.NetworkViaUpdate, grp):
			blocked = updateBlocked
		}
		if c := g.findPath(p, forbidden, blocked); c != nil {
			out = append(out, fmt.Sprintf("rule network_only_in_update: %s reaches %s without going through %s: %s",
				r.short(p), c[len(c)-1], n.UpdatePackage, r.shortChain(c)))
		}
	}
	return out
}

// hasForbidden reports whether the graph contains any forbidden network package
// at all. If it does not, the loader or the rule is broken and the network
// checks would pass for the wrong reason.
func hasForbidden(g graph, r rules) bool {
	for _, f := range r.Rules.Network.Forbidden {
		if _, ok := g[f]; ok {
			return true
		}
	}
	return false
}

// checkHookBinary returns a violation with the import chain when the hook
// binary links a package of the dashboard. The dashboard listens on a socket,
// the hook binary must never carry that code.
func checkHookBinary(g graph, r rules) []string {
	if r.Rules.HookBinary == "" {
		return nil
	}
	targets := map[string]bool{}
	for _, p := range g.ownPackages(r.Module) {
		if grp, _ := groupOf(r.Module, p); slices.Contains(r.Rules.UIOnly, grp) {
			targets[p] = true
		}
	}
	start := r.Module + "/" + r.Rules.HookBinary
	if c := g.findPath(start, targets, nil); c != nil {
		return []string{fmt.Sprintf("rule hook_binary_no_ui: %s links the dashboard: %s", r.Rules.HookBinary, r.shortChain(c))}
	}
	return nil
}
