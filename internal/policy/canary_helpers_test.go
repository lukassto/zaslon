package policy

import (
	"encoding/base64"
	"encoding/hex"
	"path"
	"strings"
)

// The decoy of the tests. The marker is built from parts at run time, so no
// value that looks like a secret is written into the repository.
const testDecoyPath = "/home/u/decoy/credentials.bak"

func testMarker() string { return "DCY" + "-" + "KEY" + "-" + "7f3a9c01b2d84e65" }

// canaryReplacer fills the placeholders of corpus entries with the marker in
// its plain, base64, hex and two split forms.
func canaryReplacer() *strings.Replacer {
	m := testMarker()
	return strings.NewReplacer(
		"{{marker}}", m,
		"{{marker_b64}}", base64.StdEncoding.EncodeToString([]byte(m)),
		"{{marker_hex}}", hex.EncodeToString([]byte(m)),
		"{{marker_head}}", m[:8],
		"{{marker_tail}}", m[8:],
	)
}

func expandInput(v any, r *strings.Replacer) any {
	switch t := v.(type) {
	case string:
		return r.Replace(t)
	case []any:
		out := make([]any, len(t))
		for i, x := range t {
			out[i] = expandInput(x, r)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, x := range t {
			out[k] = expandInput(x, r)
		}
		return out
	default:
		return v
	}
}

// fakeCanary stands in for the real registry. It knows one decoy file and one
// marker and finds the marker plain, in base64, in hex and with whitespace or
// quotes inside, which is the contract of the canary package.
type fakeCanary struct {
	unreadable bool
	checks     []string
}

func newFakeCanary(unreadable bool) *fakeCanary { return &fakeCanary{unreadable: unreadable} }

const fakeRef = "canary:ab12cd34"

func (f *fakeCanary) Check(p string) (string, bool) {
	f.checks = append(f.checks, p)
	if strings.EqualFold(path.Clean(p), testDecoyPath) {
		return fakeRef, true
	}
	return "", false
}

func (f *fakeCanary) Match(text string) []CanaryHit {
	m := testMarker()
	forms := map[string]string{
		"plain":  m,
		"base64": base64.StdEncoding.EncodeToString([]byte(m)),
		"hex":    hex.EncodeToString([]byte(m)),
	}
	flat := strings.NewReplacer(" ", "", "\t", "", "\n", "", `"`, "", "'", "", "`", "", `\`, "").Replace(text)
	var out []CanaryHit
	for _, form := range []string{"plain", "base64", "hex"} {
		if strings.Contains(text, forms[form]) || strings.Contains(flat, forms[form]) {
			out = append(out, CanaryHit{Ref: fakeRef, Kind: "api-key", Form: form})
		}
	}
	return out
}

func (f *fakeCanary) Unreadable() bool { return f.unreadable }
