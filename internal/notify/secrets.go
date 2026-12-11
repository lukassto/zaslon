package notify

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
)

// Secrets resolves credential references. It is the only code that reads a
// secret, and it hands the value to the channel that asked for it and to
// nothing else.
type Secrets struct {
	Cfg      Config
	FS       FS
	Run      Runner
	GOOS     string
	Home     string
	Modeless bool
}

// Errors of [Secrets.Resolve]. None of them contains a name, a path or a value.
var (
	// ErrSecretUnavailable means the keychain or the file could not be read.
	ErrSecretUnavailable = errors.New("notify: the credential could not be read")
	// ErrSecretMode means a credential file is readable by other users.
	ErrSecretMode = errors.New("notify: the credential file must not be readable by others (mode 0600)")
)

// Resolve returns the secret a reference points at. An empty reference gives an
// empty value without an error: the setting was optional.
func (s Secrets) Resolve(ctx context.Context, r CredRef) (string, error) {
	switch {
	case r.Keychain != "":
		return s.fromKeychain(ctx, r.Keychain)
	case r.File != "":
		return s.fromFile(r.File)
	}
	return "", nil
}

func (s Secrets) fromKeychain(ctx context.Context, name string) (string, error) {
	c := s.Cfg.Credentials
	var tool string
	var args []string
	switch s.GOOS {
	case "darwin":
		tool, args = c.SecurityTool, []string{"find-generic-password", "-s", c.KeychainService, "-a", name, "-w"}
	case "linux":
		tool, args = c.SecretTool, []string{"lookup", "service", c.KeychainService, "account", name}
	default:
		return "", ErrSecretUnavailable
	}
	if s.Run == nil {
		return "", ErrSecretUnavailable
	}
	out, err := s.Run.Run(ctx, tool, args, nil)
	return s.clean(string(out), err)
}

func (s Secrets) fromFile(ref string) (string, error) {
	path := ref
	if rest, ok := strings.CutPrefix(ref, "~/"); ok {
		if s.Home == "" {
			return "", ErrSecretUnavailable
		}
		path = filepath.Join(s.Home, rest)
	}
	info, err := s.FS.Stat(path)
	switch {
	case err != nil || !info.Mode().IsRegular():
		return "", ErrSecretUnavailable
	case !s.Modeless && info.Mode().Perm()&0o077 != 0:
		return "", ErrSecretMode
	case info.Size() > s.Cfg.Limits.SecretBytes:
		return "", ErrSecretUnavailable
	}
	raw, err := s.FS.ReadFile(path)
	return s.clean(string(raw), err)
}

// clean trims the line end and refuses an empty or oversized answer. The
// original error is dropped: it can carry a path or the tool's own output.
func (s Secrets) clean(value string, err error) (string, error) {
	value = strings.TrimSpace(value)
	if err != nil || value == "" || int64(len(value)) > s.Cfg.Limits.SecretBytes || strings.ContainsAny(value, "\r\n") {
		return "", ErrSecretUnavailable
	}
	return value, nil
}
