package auth

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
)

// Errors a caller tells apart.
var (
	ErrNotEnabled     = errors.New("the possession factor is not enabled")
	ErrWrongCode      = errors.New("the code is wrong")
	ErrReplay         = errors.New("the code was already used")
	ErrWeakPassphrase = errors.New("the passphrase is too short")
	ErrNoEnrollment   = errors.New("no enrollment is waiting for a code")
)

// LockedError says the factor is in its backoff.
type LockedError struct{ Until time.Time }

func (e *LockedError) Error() string {
	return "too many wrong codes, locked until " + e.Until.UTC().Format(time.RFC3339)
}

// Vault stores the TOTP secret. The vaults of internal/audit/anchor fit.
type Vault interface {
	Name() string
	// Protected is true when the OS shields the secret from other programs
	// of the same user.
	Protected() bool
	Get(ctx context.Context) (string, error)
	Set(ctx context.Context, secret string) error
}

// Service enrolls, checks and disables the factor.
type Service struct {
	Cfg   Config
	Store Store
	Vault Vault
	Now   func() time.Time
	// Rand is the entropy source, crypto/rand when nil.
	Rand io.Reader
}

func (s Service) rnd() io.Reader {
	if s.Rand == nil {
		return rand.Reader
	}
	return s.Rand
}

// State returns the stored state.
func (s Service) State() (State, error) { return s.Store.Load() }

// Enrollment is shown to the person once.
type Enrollment struct {
	Secret string
	URI    string
	// Protected says whether the secret sits in an OS keychain.
	Protected bool
	Store     string
}

// BeginTOTP creates a secret, stores it in the vault and leaves the factor
// not yet enabled. FinishEnrollment turns it on with a first code.
func (s Service) BeginTOTP(ctx context.Context) (Enrollment, error) {
	if st, err := s.Store.Load(); err != nil || st.Enabled {
		if err == nil {
			err = errors.New("the possession factor is already enabled")
		}
		return Enrollment{}, err
	}
	secret := make([]byte, s.Cfg.TOTP.SecretBytes[s.Cfg.TOTP.Algorithm])
	if _, err := io.ReadFull(s.rnd(), secret); err != nil {
		return Enrollment{}, fmt.Errorf("random secret: %w", err)
	}
	if err := s.Vault.Set(ctx, EncodeSecret(secret)); err != nil {
		return Enrollment{}, fmt.Errorf("store the secret in %s: %w", s.Vault.Name(), err)
	}
	if err := s.Store.Save(State{Method: MethodTOTP}); err != nil {
		return Enrollment{}, err
	}
	return Enrollment{Secret: EncodeSecret(secret), URI: s.Cfg.URI(secret), Protected: s.Vault.Protected(), Store: s.Vault.Name()}, nil
}

// FinishEnrollment enables a begun TOTP enrollment when code is right.
func (s Service) FinishEnrollment(ctx context.Context, code string) error {
	st, err := s.Store.Load()
	if err != nil {
		return err
	}
	if st.Enabled || st.Method != MethodTOTP {
		return ErrNoEnrollment
	}
	step, err := s.matchTOTP(ctx, code)
	if err != nil {
		return err
	}
	st.Enabled, st.LastStep = true, step
	return s.Store.Save(st)
}

// EnablePassphrase stores the hash of a passphrase and enables the factor.
func (s Service) EnablePassphrase(pass string) error {
	if st, err := s.Store.Load(); err != nil || st.Enabled {
		if err == nil {
			err = errors.New("the possession factor is already enabled")
		}
		return err
	}
	salt, key, err := s.Cfg.HashPassphrase(pass, s.rnd())
	if err != nil {
		return err
	}
	return s.Store.Save(State{Method: MethodPassphrase, Enabled: true, Salt: salt, Hash: key, Iterations: s.Cfg.Passphrase.Iterations})
}

// Verify checks a code against the enabled factor. A wrong or replayed code
// counts as a failure and lengthens the wait; a good one resets it. It
// returns ErrNotEnabled when no factor is on.
func (s Service) Verify(ctx context.Context, code string) error {
	st, err := s.Store.Load()
	if err != nil {
		return err
	}
	if !st.Enabled {
		return ErrNotEnabled
	}
	now := s.Now()
	if now.Before(st.LockedUntil) {
		return &LockedError{Until: st.LockedUntil}
	}
	ok, cause := s.judge(ctx, &st, code)
	if cause != nil && !errors.Is(cause, ErrWrongCode) && !errors.Is(cause, ErrReplay) {
		return cause // the vault failed or the state is odd: not a wrong code, no penalty
	}
	if ok {
		st.Failures, st.LockedUntil = 0, time.Time{}
		return s.Store.Save(st)
	}
	st.Failures++
	if d := s.Cfg.Delay(st.Failures); d > 0 {
		st.LockedUntil = now.Add(d)
	}
	if err := s.Store.Save(st); err != nil {
		return err
	}
	return cause
}

// judge checks the code against the method of the state. On success it
// advances LastStep. A wrong or replayed code comes back as ErrWrongCode or
// ErrReplay, any other error is a failure of the check itself.
func (s Service) judge(ctx context.Context, st *State, code string) (bool, error) {
	switch st.Method {
	case MethodPassphrase:
		if s.Cfg.CheckPassphrase(code, st.Salt, st.Hash, st.Iterations) {
			return true, nil
		}
		return false, ErrWrongCode
	case MethodTOTP:
		step, err := s.matchTOTP(ctx, code)
		switch {
		case err != nil:
			return false, err
		case step <= st.LastStep:
			return false, ErrReplay
		}
		st.LastStep = step
		return true, nil
	}
	return false, fmt.Errorf("the auth state names an unknown method %q", st.Method)
}

// Disable verifies a code and turns the factor off.
func (s Service) Disable(ctx context.Context, code string) error {
	if err := s.Verify(ctx, code); err != nil {
		return err
	}
	return s.Store.Save(State{})
}

// matchTOTP finds the step of code with the secret from the vault.
func (s Service) matchTOTP(ctx context.Context, code string) (uint64, error) {
	text, err := s.Vault.Get(ctx)
	if err != nil {
		return 0, fmt.Errorf("read the secret from %s: %w", s.Vault.Name(), err)
	}
	secret, err := DecodeSecret(strings.TrimSpace(text))
	if err != nil || len(secret) == 0 {
		return 0, errors.New("the stored secret is damaged")
	}
	if step, ok := s.Cfg.Match(secret, code, s.Now()); ok {
		return step, nil
	}
	return 0, ErrWrongCode
}
