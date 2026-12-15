package mcp

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"strings"
)

// trustKeyBytes is the size of the random key of the identity digests.
const trustKeyBytes = 32

// ErrNoTrustKey means the key file does not exist yet, so no digest was ever
// made with it and no record can match.
var ErrNoTrustKey = errors.New("mcp trust: no key")

// LoadTrustKey reads the key of the identity digests. A key that is missing
// is [ErrNoTrustKey]; one that is too short or not hex is an error, never a
// weaker key.
func LoadTrustKey(files Files, path string, minBytes int) ([]byte, error) {
	data, err := files.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNoTrustKey
	}
	if err != nil {
		return nil, fmt.Errorf("mcp trust key: %w", err)
	}
	key, err := hex.DecodeString(strings.TrimSpace(string(data)))
	if err != nil || len(key) < minBytes {
		return nil, errors.New("mcp trust key: file is damaged")
	}
	return key, nil
}

// EnsureTrustKey returns the key, creating a random one when none exists.
// Only a command that a person runs creates it; the hook only reads.
func EnsureTrustKey(files Files, path string, minBytes int) ([]byte, error) {
	key, err := LoadTrustKey(files, path, minBytes)
	if !errors.Is(err, ErrNoTrustKey) {
		return key, err
	}
	key = make([]byte, trustKeyBytes)
	if _, err := rand.Read(key); err != nil {
		return nil, fmt.Errorf("mcp trust key: %w", err)
	}
	if err := files.WriteFile(path, []byte(hex.EncodeToString(key)+"\n"), trustFileMode); err != nil {
		return nil, fmt.Errorf("mcp trust key: %w", err)
	}
	return key, nil
}
