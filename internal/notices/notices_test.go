package notices

import (
	"os"
	"strings"
	"testing"
)

func TestTextMatchesRootFile(t *testing.T) {
	root, err := os.ReadFile("../../THIRD_PARTY_NOTICES.md")
	if err != nil {
		t.Fatal(err)
	}
	if Text() != string(root) {
		t.Fatal("internal/notices/THIRD_PARTY_NOTICES.md differs from the root file, run: go run ./scripts/notices")
	}
}

func TestTextHasTheRequiredParts(t *testing.T) {
	for _, want := range []string{"# Third-party notices", "mvdan.cc/sh/v3", "go.yaml.in/yaml/v3", "gitleaks", "## Licence texts"} {
		if !strings.Contains(Text(), want) {
			t.Errorf("notices text lacks %q", want)
		}
	}
}
