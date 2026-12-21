package cli

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/messages"
)

// longFlag finds the long flags a usage text names.
var longFlag = regexp.MustCompile(`--[a-z][a-z-]*`)

// TestCLIReferenceCoversEveryCommand fails when a registered command, or a
// long flag of its usage text, is missing from docs/reference/cli.md.
func TestCLIReferenceCoversEveryCommand(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile(filepath.Join("..", "..", "docs", "reference", "cli.md"))
	if err != nil {
		t.Fatal(err)
	}
	doc := string(raw)
	cat, err := messages.Default()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range Names() {
		if !strings.Contains(doc, "\n## "+name+"\n") {
			t.Errorf("docs/reference/cli.md has no \"## %s\" section", name)
		}
		usage, ok := cat.Template("cli.usage." + strings.TrimSuffix(name, "-text"))
		if !ok {
			continue
		}
		for _, flag := range longFlag.FindAllString(usage, -1) {
			if !strings.Contains(doc, "`"+flag) && !strings.Contains(doc, " "+flag+" ") && !strings.Contains(doc, " "+flag+"\n") {
				t.Errorf("docs/reference/cli.md does not mention %s of %q", flag, name)
			}
		}
	}
}
