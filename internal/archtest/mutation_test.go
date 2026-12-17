package archtest

import (
	"slices"
	"strings"
	"testing"
)

const mod = "example.test/z"

// syntheticRules is a small architecture: leaf < domain < app < cmd, with a
// network update package and a hook path.
func syntheticRules() rules {
	return rules{
		Module: mod,
		Layers: []string{"leaf", "domain", "app", "cli", "cmd"},
		Packages: map[string]groupRule{
			"internal/leaf":   {Layer: "leaf"},
			"internal/domain": {Layer: "domain", MayImport: []string{"internal/leaf"}},
			"internal/update": {Layer: "app"},
			"internal/app":    {Layer: "app", MayImport: []string{"internal/domain", "internal/leaf"}},
			"internal/cli":    {Layer: "cli", MayImport: []string{"internal/app", "internal/update"}},
			"cmd":             {Layer: "cmd", MayImport: []string{anyGroup}},
		},
		Rules: ruleSet{
			NoImporters: []string{"cmd"},
			Network: networkRule{
				Forbidden:        []string{"net", "net/http", "crypto/tls"},
				HookPath:         []string{"internal/leaf", "internal/domain", "internal/app"},
				NetworkAny:       []string{"internal/update", "cmd"},
				NetworkViaUpdate: []string{"internal/cli"},
				UpdatePackage:    "internal/update",
			},
		},
	}
}

// cleanGraph is a graph that satisfies syntheticRules.
func cleanGraph() graph {
	return graph{
		mod + "/internal/leaf":   {"fmt"},
		mod + "/internal/domain": {mod + "/internal/leaf"},
		mod + "/internal/app":    {mod + "/internal/domain"},
		mod + "/internal/update": {"net/http"},
		mod + "/internal/cli":    {mod + "/internal/app", mod + "/internal/update"},
		mod + "/cmd/z":           {mod + "/internal/cli", "net/http"},
		"net/http":               {"crypto/tls", "net"},
		"crypto/tls":             {"crypto/x509"},
		"crypto/x509":            {"net"},
		"net":                    {},
		"fmt":                    {},
	}
}

func TestCheckersAcceptCleanGraph(t *testing.T) {
	t.Parallel()
	r, g := syntheticRules(), cleanGraph()
	if v := r.validate(); len(v) > 0 {
		t.Fatalf("synthetic rules invalid: %v", v)
	}
	for name, got := range map[string][]string{
		"layers":    checkLayers(g, r),
		"hook path": checkHookPath(g, r),
		"reachers":  checkNetworkReachers(g, r),
	} {
		if len(got) > 0 {
			t.Errorf("%s: clean graph reported %v", name, got)
		}
	}
	if !hasForbidden(g, r) {
		t.Error("hasForbidden missed net/http in the clean graph")
	}
}

// TestCheckersCatchViolations proves the checkers: each mutation adds one bad
// edge to the clean graph and must produce exactly the expected rule.
func TestCheckersCatchViolations(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		mutate func(g graph)
		check  func(graph, rules) []string
		want   []string
	}{
		{
			"upward import", func(g graph) { g[mod+"/internal/leaf"] = append(g[mod+"/internal/leaf"], mod+"/internal/app") },
			checkLayers,
			[]string{"rule layer_order", "leaf -> internal/app"},
		},
		{
			"same layer import", func(g graph) { g[mod+"/internal/app"] = append(g[mod+"/internal/app"], mod+"/internal/update") },
			checkLayers,
			[]string{"rule layer_order"},
		},
		{
			"import of cmd", func(g graph) { g[mod+"/internal/cli"] = append(g[mod+"/internal/cli"], mod+"/cmd/z") },
			checkLayers,
			[]string{"rule no_importers", "internal/cli -> cmd/z"},
		},
		{
			"testing in prod", func(g graph) { g[mod+"/internal/leaf"] = append(g[mod+"/internal/leaf"], "testing") },
			checkLayers,
			[]string{"rule no_testing_in_prod", "internal/leaf"},
		},
		{
			"new package without entry", func(g graph) { g[mod+"/internal/newpkg"] = nil },
			checkLayers,
			[]string{"rule unknown_package", "internal/newpkg"},
		},
		{
			"entry without package", func(g graph) { delete(g, mod+"/internal/domain"); delete(g, mod+"/internal/app") },
			checkLayers,
			[]string{"rule stale_entry", "internal/domain"},
		},
		{
			"direct network on hook path", func(g graph) { g[mod+"/internal/leaf"] = append(g[mod+"/internal/leaf"], "net") },
			checkHookPath,
			[]string{"rule hook_path_no_network", "internal/leaf -> net"},
		},
		{"transitive network on hook path", func(g graph) {
			g["example.com/dep"] = []string{"crypto/x509"}
			g[mod+"/internal/domain"] = append(g[mod+"/internal/domain"], "example.com/dep")
		}, checkHookPath, []string{"rule hook_path_no_network", "internal/domain -> example.com/dep -> crypto/x509 -> net"}},
		{
			"cli reaches network directly", func(g graph) { g[mod+"/internal/cli"] = append(g[mod+"/internal/cli"], "net/http") },
			checkNetworkReachers,
			[]string{"rule network_only_in_update", "internal/cli -> net/http"},
		},
		{"cli reaches network through a dependency", func(g graph) {
			g["example.com/dep"] = []string{"net"}
			g[mod+"/internal/cli"] = append(g[mod+"/internal/cli"], "example.com/dep")
		}, checkNetworkReachers, []string{"rule network_only_in_update", "example.com/dep -> net"}},
		{
			"unlisted group reaches network", func(g graph) { g[mod+"/internal/domain"] = append(g[mod+"/internal/domain"], "net/http") },
			checkNetworkReachers,
			[]string{"rule network_only_in_update", "internal/domain -> net/http"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r, g := syntheticRules(), cleanGraph()
			tt.mutate(g)
			got := strings.Join(tt.check(g, r), "\n")
			for _, w := range tt.want {
				if !strings.Contains(got, w) {
					t.Errorf("violation output lacks %q:\n%s", w, got)
				}
			}
		})
	}
}

func TestMayImportIsEnforced(t *testing.T) {
	t.Parallel()
	r, g := syntheticRules(), cleanGraph()
	// domain lists only leaf. A lower layer that is not listed must still fail.
	r.Packages["internal/domain"] = groupRule{Layer: "domain"}
	got := checkLayers(g, r)
	if !slices.ContainsFunc(got, func(s string) bool { return strings.Contains(s, "rule may_import") }) {
		t.Errorf("expected a may_import violation, got %v", got)
	}
}

func TestValidateCatchesBrokenRules(t *testing.T) {
	t.Parallel()
	r := syntheticRules()
	r.Packages["internal/leaf"] = groupRule{Layer: "nope"}
	r.Packages["internal/domain"] = groupRule{Layer: "domain", MayImport: []string{"internal/app", "internal/gone"}}
	r.Rules.NoImporters = []string{"internal/missing"}
	got := strings.Join(r.validate(), "\n")
	for _, w := range []string{"unknown layer", "not a lower layer", "unknown group internal/gone", "unknown group \"internal/missing\""} {
		if !strings.Contains(got, w) {
			t.Errorf("validate output lacks %q:\n%s", w, got)
		}
	}
}

func TestParseRulesRejectsUnknownKeys(t *testing.T) {
	t.Parallel()
	if _, err := parseRules([]byte("module: x\nsurprise: true\n")); err == nil {
		t.Error("an unknown key must be an error")
	}
}

func TestGroupOf(t *testing.T) {
	t.Parallel()
	tests := []struct {
		in, want string
		ok       bool
	}{
		{mod + "/internal/secrets/internal/spec", "internal/secrets", true},
		{mod + "/internal/hook", "internal/hook", true},
		{mod + "/cmd/z", "cmd", true},
		{mod + "/tools", "", false},
		{"net/http", "", false},
	}
	for _, tt := range tests {
		got, ok := groupOf(mod, tt.in)
		if got != tt.want || ok != tt.ok {
			t.Errorf("groupOf(%q) = %q, %v; want %q, %v", tt.in, got, ok, tt.want, tt.ok)
		}
	}
}

func TestHookBinaryCheck(t *testing.T) {
	t.Parallel()
	r, g := syntheticRules(), cleanGraph()
	r.Packages["internal/dash"] = groupRule{Layer: "cli", MayImport: []string{"internal/app"}}
	r.Rules.UIOnly, r.Rules.HookBinary = []string{"internal/dash"}, "cmd/z"
	g[mod+"/internal/dash"] = []string{mod + "/internal/app"}
	if got := checkHookBinary(g, r); len(got) != 0 {
		t.Fatalf("a clean graph reported %v", got)
	}
	g[mod+"/internal/cli"] = append(g[mod+"/internal/cli"], mod+"/internal/dash")
	got := strings.Join(checkHookBinary(g, r), "\n")
	if !strings.Contains(got, "rule hook_binary_no_ui") || !strings.Contains(got, "cmd/z -> internal/cli -> internal/dash") {
		t.Fatalf("the hook binary linking the dashboard was not reported:\n%s", got)
	}
}
