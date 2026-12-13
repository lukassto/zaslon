package archtest

import (
	"context"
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
