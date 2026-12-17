package fakesecret

import (
	"strings"
	"testing"
)

func TestExpandBuildsEveryKind(t *testing.T) {
	want := map[string]struct {
		prefix string
		length int
	}{
		"gitlab_pat":             {"glp" + "at-", 26},
		"gitlab_pat_placeholder": {"glp" + "at-", 26},
		"github_pat":             {"gh" + "p_", 40},
		"vault_token":            {"hv" + "s.", 28},
		"bearer_token":           {"Hq3Vz9", 36},
		"basic_credentials":      {"ZGVwbG95Ok", 32},
	}
	if len(want) != len(Kinds()) {
		t.Fatalf("test covers %d kinds, package has %d", len(want), len(Kinds()))
	}
	for name, w := range want {
		got, err := Expand("{{fake:" + name + "}}")
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(got, w.prefix) || len(got) != w.length {
			t.Errorf("%s: prefix or length wrong (len %d)", name, len(got))
		}
	}
}

func TestExpandKeepsSurroundingTextAndPlainInput(t *testing.T) {
	got, err := Expand("a {{fake:vault_token}} b {{fake:vault_token}}")
	if err != nil || strings.Contains(got, "{{") || !strings.HasPrefix(got, "a hv"+"s.") {
		t.Fatalf("got %q, %v", got, err)
	}
	if plain, err := Expand("no placeholder {fake}"); err != nil || plain != "no placeholder {fake}" {
		t.Fatalf("plain text changed: %q, %v", plain, err)
	}
}

func TestExpandRejectsAnUnknownName(t *testing.T) {
	if _, err := Expand("x {{fake:nope}}"); err == nil {
		t.Fatal("unknown name accepted")
	}
}
