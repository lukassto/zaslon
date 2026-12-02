package auth

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"time"
)

// Methods of the factor.
const (
	MethodTOTP       = "totp"
	MethodPassphrase = "passphrase"
)

// State is what the factor keeps on disk. It never holds a TOTP secret (that
// lives in the Vault) or a code.
type State struct {
	Method string `json:"method,omitempty"`
	// Enabled is false while an enrollment waits for its first code.
	Enabled bool `json:"enabled"`
	// LastStep is the newest TOTP step that was accepted. A code of this step
	// or an older one is a replay.
	LastStep uint64 `json:"last_step,omitempty"`
	// Salt, Hash and Iterations describe the stored passphrase hash.
	Salt       string `json:"salt,omitempty"`
	Hash       string `json:"hash,omitempty"`
	Iterations int    `json:"iterations,omitempty"`
	// Failures counts wrong codes since the last good one.
	Failures    int       `json:"failures,omitempty"`
	LockedUntil time.Time `json:"locked_until,omitzero"`
}

// FS is the file access of the store.
type FS interface {
	ReadFile(name string) ([]byte, error)
	WriteFile(name string, data []byte, perm fs.FileMode) error
}

// Store keeps the State in one private file.
type Store struct {
	FS   FS
	Path string
	Mode fs.FileMode
}

// Load reads the state. A missing file is the zero state (factor off); a
// damaged file is an error, so damage never switches the factor off quietly.
func (s Store) Load() (State, error) {
	raw, err := s.FS.ReadFile(s.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return State{}, nil
	}
	if err != nil {
		return State{}, err
	}
	var st State
	if err := json.Unmarshal(raw, &st); err != nil {
		return State{}, fmt.Errorf("the auth state %s is damaged: %w", s.Path, err)
	}
	return st, nil
}

// Save writes the state.
func (s Store) Save(st State) error {
	raw, err := json.Marshal(st)
	if err != nil {
		return fmt.Errorf("encode auth state: %w", err)
	}
	return s.FS.WriteFile(s.Path, append(raw, '\n'), s.Mode)
}
