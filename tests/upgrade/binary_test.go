package upgrade

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
)

// built holds the binary of the current source, built once per test run.
type built struct {
	once sync.Once
	path string
	err  error
}

var current built

func TestMain(m *testing.M) {
	code := m.Run()
	if current.path != "" {
		_ = os.RemoveAll(filepath.Dir(current.path))
	}
	os.Exit(code)
}

// currentBinary builds cmd/zaslon from the working tree, so the test runs the
// code that is about to be released and not an installed copy.
func currentBinary(t *testing.T) string {
	t.Helper()
	current.once.Do(func() {
		dir, err := os.MkdirTemp("", "zaslon-upgrade-")
		if err != nil {
			current.err = err
			return
		}
		name := "zaslon"
		if runtime.GOOS == "windows" {
			name += ".exe"
		}
		current.path = filepath.Join(dir, name)
		cmd := exec.CommandContext(context.Background(), "go", "build", "-o", current.path, "./cmd/zaslon")
		cmd.Dir = filepath.Join("..", "..")
		if out, err := cmd.CombinedOutput(); err != nil {
			current.err = &buildError{out: string(out), err: err}
		}
	})
	if current.err != nil {
		t.Fatalf("cannot build the binary: %v", current.err)
	}
	return current.path
}

type buildError struct {
	out string
	err error
}

func (e *buildError) Error() string { return e.err.Error() + "\n" + e.out }
