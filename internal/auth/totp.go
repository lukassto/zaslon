package auth

import (
	"crypto/hmac"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"strings"
	"time"
)

// b32 is the unpadded base32 that authenticator apps expect.
func b32() *base32.Encoding { return base32.StdEncoding.WithPadding(base32.NoPadding) }

// Code computes the HOTP value of RFC 4226 for a counter, the building block
// of RFC 6238.
func (c Config) Code(secret []byte, counter uint64) string {
	mac := hmac.New(hashFor(c.TOTP.Algorithm), secret)
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], counter)
	mac.Write(msg[:])
	sum := mac.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	bin := binary.BigEndian.Uint32(sum[off:off+4]) & 0x7fffffff
	mod := uint32(1)
	for range c.TOTP.Digits {
		mod *= 10
	}
	return fmt.Sprintf("%0*d", c.TOTP.Digits, bin%mod)
}

// Step is the time step (the counter) that contains t.
func (c Config) Step(t time.Time) uint64 {
	return uint64(t.Unix() / int64(c.TOTP.Period/time.Second)) //nolint:gosec // G115: Unix time after 1970 is never negative.
}

// Match returns the step whose code equals code within the skew around now.
// ok is false when none does. The comparison does not stop at the first
// differing byte.
func (c Config) Match(secret []byte, code string, now time.Time) (step uint64, ok bool) {
	code = strings.TrimSpace(code)
	cur := c.Step(now)
	for d := -c.TOTP.Skew; d <= c.TOTP.Skew; d++ {
		if d < 0 && cur < uint64(-d) {
			continue
		}
		s := cur + uint64(int64(d)) //nolint:gosec // G115: d is small and cur >= -d where negative.
		if subtle.ConstantTimeCompare([]byte(c.Code(secret, s)), []byte(code)) == 1 {
			step, ok = s, true
		}
	}
	return step, ok
}

// EncodeSecret is the base32 text of a secret.
func EncodeSecret(secret []byte) string { return b32().EncodeToString(secret) }

// DecodeSecret reverses EncodeSecret.
func DecodeSecret(text string) ([]byte, error) {
	raw, err := b32().DecodeString(strings.ToUpper(strings.TrimSpace(text)))
	if err != nil {
		return nil, fmt.Errorf("decode secret: %w", err)
	}
	return raw, nil
}

// URI is the otpauth URI that authenticator apps import.
func (c Config) URI(secret []byte) string {
	t := c.TOTP
	return fmt.Sprintf("otpauth://totp/%s:%s?secret=%s&issuer=%s&algorithm=%s&digits=%d&period=%d",
		t.Issuer, t.Account, EncodeSecret(secret), t.Issuer, strings.ToUpper(t.Algorithm), t.Digits, int(t.Period/time.Second))
}
