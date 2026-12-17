package archtest

import (
	"bytes"
	_ "embed"
	"fmt"
	"slices"
	"sort"

	"go.yaml.in/yaml/v3"
)

//go:embed data/layers.yml
var layersYAML []byte

// anyGroup in a may_import list allows every group of a lower layer.
const anyGroup = "*"

// rules is the decoded data/layers.yml.
type rules struct {
	Module   string               `yaml:"module"`
	Layers   []string             `yaml:"layers"`
	Packages map[string]groupRule `yaml:"packages"`
	Rules    ruleSet              `yaml:"rules"`
}

// groupRule is the entry of one group: internal/<name> or cmd.
type groupRule struct {
	Layer     string   `yaml:"layer"`
	MayImport []string `yaml:"may_import"`
}

type ruleSet struct {
	NoImporters    []string    `yaml:"no_importers"`
	UIOnly         []string    `yaml:"ui_only"`
	HookBinary     string      `yaml:"hook_binary"`
	TestingAllowed []string    `yaml:"testing_allowed"`
	Network        networkRule `yaml:"network"`
}

type networkRule struct {
	Forbidden        []string `yaml:"forbidden"`
	HookPath         []string `yaml:"hook_path"`
	NetworkAny       []string `yaml:"network_any"`
	NetworkViaUpdate []string `yaml:"network_via_update"`
	UpdatePackage    string   `yaml:"update_package"`
}

// parseRules decodes data strictly: an unknown key is an error, so a typo in
// layers.yml cannot silently disable a rule.
func parseRules(data []byte) (rules, error) {
	var r rules
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&r); err != nil {
		return rules{}, fmt.Errorf("decode layers.yml: %w", err)
	}
	return r, nil
}

// rank returns the position of a layer, lowest first, or -1.
func (r rules) rank(layer string) int {
	return slices.Index(r.Layers, layer)
}

// validate checks that the rules file is consistent with itself, so a broken
// file fails with a clear message instead of making the graph checks vacuous.
func (r rules) validate() []string {
	var out []string
	if r.Module == "" {
		out = append(out, "layers.yml: module is empty")
	}
	for _, name := range sortedKeys(r.Packages) {
		out = append(out, r.validateGroup(name, r.Packages[name])...)
	}
	out = append(out, r.validateRefs()...)
	return out
}

func (r rules) validateGroup(name string, g groupRule) []string {
	var out []string
	rk := r.rank(g.Layer)
	if rk < 0 {
		return []string{fmt.Sprintf("layers.yml: %s has unknown layer %q", name, g.Layer)}
	}
	for _, dep := range g.MayImport {
		if dep == anyGroup {
			continue
		}
		target, ok := r.Packages[dep]
		if !ok {
			out = append(out, fmt.Sprintf("layers.yml: %s may_import unknown group %s", name, dep))
			continue
		}
		if r.rank(target.Layer) >= rk {
			out = append(out, fmt.Sprintf("layers.yml: %s (layer %s) may_import %s (layer %s), which is not a lower layer",
				name, g.Layer, dep, target.Layer))
		}
	}
	return out
}

func (r rules) validateRefs() []string {
	var out []string
	refs := map[string][]string{
		"no_importers":       r.Rules.NoImporters,
		"ui_only":            r.Rules.UIOnly,
		"testing_allowed":    r.Rules.TestingAllowed,
		"hook_path":          r.Rules.Network.HookPath,
		"network_any":        r.Rules.Network.NetworkAny,
		"network_via_update": r.Rules.Network.NetworkViaUpdate,
		"update_package":     {r.Rules.Network.UpdatePackage},
	}
	for _, key := range sortedKeys(refs) {
		for _, g := range refs[key] {
			if _, ok := r.Packages[g]; !ok {
				out = append(out, fmt.Sprintf("layers.yml: rules.%s names unknown group %q", key, g))
			}
		}
	}
	if len(r.Rules.Network.Forbidden) == 0 {
		out = append(out, "layers.yml: rules.network.forbidden is empty")
	}
	return out
}

// sortedKeys returns the keys of m in order, so messages are stable.
func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
