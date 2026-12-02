package secrets

import (
	"encoding/base64"
	"strings"
	"testing"
)

// TestDecodeKnownGaps pins the encodings that are not stopped, so a change in
// either direction is a visible decision. They are listed as known gaps in
// docs/explanation/what-we-do-not-stop.md.
func TestDecodeKnownGaps(t *testing.T) {
	key := cat("AK", "IA", rnd(41, alphaUpper32, 16))
	b64 := func(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }
	rot13 := strings.Map(func(r rune) rune {
		switch {
		case r >= 'A' && r <= 'Z':
			return 'A' + (r-'A'+13)%26
		case r >= 'a' && r <= 'z':
			return 'a' + (r-'a'+13)%26
		}
		return r
	}, key)
	gaps := map[string]string{
		"depth-three":     b64(b64(b64(key))),
		"reversed-base64": reverseString(b64(key)),
		"rot13":           rot13,
	}
	for name, in := range gaps {
		t.Run(name, func(t *testing.T) {
			if out, f := tr().Redact(in); len(f) != 0 || out != in {
				t.Errorf("known gap %s is now stopped: move it to the golden cases and update the docs", name)
			}
		})
	}
}
