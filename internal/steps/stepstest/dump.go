package stepstest

import (
	"fmt"
	"os"
	"path/filepath"
)

// Dump writes what a person would see to a file in dir, for review. A test
// calls it when the person who runs the tests names a folder.
func Dump(dir, name, screen string) error {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("dump folder: %w", err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(screen+"\n"), 0o600); err != nil {
		return fmt.Errorf("dump file: %w", err)
	}
	return nil
}
