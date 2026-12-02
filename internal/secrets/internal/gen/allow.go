package main

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"

	"github.com/lukassto/zaslon/internal/secrets/internal/spec"
)

// usable reports whether an allowlist can be evaluated without a file path.
// An allowlist that requires a path match (condition AND) or consists of paths
// only can never fire on tool output, so it is dropped.
func usable(a tomlAllowlist) bool {
	if len(a.Paths) > 0 && (strings.EqualFold(a.Condition, "AND") || len(a.Regexes)+len(a.Stopwords) == 0) {
		return false
	}
	return len(a.Regexes)+len(a.Stopwords) > 0
}

// convertAllow maps an upstream allowlist to the data form.
func convertAllow(a tomlAllowlist) spec.Allow {
	literal := literalSecret()
	var out spec.Allow
	for _, r := range a.Regexes {
		if literal.MatchString(r) {
			sum := sha256.Sum256([]byte(strings.ReplaceAll(r, `\`, "")))
			out.SecretSHA256 = append(out.SecretSHA256, hex.EncodeToString(sum[:]))
			continue
		}
		out.Regexes = append(out.Regexes, r)
	}
	out.Stopwords = lowerAll(a.Stopwords)
	out.Target = a.RegexTarget
	return out
}

func lowerAll(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	out := make([]string, len(in))
	for i, s := range in {
		out[i] = strings.ToLower(s)
	}
	return out
}
