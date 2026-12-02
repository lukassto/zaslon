package auth

import (
	"crypto/pbkdf2"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"io"
	"unicode/utf8"
)

// HashPassphrase derives the stored hash of a passphrase with a fresh salt.
func (c Config) HashPassphrase(pass string, rnd io.Reader) (salt, key string, err error) {
	if utf8.RuneCountInString(pass) < c.Passphrase.MinLength {
		return "", "", ErrWeakPassphrase
	}
	raw := make([]byte, c.Passphrase.SaltBytes)
	if _, err := io.ReadFull(rnd, raw); err != nil {
		return "", "", fmt.Errorf("random salt: %w", err)
	}
	k, err := c.derive(pass, raw, c.Passphrase.Iterations)
	if err != nil {
		return "", "", err
	}
	return hex.EncodeToString(raw), hex.EncodeToString(k), nil
}

// CheckPassphrase compares a passphrase with a stored salt and hash. The
// iteration count is the one stored with the hash, so changing the YAML does
// not lock the person out.
func (c Config) CheckPassphrase(pass, salt, key string, iterations int) bool {
	rawSalt, err1 := hex.DecodeString(salt)
	want, err2 := hex.DecodeString(key)
	if err1 != nil || err2 != nil || iterations < 1 {
		return false
	}
	got, err := c.derive(pass, rawSalt, iterations)
	return err == nil && subtle.ConstantTimeCompare(got, want) == 1
}

func (c Config) derive(pass string, salt []byte, iterations int) ([]byte, error) {
	k, err := pbkdf2.Key(hashFor(c.Passphrase.Hash), pass, salt, iterations, c.Passphrase.KeyBytes)
	if err != nil {
		return nil, fmt.Errorf("derive key: %w", err)
	}
	return k, nil
}
