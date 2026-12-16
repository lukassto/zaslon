package window

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"

	"github.com/lukassto/zaslon/internal/popup/assets"
	"github.com/lukassto/zaslon/internal/popup/store"
)

// ScriptPath writes the embedded window script into the state directory and
// returns its path. osascript needs a file, and the reminder keeps running
// after the hook has ended, so the file is named by its content hash and is
// never deleted or rewritten under a running window. A file whose content
// differs is replaced.
func ScriptPath(stateDir string) (string, error) {
	sum := sha256.Sum256(assets.DialogJS)
	dir := filepath.Join(stateDir, "script")
	name := "dialog-" + hex.EncodeToString(sum[:])[:16] + ".js"
	path := filepath.Join(dir, name)
	if cur, err := os.ReadFile(path); err == nil && string(cur) == string(assets.DialogJS) { //nolint:gosec // content-addressed name in the private state directory
		return path, nil
	}
	if err := store.WriteAtomic(dir, name, assets.DialogJS); err != nil {
		return "", err
	}
	return path, nil
}
