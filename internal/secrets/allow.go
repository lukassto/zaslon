package secrets

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"strings"

	"github.com/lukassto/zaslon/internal/secrets/internal/spec"
)

// compiledAllow is an allowlist block with its regexes compiled.
type compiledAllow struct {
	regexes   []*regexp.Regexp
	digests   map[string]struct{}
	stopwords []string
	target    string
}

// compileAllows compiles allowlist blocks. A pattern that does not compile is
// an error: dropping it would silently allow less, and the caller turns the
// error into the strict outcome.
func compileAllows(defs []spec.Allow) ([]compiledAllow, error) {
	out := make([]compiledAllow, 0, len(defs))
	for i := range defs {
		d := &defs[i]
		c := compiledAllow{target: d.Target, stopwords: d.Stopwords}
		for _, p := range d.Regexes {
			re, err := regexp.Compile(p)
			if err != nil {
				return nil, fmt.Errorf("compile allowlist regex: %w", err)
			}
			c.regexes = append(c.regexes, re)
		}
		if len(d.SecretSHA256) > 0 {
			c.digests = make(map[string]struct{}, len(d.SecretSHA256))
			for _, h := range d.SecretSHA256 {
				c.digests[h] = struct{}{}
			}
		}
		out = append(out, c)
	}
	return out, nil
}

// allowCheck is one regex match under test: the whole match and the secret span
// inside the scanned chunk.
type allowCheck struct {
	text        string
	ms, me      int
	secretStart int
	secretEnd   int
}

// allowed reports whether any allowlist suppresses the candidate.
func allowed(allows []compiledAllow, c allowCheck) bool {
	secret := c.text[c.secretStart:c.secretEnd]
	var lower string
	for i := range allows {
		a := &allows[i]
		if a.regexAllows(c, secret) || a.digestAllows(secret) {
			return true
		}
		if len(a.stopwords) > 0 {
			if lower == "" {
				lower = strings.ToLower(secret)
			}
			if containsAny(lower, a.stopwords) {
				return true
			}
		}
	}
	return false
}

func containsAny(s string, subs []string) bool {
	for _, w := range subs {
		if strings.Contains(s, w) {
			return true
		}
	}
	return false
}

func (a *compiledAllow) regexAllows(c allowCheck, secret string) bool {
	for _, re := range a.regexes {
		var target string
		switch a.target {
		case spec.TargetMatch:
			target = c.text[c.ms:c.me]
		case spec.TargetLine:
			target = lineAround(c.text, c.ms, c.me)
		default:
			target = secret
		}
		if re.MatchString(target) {
			return true
		}
	}
	return false
}

func (a *compiledAllow) digestAllows(secret string) bool {
	if a.digests == nil {
		return false
	}
	sum := sha256.Sum256([]byte(secret))
	_, ok := a.digests[hex.EncodeToString(sum[:])]
	return ok
}

// lineAround returns the full line or lines touched by text[s:e].
func lineAround(text string, s, e int) string {
	start := strings.LastIndexByte(text[:s], '\n') + 1
	end := len(text)
	if i := strings.IndexByte(text[e:], '\n'); i >= 0 {
		end = e + i
	}
	return text[start:end]
}
