package archtest

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"
)

var (
	realOnce  sync.Once
	realGraph graph
	errReal   error
)

// loadReal loads the graph of the repository once per test binary.
func loadReal(t *testing.T) (graph, rules) {
	t.Helper()
	r, err := parseRules(layersYAML)
	if err != nil {
		t.Fatal(err)
	}
	realOnce.Do(func() {
		var root string
		if root, errReal = repoRoot(); errReal != nil {
			return
		}
		realGraph, errReal = loadGraph(context.Background(), root)
	})
	if errReal != nil {
		t.Fatalf("cannot load the import graph: %v", errReal)
	}
	return realGraph, r
}

func report(t *testing.T, violations []string) {
	t.Helper()
	if len(violations) > 0 {
		t.Errorf("%d architecture violation(s):\n  %s", len(violations), strings.Join(violations, "\n  "))
	}
}

func TestRulesFileIsConsistent(t *testing.T) {
	t.Parallel()
	r, err := parseRules(layersYAML)
	if err != nil {
		t.Fatal(err)
	}
	report(t, r.validate())
}

// TestLayers checks the layer order, the may_import lists, the rule that
// nothing imports cmd, the ban on "testing" in production files, and that every
// package under internal/ has an entry in layers.yml.
func TestLayers(t *testing.T) {
	t.Parallel()
	g, r := loadReal(t)
	report(t, checkLayers(g, r))
}

// TestHookPathHasNoNetwork asserts that no package on the hook evaluation path
// depends on net, net/http, crypto/tls or any package that imports them.
func TestHookPathHasNoNetwork(t *testing.T) {
	t.Parallel()
	g, r := loadReal(t)
	if !hasForbidden(g, r) {
		t.Fatal("no network package in the graph at all: the loader or rules.network.forbidden is broken")
	}
	report(t, checkHookPath(g, r))
}

// TestNetworkOnlyThroughUpdate checks the claim the other way round: starting
// from every package of the module, only the update package and the
// composition root reach the network on their own.
//
// Limit: internal/cli is one package that wires the hook command and the
// update command, so the hook files cannot be isolated from the update wiring.
// For cli the test asserts that it reaches the network only through
// internal/update. The stronger property, no network at all, is asserted for
// the hook path packages in TestHookPathHasNoNetwork.
func TestNetworkOnlyThroughUpdate(t *testing.T) {
	t.Parallel()
	g, r := loadReal(t)
	report(t, checkNetworkReachers(g, r))
}

// TestHookBinaryHasNoDashboard asserts that cmd/zaslon does not link the
// dashboard server, its index or its backend, not even transitively.
func TestHookBinaryHasNoDashboard(t *testing.T) {
	t.Parallel()
	g, r := loadReal(t)
	if _, ok := g[r.Module+"/"+r.Rules.HookBinary]; !ok {
		t.Fatalf("%s is not in the graph", r.Rules.HookBinary)
	}
	report(t, checkHookBinary(g, r))
}

// TestNotifySenderIsTheOnlyNotificationNetworkCode pins the split of the remote
// notifications: the outbox and the channels (internal/notify) are on the hook
// path and so have no network code, and the one package that sends is not on
// it. The hook may queue an event, it can never send one.
func TestNotifySenderIsTheOnlyNotificationNetworkCode(t *testing.T) {
	t.Parallel()
	g, r := loadReal(t)
	n := r.Rules.Network
	for _, pkg := range []string{"internal/notify"} {
		if !slices.Contains(n.HookPath, pkg) {
			t.Errorf("%s must be on the hook path list", pkg)
		}
	}
	if slices.Contains(n.HookPath, "internal/notifysend") || !slices.Contains(n.NetworkAny, "internal/notifysend") {
		t.Error("internal/notifysend carries the network code and must not be on the hook path list")
	}
	sender := r.Module + "/internal/notifysend"
	if c := g.findPath(sender, set(n.Forbidden), nil); c == nil {
		t.Error("internal/notifysend reaches no network package: the check that it is the sender proves nothing")
	}
	for _, p := range g.ownPackages(r.Module) {
		if grp, _ := groupOf(r.Module, p); grp == "internal/notifysend" {
			continue
		}
		for _, imp := range g[p] {
			if imp == sender && !strings.HasPrefix(p, r.Module+"/cmd") {
				t.Errorf("%s imports internal/notifysend: only the composition root may", r.short(p))
			}
		}
	}
}
