package improve

import (
	"os"
	"path/filepath"
	"testing"
)

func readTemplate(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", ".github", "ISSUE_TEMPLATE", "rule-feedback.yml"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
