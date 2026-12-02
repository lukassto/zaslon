package anchor

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strings"
)

// Vault stores the secret of the signing key (the hex ed25519 seed).
type Vault interface {
	// Name says where the secret lives: "keychain", "secret-service" or "file".
	Name() string
	// Protected is true when the OS protects the secret from other programs
	// of the same user, false for the plain file.
	Protected() bool
	Get(ctx context.Context) (string, error)
	Set(ctx context.Context, secret string) error
}

// Keys creates and loads the signing key in a vault.
type Keys struct {
	Vault Vault
	// Rand is the entropy source, crypto/rand in production.
	Rand io.Reader
}

// Create makes a new key pair, stores the private seed in the vault and
// returns the public key. It replaces an existing key: old anchors then no
// longer verify against the new public key, so callers confirm first.
func (k Keys) Create(ctx context.Context) (ed25519.PublicKey, error) {
	r := k.Rand
	if r == nil {
		r = rand.Reader
	}
	pub, priv, err := ed25519.GenerateKey(r)
	if err != nil {
		return nil, fmt.Errorf("generate key: %w", err)
	}
	if err := k.Vault.Set(ctx, hex.EncodeToString(priv.Seed())); err != nil {
		return nil, fmt.Errorf("store key in %s: %w", k.Vault.Name(), err)
	}
	return pub, nil
}

// Signer loads the private key from the vault.
func (k Keys) Signer(ctx context.Context) (Signer, error) {
	secret, err := k.Vault.Get(ctx)
	if err != nil {
		return nil, fmt.Errorf("read key from %s: %w", k.Vault.Name(), err)
	}
	seed, err := hex.DecodeString(strings.TrimSpace(secret))
	if err != nil || len(seed) != ed25519.SeedSize {
		return nil, errors.New("the stored signing key is damaged")
	}
	return keySigner{ed25519.NewKeyFromSeed(seed)}, nil
}

type keySigner struct{ priv ed25519.PrivateKey }

func (s keySigner) Public() ed25519.PublicKey { return s.priv.Public().(ed25519.PublicKey) }
func (s keySigner) Sign(msg []byte) ([]byte, error) {
	return ed25519.Sign(s.priv, msg), nil
}

// KeychainVault uses the macOS Keychain through `security`. The secret is an
// argument of the add command for a moment, so another process of the same
// user could see it in the process list while the key is created.
type KeychainVault struct {
	Run              Runner
	Tool             string
	Service, Account string
}

// Name says where the secret lives.
func (KeychainVault) Name() string { return "keychain" }

// Protected says whether the OS shields the secret from other programs of the user.
func (KeychainVault) Protected() bool { return true }

// Get reads the stored seed.
func (v KeychainVault) Get(ctx context.Context) (string, error) {
	out, err := v.Run.Run(ctx, v.Tool, []string{"find-generic-password", "-s", v.Service, "-a", v.Account, "-w"}, nil)
	return string(out), err
}

// Set stores the seed.
func (v KeychainVault) Set(ctx context.Context, secret string) error {
	_, err := v.Run.Run(ctx, v.Tool, []string{"add-generic-password", "-U", "-s", v.Service, "-a", v.Account, "-w", secret}, nil)
	return err
}

// SecretToolVault uses the Linux Secret Service through `secret-tool`. The
// secret travels on stdin.
type SecretToolVault struct {
	Run              Runner
	Tool             string
	Service, Account string
}

// Name says where the secret lives.
func (SecretToolVault) Name() string { return "secret-service" }

// Protected says whether the OS shields the secret from other programs of the user.
func (SecretToolVault) Protected() bool { return true }

// Get reads the stored seed.
func (v SecretToolVault) Get(ctx context.Context) (string, error) {
	out, err := v.Run.Run(ctx, v.Tool, []string{"lookup", "service", v.Service, "account", v.Account}, nil)
	return string(out), err
}

// Set stores the seed.
func (v SecretToolVault) Set(ctx context.Context, secret string) error {
	_, err := v.Run.Run(ctx, v.Tool, []string{"store", "--label=" + v.Service, "service", v.Service, "account", v.Account}, []byte(secret))
	return err
}

// FileVault keeps the seed in a file with mode 0600. Any process of the same
// user can read it, so a signature from it proves less: it stops edits of
// the anchor store by something without the user's files, not an agent with
// the user's rights.
type FileVault struct {
	FS   FS
	Path string
	Mode fs.FileMode
}

// Name says where the secret lives.
func (FileVault) Name() string { return "file" }

// Protected says whether the OS shields the secret from other programs of the user.
func (FileVault) Protected() bool { return false }

// Get reads the stored seed.
func (v FileVault) Get(context.Context) (string, error) {
	raw, err := v.FS.ReadFile(v.Path)
	return string(raw), err
}

// Set stores the seed.
func (v FileVault) Set(_ context.Context, secret string) error {
	return v.FS.WriteFile(v.Path, []byte(secret+"\n"), v.Mode)
}

// ChooseVault picks the best vault of the platform: the Keychain on macOS,
// the Secret Service on Linux when secret-tool answers, else the file.
func ChooseVault(ctx context.Context, goos string, cfg Config, run Runner, file FileVault) Vault {
	kc := cfg.Keychain
	switch goos {
	case "darwin":
		return KeychainVault{Run: run, Tool: kc.SecurityTool, Service: kc.Service, Account: kc.Account}
	case "linux":
		if _, err := run.Run(ctx, kc.SecretTool, []string{"--version"}, nil); err == nil {
			return SecretToolVault{Run: run, Tool: kc.SecretTool, Service: kc.Service, Account: kc.Account}
		}
	}
	return file
}
