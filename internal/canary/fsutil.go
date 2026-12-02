package canary

import (
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
)

const fileSumLength = sha256.Size * 2

func fileSum(content []byte) string {
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:])
}

func isAbsClean(p string) bool {
	return filepath.IsAbs(p) && filepath.Clean(p) == p && isPlainText(p)
}
