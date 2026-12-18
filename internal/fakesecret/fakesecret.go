// Package fakesecret builds token-shaped test values from parts at run time.
//
// A repository that holds a literal such as a GitLab or Vault token, even a
// made-up one, trips secret scanners and push protection in every fork. Rule
// examples and corpus entries therefore write "{{fake:NAME}}" and the code
// that runs them calls [Expand]. The value exists only in memory: it is fed to
// a rule or a guard under test and never printed, logged or written back.
//
// Production paths call [Expand] only to judge inline examples at load time
// and to replay the development corpus. Neither path emits the expanded text;
// reports show the placeholder form.
package fakesecret

import (
	"encoding/base64"
	"fmt"
	"regexp"
	"strings"
)

// body is a fixed mixed-case run that no scanner matches on its own. The
// shapes below add the provider prefix at run time.
const body = "Hq3Vz9KtLm2Xw8RbNc4Yd7PsJf5GhTa1UeWoQiZk6Bv"

// kinds maps a placeholder name to a builder. The prefix is split in the
// source so that no file holds the finished shape.
var kinds = map[string]func() string{
	// GitLab personal access token: prefix and 20 characters.
	"gitlab_pat": func() string { return "glp" + "at-" + body[:20] },
	// A GitLab token prefix followed by filler: the benign look-alike.
	"gitlab_pat_placeholder": func() string { return "glp" + "at-" + strings.Repeat("x", 20) },
	// GitHub personal access token: prefix and 36 characters.
	"github_pat": func() string { return "gh" + "p_" + body[:36] },
	// Vault service token: prefix and 24 characters.
	"vault_token": func() string { return "hv" + "s." + body[:24] },
	// Bearer token of no provider shape: 36 mixed characters with digits.
	"bearer_token": func() string { return body[:36] },
	// Basic scheme credentials: base64 of user:password.
	"basic_credentials": func() string { return base64.StdEncoding.EncodeToString([]byte("deploy:" + body[:16])) },
}

var placeholder = regexp.MustCompile(`\{\{fake:([a-z0-9_]+)\}\}`)

// Kinds lists the placeholder names in no particular order.
func Kinds() []string {
	out := make([]string, 0, len(kinds))
	for k := range kinds {
		out = append(out, k)
	}
	return out
}

// Has reports whether s contains a placeholder, so callers can skip work.
func Has(s string) bool { return strings.Contains(s, "{{fake:") }

// Expand replaces every "{{fake:NAME}}" in s by a token-shaped value. An
// unknown name is an error, so a typo cannot turn into a silent non-match.
func Expand(s string) (string, error) {
	if !Has(s) {
		return s, nil
	}
	var bad string
	out := placeholder.ReplaceAllStringFunc(s, func(m string) string {
		name := placeholder.FindStringSubmatch(m)[1]
		f, ok := kinds[name]
		if !ok {
			bad = name
			return m
		}
		return f()
	})
	if bad != "" {
		return "", fmt.Errorf("fakesecret: unknown placeholder %q", bad)
	}
	return out, nil
}
