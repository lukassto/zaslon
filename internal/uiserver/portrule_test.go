package uiserver

import (
	"os"
	"slices"
	"strconv"
	"testing"

	"go.yaml.in/yaml/v3"
)

// TestSelfprotectNamesThePortRange keeps the selfprotect rule that denies
// network clients on the dashboard ports equal to the range of the server
// configuration: the rule is data in another package, so only a test can say
// that the two have not drifted apart.
func TestSelfprotectNamesThePortRange(t *testing.T) {
	t.Parallel()
	cfg, err := DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("../policy/packs/selfprotect.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var pack struct {
		Rules []struct {
			ID       string   `yaml:"id"`
			Operands []string `yaml:"operands_any"`
		} `yaml:"rules"`
	}
	if err := yaml.Unmarshal(raw, &pack); err != nil {
		t.Fatal(err)
	}
	prefix := strconv.Itoa(cfg.Network.PortMin / 100)
	want := []string{
		"*127.0.0.1:" + prefix + "??*", "*localhost:" + prefix + "??*", prefix + "??",
		// The short and the any-address forms of the loopback address, and the
		// /dev/tcp style path.
		"*127.1:" + prefix + "??*", "*0.0.0.0:" + prefix + "??*", "*127.0.0.1/" + prefix + "??*",
	}
	for _, r := range pack.Rules {
		if r.ID != "selfprotect.zaslon-ui-port" {
			continue
		}
		slices.Sort(want)
		got := slices.Clone(r.Operands)
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Fatalf("the rule names %v, the range %d to %d needs %v", got, cfg.Network.PortMin, cfg.Network.PortMax, want)
		}
		return
	}
	t.Fatal("rule selfprotect.zaslon-ui-port is missing")
}
