package auth

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"strings"
	"testing"
	"time"
)

type memFS map[string][]byte

func (m memFS) ReadFile(n string) ([]byte, error) {
	if d, ok := m[n]; ok {
		return d, nil
	}
	return nil, fs.ErrNotExist
}

func (m memFS) WriteFile(n string, d []byte, _ fs.FileMode) error { m[n] = d; return nil }

type memVault struct{ secret string }

func (*memVault) Name() string                          { return "memory" }
func (*memVault) Protected() bool                       { return true }
func (v *memVault) Get(context.Context) (string, error) { return v.secret, nil }
func (v *memVault) Set(_ context.Context, s string) error {
	v.secret = s
	return nil
}

type clock struct{ t time.Time }

func (c *clock) Now() time.Time { return c.t }

func testConfig(t *testing.T) Config {
	t.Helper()
	cfg, err := DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	cfg.Passphrase.Iterations = 10 // the real count is for people, not for tests
	return cfg
}

func TestRFC6238Vectors(t *testing.T) {
	cfg := testConfig(t)
	cfg.TOTP.Digits = 8
	seeds := map[string]string{"sha1": "12345678901234567890", "sha256": "12345678901234567890123456789012"}
	tests := []struct {
		unix int64
		alg  string
		want string
	}{
		{59, "sha1", "94287082"},
		{59, "sha256", "46119246"},
		{1111111109, "sha1", "07081804"},
		{1111111109, "sha256", "68084774"},
		{1111111111, "sha1", "14050471"},
		{1111111111, "sha256", "67062674"},
		{1234567890, "sha1", "89005924"},
		{1234567890, "sha256", "91819424"},
		{2000000000, "sha1", "69279037"},
		{2000000000, "sha256", "90698825"},
		{20000000000, "sha1", "65353130"},
		{20000000000, "sha256", "77737706"},
	}
	for _, tt := range tests {
		cfg.TOTP.Algorithm = tt.alg
		got := cfg.Code([]byte(seeds[tt.alg]), cfg.Step(time.Unix(tt.unix, 0)))
		if got != tt.want {
			t.Errorf("%s at %d: got %s, want %s", tt.alg, tt.unix, got, tt.want)
		}
	}
}

func TestMatchSkew(t *testing.T) {
	cfg := testConfig(t)
	secret := []byte("12345678901234567890")
	now := time.Unix(1111111111, 0)
	cur := cfg.Step(now)
	tests := []struct {
		name string
		step uint64
		ok   bool
	}{
		{"current", cur, true},
		{"previous", cur - 1, true},
		{"next", cur + 1, true},
		{"two back", cur - 2, false},
		{"two ahead", cur + 2, false},
	}
	for _, tt := range tests {
		step, ok := cfg.Match(secret, cfg.Code(secret, tt.step), now)
		if ok != tt.ok || ok && step != tt.step {
			t.Errorf("%s: got step %d ok %v", tt.name, step, ok)
		}
	}
	if _, ok := cfg.Match(secret, "abcdef", now); ok {
		t.Error("garbage matched")
	}
}

func TestURIAndSecretRoundTrip(t *testing.T) {
	cfg := testConfig(t)
	secret := []byte("12345678901234567890")
	uri := cfg.URI(secret)
	if !strings.HasPrefix(uri, "otpauth://totp/Zaslon:zaslon?secret=GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ&") || !strings.Contains(uri, "algorithm=SHA1&digits=6&period=30") {
		t.Errorf("uri %s", uri)
	}
	back, err := DecodeSecret(strings.ToLower(EncodeSecret(secret)))
	if err != nil || !bytes.Equal(back, secret) {
		t.Errorf("round trip %q %v", back, err)
	}
}

func TestDelay(t *testing.T) {
	cfg := testConfig(t)
	want := map[int]time.Duration{0: 0, 3: 0, 4: 2 * time.Second, 5: 4 * time.Second, 6: 8 * time.Second, 40: 15 * time.Minute}
	for n, d := range want {
		if got := cfg.Delay(n); got != d {
			t.Errorf("Delay(%d) = %v, want %v", n, got, d)
		}
	}
}

func TestPassphraseHash(t *testing.T) {
	cfg := testConfig(t)
	rnd := bytes.NewReader(bytes.Repeat([]byte{7}, 64))
	salt, key, err := cfg.HashPassphrase("correct horse battery", rnd)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.CheckPassphrase("correct horse battery", salt, key, cfg.Passphrase.Iterations) {
		t.Error("right passphrase rejected")
	}
	if cfg.CheckPassphrase("correct horse batterz", salt, key, cfg.Passphrase.Iterations) || cfg.CheckPassphrase("x", "zz", key, 1) {
		t.Error("wrong passphrase accepted")
	}
	if _, _, err := cfg.HashPassphrase("short", rnd); !errors.Is(err, ErrWeakPassphrase) {
		t.Errorf("short passphrase: %v", err)
	}
}

func newService(t *testing.T) (Service, *clock, memFS) {
	t.Helper()
	files := memFS{}
	clk := &clock{t: time.Unix(1700000000, 0)}
	return Service{
		Cfg: testConfig(t), Store: Store{FS: files, Path: "/c/auth.json", Mode: 0o600},
		Vault: &memVault{}, Now: clk.Now, Rand: bytes.NewReader(bytes.Repeat([]byte{9}, 128)),
	}, clk, files
}

func enrolled(t *testing.T) (Service, *clock) {
	t.Helper()
	s, clk, _ := newService(t)
	en, err := s.BeginTOTP(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	secret, _ := DecodeSecret(en.Secret)
	if err := s.FinishEnrollment(t.Context(), s.Cfg.Code(secret, s.Cfg.Step(clk.t))); err != nil {
		t.Fatal(err)
	}
	clk.t = clk.t.Add(time.Minute) // the enrollment code is spent
	return s, clk
}

func TestTOTPFlowReplayAndBackoff(t *testing.T) {
	s, clk := enrolled(t)
	ctx := t.Context()
	secret, _ := DecodeSecret(s.Vault.(*memVault).secret)
	good := s.Cfg.Code(secret, s.Cfg.Step(clk.t))
	if err := s.Verify(ctx, good); err != nil {
		t.Fatalf("good code: %v", err)
	}
	if err := s.Verify(ctx, good); !errors.Is(err, ErrReplay) {
		t.Fatalf("replay: %v", err)
	}
	// Two failures so far (the replay is one). Fail until the backoff starts.
	for range 2 {
		if err := s.Verify(ctx, "000000"); !errors.Is(err, ErrWrongCode) {
			t.Fatalf("wrong: %v", err)
		}
	}
	var locked *LockedError
	if err := s.Verify(ctx, "000000"); !errors.As(err, &locked) && !errors.Is(err, ErrWrongCode) {
		t.Fatalf("expected wrong or locked: %v", err)
	}
	if err := s.Verify(ctx, good); !errors.As(err, &locked) {
		t.Fatalf("during the wait even a good code is refused: %v", err)
	}
	clk.t = locked.Until.Add(time.Minute) // also a fresh step
	next := s.Cfg.Code(secret, s.Cfg.Step(clk.t))
	if err := s.Verify(ctx, next); err != nil {
		t.Fatalf("after the wait: %v", err)
	}
	if st, _ := s.State(); st.Failures != 0 {
		t.Errorf("failures not reset: %d", st.Failures)
	}
}

func TestPassphraseDisableAndDamage(t *testing.T) {
	s, _, files := newService(t)
	if err := s.Verify(t.Context(), "x"); !errors.Is(err, ErrNotEnabled) {
		t.Fatalf("off: %v", err)
	}
	if err := s.EnablePassphrase("correct horse battery"); err != nil {
		t.Fatal(err)
	}
	if err := s.EnablePassphrase("another long phrase"); err == nil {
		t.Error("enabled twice")
	}
	if err := s.Disable(t.Context(), "wrong wrong wrong"); !errors.Is(err, ErrWrongCode) {
		t.Fatalf("disable with wrong: %v", err)
	}
	if err := s.Disable(t.Context(), "correct horse battery"); err != nil {
		t.Fatal(err)
	}
	if st, _ := s.State(); st.Enabled {
		t.Error("still enabled")
	}
	files["/c/auth.json"] = []byte("{broken")
	if err := s.Verify(t.Context(), "x"); err == nil || errors.Is(err, ErrNotEnabled) {
		t.Errorf("a damaged state must not read as off: %v", err)
	}
}

func TestEnrollmentNeedsRightCode(t *testing.T) {
	s, _, _ := newService(t)
	if _, err := s.BeginTOTP(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := s.FinishEnrollment(t.Context(), "000000"); !errors.Is(err, ErrWrongCode) {
		t.Fatalf("wrong first code: %v", err)
	}
	if st, _ := s.State(); st.Enabled {
		t.Error("enabled without a code")
	}
}

func TestConfigRejectsBadValues(t *testing.T) {
	if _, err := ParseConfig([]byte("version: 1\nunknown: 1\n")); err == nil {
		t.Error("unknown key accepted")
	}
	if _, err := ParseConfig([]byte("version: 1\n")); err == nil {
		t.Error("empty config accepted")
	}
}
