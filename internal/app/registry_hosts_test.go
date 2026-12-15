package app

import (
	"slices"
	"testing"

	"github.com/lukassto/zaslon/internal/mcp"
	"github.com/lukassto/zaslon/internal/policy"
)

// internal/policy may not import internal/mcp, so the policy keeps its own copy
// of the registry hosts. This is the one place that sees both and says when
// they drift apart.
func TestRegistryHostsAgreeBetweenPolicyAndMCP(t *testing.T) {
	cat, err := mcp.DefaultCatalog()
	if err != nil {
		t.Fatal(err)
	}
	tables, err := policy.SourceTables()
	if err != nil {
		t.Fatal(err)
	}
	want := slices.Clone(cat.Install.RegistryHosts)
	got := slices.Clone(tables.Lists.Lists["registry_hosts"])
	slices.Sort(want)
	slices.Sort(got)
	if !slices.Equal(want, got) {
		t.Errorf("registry_hosts differ\nmcp catalog:    %v\npolicy lists:   %v", want, got)
	}
}
