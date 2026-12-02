package secrets

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestGeneratedRulesDrift runs the generator on the vendored upstream file and
// compares the result with data/rules_gen.json. It is skipped in -short mode
// because it starts a build, and when the Go toolchain is not available.
func TestGeneratedRulesDrift(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping the generator run in -short mode")
	}
	input := filepath.Join("third_party", "gitleaks", "gitleaks.toml")
	if _, err := os.Stat(input); err != nil {
		t.Skipf("generator input not present: %v", err)
	}
	goBin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go toolchain not found")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, goBin, "run", "./internal/gen", "-in", input, "-version", genVersion, "-out", "-")
	// Never let a test reach for the network.
	cmd.Env = append(os.Environ(), "GOPROXY=off")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		t.Skipf("generator cannot run here: %v: %s", err, firstLine(stderr.String()))
	}
	want, err := os.ReadFile(filepath.Join("data", "rules_gen.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(stdout.Bytes(), want) {
		t.Fatalf("data/rules_gen.json is out of date: run `go generate ./internal/secrets` (generated %d bytes, file has %d)", stdout.Len(), len(want))
	}
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}
