package policy

import (
	"slices"
	"testing"
)

func TestBuiltinRuleIDsMatchTheEngine(t *testing.T) {
	t.Parallel()
	ids, err := BuiltinRuleIDs()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.IsSorted(ids) || len(slices.Compact(slices.Clone(ids))) != len(ids) {
		t.Error("ids are not sorted and unique")
	}
	for _, want := range []string{"selfprotect.zaslon-cli", "selfprotect.zaslon-learn-change"} {
		if !slices.Contains(ids, want) {
			t.Errorf("missing %s", want)
		}
	}
}
