package fingerprint

import (
	"slices"
	"strings"
	"testing"
)

// dotenvCase is a credential file text and the tokens that are recorded. A case
// with plain set must give exactly what [Tokens] gives, which is the fail-closed
// fallback and the proof that nothing was lost.
type dotenvCase struct {
	name  string
	text  string
	want  []string
	plain bool
}

func dotenvCases() []dotenvCase {
	s1, s2, s3 := token(1, 32), token(2, 40), token(3, 24)
	return []dotenvCase{
		// Public values that the old rule recorded or could record.
		{name: "public API URL variable", text: "NEXT_PUBLIC_API_URL=https://api.example.org/v1\n"},
		{name: "plain URL, quoted, no prefix", text: "API_BASE=\"https://staging-api.example.org/v1/\"\n"},
		{name: "host with digits", text: "APP_HOST=my-app2-staging.eu-west-1.example.org\n"},
		{name: "host with port", text: "APP_HOST=my-app2.example.org:8443\n"},
		{name: "path in an Xcode env file", text: "export PODS_ROOT=/Users/someone/Library/Developer/Xcode/DerivedData/App-abcdefghijkl/Pods\n"},
		{name: "relative path", text: "export WITH_ENV=\"../node_modules/react-native/scripts/xcode/with-environment.sh\"\n"},
		{name: "command substitution", text: "export NODE_BINARY=$(command -v node)\n"},
		{name: "nested expansion in a path", text: "export X=\"${PODS_ROOT}/$(dirname \"$(command -v node)\")/bin\"\n"},
		{name: "backticks", text: "export NODE_BINARY=`command -v node`\n"},
		{name: "upper case variable", text: "export P=$SRCROOT/build/Products\n"},
		{name: "empty value and blank lines", text: "\nA=\n   \nB=''\n"},
		{name: "windows line ends", text: "NEXT_PUBLIC_API_URL=https://api.example.org/v1\r\n"},
		// Public prefixes skip the value whatever it looks like.
		{name: "NEXT_PUBLIC_", text: "NEXT_PUBLIC_ANALYTICS_ID=" + s1 + "\n"},
		{name: "EXPO_PUBLIC_ quoted", text: "EXPO_PUBLIC_KEY=\"" + s1 + "\"\n"},
		{name: "VITE_ exported", text: "export VITE_KEY='" + s1 + "'\n"},
		{name: "PUBLIC_", text: "PUBLIC_KEY=" + s1 + "\n"},
		{name: "REACT_APP_", text: "REACT_APP_KEY=" + s1 + "\n"},
		{name: "NUXT_PUBLIC_", text: "NUXT_PUBLIC_KEY=" + s1 + "\n"},
		{name: "GATSBY_", text: "GATSBY_KEY=" + s1 + "\n"},
		// The prefix must be at the start of the key, in its case.
		{name: "prefix inside the key is no prefix", text: "MY_NEXT_PUBLIC_KEY=" + s1 + "\n", want: []string{s1}},
		{name: "lower case prefix is no prefix", text: "next_public_key=" + s1 + "\n", want: []string{s1}},
		{name: "similar prefix is no prefix", text: "NEXT_PUBLICKEY=" + s1 + "\n", want: []string{s1}},
		// Secrets stay recorded.
		{name: "plain secret", text: "API_TOKEN=" + s1 + "\n", want: []string{s1}},
		{name: "quoted secret", text: "API_TOKEN=\"" + s1 + "\"\n", want: []string{s1}},
		{name: "single quoted secret with spaces around =", text: "API_TOKEN = '" + s1 + "'\n", want: []string{s1}},
		{name: "exported secret", text: "export API_TOKEN=" + s1 + "\n", want: []string{s1}},
		{name: "secret with trailing comment", text: "API_TOKEN=" + s1 + " # prod\n", want: []string{s1}},
		{name: "secret after a public value", text: "NEXT_PUBLIC_A=https://api.example.org\nAPI_TOKEN=" + s2 + "\n", want: []string{s2}},
		{name: "secret in a comment of a public line", text: "VITE_A=1 # was " + s1 + "\n", want: []string{s1}},
		{name: "secret in a comment line", text: "# API_TOKEN=" + s1 + "\n", plain: true},
		{name: "connection string with user info", text: "DATABASE_URL=postgres://app:" + s1 + "@db.example.org/app\n", plain: true},
		{name: "https URL with user info", text: "REMOTE=https://deploy:" + s1 + "@git.example.org/repo.git\n", plain: true},
		{name: "URL with a token in the query", text: "HOOK=https://hooks.example.org/in?token=" + s1 + "\n", plain: true},
		{name: "URL with a token in the fragment", text: "HOOK=https://hooks.example.org/in#" + s1 + "\n", plain: true},
		{name: "secret path segment of a URL", text: "HOOK=https://hooks.example.org/services/" + s1 + "\n", want: []string{s1}},
		{name: "secret path segment of a path", text: "HOOK=/run/secrets/" + s1 + "\n", want: []string{s1}},
		{name: "JWT", text: "SESSION=eyJ" + s1 + "." + s2 + "." + s3 + "\n", plain: true},
		{name: "dotted secret is no host", text: "K=" + s1 + "." + s2 + "\n", plain: true},
		{name: "secret next to an expansion", text: "K=\"${PREFIX}" + s1 + "\"\n", want: []string{s1}},
		{name: "unclosed expansion stays", text: "K=$(" + s1 + "\n", plain: true},
		{name: "hash with dollar signs", text: "HASH=$2b$12$" + s1 + "\n", plain: true},
		{name: "base64 ending in =", text: "MIIEvQIBADANBgkqhkiG9w0BAQEFAASC" + s1 + "=\n", plain: true},
		{name: "key that is a token", text: s1 + "=" + s2 + "\n", plain: true},
		// Fall back to the plain rule when the line is not an assignment.
		{name: "PEM block", text: "-----BEGIN PRIVATE KEY-----\n" + s1 + "\n" + s2 + "\n-----END PRIVATE KEY-----\n", plain: true},
		{name: "PEM block in quotes", text: "KEY=\"-----BEGIN PRIVATE KEY-----\n" + s1 + "\n-----END PRIVATE KEY-----\"\n", plain: true},
		{name: "JSON credentials", text: "{\n  \"private_key\": \"" + s1 + "\",\n  \"client_email\": \"svc@example.org\"\n}\n", plain: true},
		{name: "netrc", text: "machine git.example.org login deploy password " + s1 + "\n", plain: true},
		{name: "INI", text: "[default]\naws_secret_access_key = " + s1 + "\nregion = eu-west-1\n", want: []string{s1}},
		{name: "unquoted value of two words", text: "K=public " + s1 + "\n", plain: true},
		{name: "text after a closing quote", text: "K=\"public\"" + s1 + "\n", plain: true},
		{name: "unterminated quote", text: "K=\"" + s1 + "\n", plain: true},
		{name: "not a variable name", text: "my key=" + s1 + "\n", plain: true},
		{name: "key starting with a digit", text: "1KEY=" + s1 + "\n", plain: true},
		{name: "upper case scheme", text: "HOOK=HTTPS://hooks.example.org/" + s1 + "\n", want: []string{s1}},
		{name: "scheme that is not listed", text: "REMOTE=ssh://git.example.org/" + s1 + "\n", plain: true},
	}
}

func TestCredentialTokens(t *testing.T) {
	cfg := testConfig(t)
	for _, tc := range dotenvCases() {
		t.Run(tc.name, func(t *testing.T) {
			got := CredentialTokens(tc.text, cfg)
			want := tc.want
			if tc.plain {
				want = Tokens(tc.text, ClassCredentialFile, cfg)
				if len(want) == 0 {
					t.Fatal("a plain case must have tokens, or it proves nothing")
				}
			}
			if !slices.Equal(got, want) {
				t.Errorf("tokens %q, want %q", got, want)
			}
		})
	}
}

// TestCredentialTokensNeverInvents checks the fail-closed direction: every
// recorded value is part of a token of the plain rule, so the new rule can only
// record less, never a different value.
func TestCredentialTokensNeverInvents(t *testing.T) {
	cfg := testConfig(t)
	for _, tc := range dotenvCases() {
		plain := strings.Join(Tokens(tc.text, ClassCredentialFile, cfg), "\n")
		for _, tok := range CredentialTokens(tc.text, cfg) {
			if !strings.Contains(plain, tok) {
				t.Errorf("%s: %q is not part of a plain token", tc.name, tok)
			}
		}
	}
}

// TestOldRulePassedPublicValues records which public-looking values the plain
// rule fingerprinted before CredentialTokens, so the change stays justified.
func TestOldRulePassedPublicValues(t *testing.T) {
	cfg := testConfig(t)
	for _, line := range []string{
		"NEXT_PUBLIC_API_URL=https://api.example.org/v1",
		"export PODS_ROOT=/Users/someone/Library/Developer/Xcode/DerivedData/App-abcdefghijkl/Pods",
		"APP_HOST=my-app2-staging.eu-west-1.example.org",
	} {
		if len(Tokens(line, ClassCredentialFile, cfg)) == 0 {
			t.Errorf("the plain rule no longer records %q", line)
		}
	}
	for _, line := range []string{
		"NEXT_PUBLIC_API_URL_BASE_PATH=1",
		"export NODE_BINARY=$(command -v node)",
		"EXPO_PUBLIC_API_BASE_URL=\"https://staging-api.example.org\"",
	} {
		if got := Tokens(line, ClassCredentialFile, cfg); len(got) != 0 {
			t.Errorf("the plain rule records %q from %q", got, line)
		}
	}
}

func TestPublicPrefixesAreConfigured(t *testing.T) {
	cfg := testConfig(t)
	if len(cfg.Values.Dotenv.PublicPrefixes) == 0 || len(cfg.Values.Dotenv.URLSchemes) == 0 {
		t.Fatal("dotenv rules are missing from the data")
	}
	cfg.Values.Dotenv.PublicPrefixes = nil
	if got := CredentialTokens("NEXT_PUBLIC_K="+token(1, 32), cfg); len(got) != 1 {
		t.Errorf("without prefixes the value must be recorded, got %q", got)
	}
}

// FuzzCredentialTokens feeds arbitrary file text. It must not panic, and every
// recorded value must lie inside a token of the plain rule.
func FuzzCredentialTokens(f *testing.F) {
	for _, tc := range dotenvCases() {
		f.Add(tc.text)
	}
	f.Add("K=$(((((")
	f.Add("K=\"\\")
	f.Add("K=${")
	f.Add("export \t\n=")
	// A stripped expansion leaves a part that is eligible alone while the plain
	// token around it is not.
	f.Add("K=`aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa`0000127`89ABαCX")
	cfg := testConfig(f)
	f.Fuzz(func(t *testing.T, text string) {
		plain := strings.Join(Tokens(text, ClassCredentialFile, cfg), "\n")
		for _, tok := range CredentialTokens(text, cfg) {
			if !strings.Contains(plain, tok) {
				t.Fatalf("%q is not part of a plain token", tok)
			}
		}
		// A public value is never one that stays recorded.
		kept := strings.Join(CredentialTokens(text, cfg), "\n")
		for _, v := range PublicValues(text, cfg) {
			if strings.Contains(kept, v) {
				t.Fatalf("public value %q is also recorded", v)
			}
		}
	})
}

func TestPublicValues(t *testing.T) {
	cfg := testConfig(t)
	s1 := token(1, 32)
	tests := []struct {
		name string
		text string
		want []string
	}{
		{"public prefix", "VITE_KEY=\"" + s1 + "\"\n", []string{s1}},
		{"public URL", "API=https://api.example.org/v1\n", []string{"https://api.example.org/v1"}},
		{"expansion", "NODE=\"$(command -v node)\"\n", []string{"$(command -v node)"}},
		{"secret is not public", "API_TOKEN=" + s1 + "\n", nil},
		{"URL with a secret path is not public", "HOOK=https://hooks.example.org/" + s1 + "\n", nil},
		{"same value public on one line, secret on another", "VITE_KEY=" + s1 + "\nAPI_TOKEN=" + s1 + "\n", nil},
		{"comment line", "# VITE_KEY=" + s1 + "\n", nil},
		{"empty value", "A=\n", nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := PublicValues(tc.text, cfg); !slices.Equal(got, tc.want) {
				t.Errorf("public values %q, want %q", got, tc.want)
			}
		})
	}
}

func TestDumpValueTokens(t *testing.T) {
	cfg := testConfig(t)
	s1, s2 := token(1, 32), token(2, 40)
	tests := []struct {
		name  string
		value string
		want  []string
	}{
		{"path with words", "/tmp/bambu/build-cache-directory/slicer", nil},
		{"home path", "/Users/someone/Library/Developer/Xcode/DerivedData/App-abcdefghijkl/Pods", nil},
		{"relative path", "../node_modules/react-native/scripts/xcode/with-environment.sh", nil},
		{"public URL", "https://api-staging.example.org/v1/public-endpoint", nil},
		{"host with port", "my-app2-staging.eu-west-1.example.org:8443", nil},
		{"expansion", "${PODS_ROOT}/Pods/Target-Support-Files", nil},
		{"real token", s1, []string{s1}},
		{"short token of the finding class", "Qh8nT2vK5xLz", []string{"Qh8nT2vK5xLz"}},
		{"word like token is a finding", "developer-onboarding-group", []string{"developer-onboarding-group"}},
		{"URL with a random path segment", "https://hooks.example.org/services/" + s1, []string{s1}},
		{"path with a random segment", "/var/run/" + s2 + "/sock", []string{s2}},
		{"URL with user info stays whole", "https://user:" + s1 + "@example.org/", []string{"https://user:" + s1 + "@example.org/"}},
		{"mixed path and token", "/tmp/build-cache-directory " + s1, []string{s1}},
		{"too short is nothing", "abc", nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := DumpValueTokens(tc.value, cfg)
			if !slices.Equal(got, tc.want) {
				t.Errorf("tokens %q, want %q", got, tc.want)
			}
			for _, tok := range got {
				if !strings.Contains(tc.value, tok) {
					t.Errorf("token %q lies outside the value", tok)
				}
			}
		})
	}
}

// FuzzDumpValueTokens feeds arbitrary values. The result must lie inside the
// value and be empty when the value would not be recorded whole.
func FuzzDumpValueTokens(f *testing.F) {
	for _, s := range []string{"", "/tmp/bambu/build-cache-directory", "https://example.org/" + token(1, 32), "${A}${", "`", "$(((", token(2, 40), "/a b/" + token(3, 20)} {
		f.Add(s)
	}
	cfg := testConfig(f)
	f.Fuzz(func(t *testing.T, value string) {
		got := DumpValueTokens(value, cfg)
		if len(got) > 0 && !Eligible(value, ClassFinding, cfg) {
			t.Fatalf("recorded %q of an ineligible value", got)
		}
		for _, tok := range got {
			if !strings.Contains(value, tok) {
				t.Fatalf("token %q lies outside the value", tok)
			}
		}
	})
}
