package secrets

import (
	"reflect"
	"strings"
	"testing"
)

// maxPlaceholder bounds how much longer than its span a replacement can be: the
// fixed prefix, a rule id and the closing bracket. Rule ids are short.
func maxPlaceholder() int {
	ph := tr().limits.Placeholder
	return len(ph.Prefix) + 64 + len(ph.Suffix)
}

// FuzzRedact checks the invariants that must hold for any input, however
// hostile: no panic, bounded output, idempotence, ordered non-overlapping valid
// findings and no leak of a long finding's bytes. The input is attacker
// controlled by definition.
func FuzzRedact(f *testing.F) {
	for _, tc := range goldenCases() {
		in, _ := tc.build()
		f.Add(in)
	}
	for _, seed := range []string{
		"", "[REDACTED:", "[REDACTED:x]", "-----BEGIN PRIVATE KEY-----", "-----BEGIN PRIVATE KEY-----\n",
		"password=", "password=\x00\x00\x00\x00", "\"Env\": [", "\"sensitive\": true \"value\"", "kind: Secret\ndata:\n",
		"kind: Secret\ndata:\n  a: |\n    b\n", "://:@", "Authorization:", "machine a.b password ",
		strings.Repeat("{", 5000), strings.Repeat("\"Env\":[", 300), strings.Repeat("-----BEGIN PRIVATE KEY-----", 50),
		"\xff\xfe\xfd token=\xff\xfe\xfd\xfc\xfb\xfa\xf9\xf8", "A=1\nB=2\nC=3\nD_TOKEN=\"x\"\n",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, in string) {
		out, findings := tr().Redact(in)
		if len(out) > len(in)+len(findings)*maxPlaceholder() {
			t.Fatalf("output of %d bytes is too long for %d input bytes and %d findings", len(out), len(in), len(findings))
		}
		prev := 0
		for i, fd := range findings {
			if fd.Rule == "" || fd.Start < prev || fd.End <= fd.Start || fd.End > len(in) {
				t.Fatalf("finding %d invalid: rule %q span [%d,%d) after %d, input %d bytes", i, fd.Rule, fd.Start, fd.End, prev, len(in))
			}
			prev = fd.End
			// A long finding must not survive anywhere in the output. Short
			// ones may legitimately appear as ordinary words.
			if fd.End-fd.Start >= 12 {
				ph := tr().limits.Placeholder
				placeholder := ph.Prefix + fd.Rule + ph.Suffix
				orig := in[fd.Start:fd.End]
				if orig != placeholder && !strings.Contains(placeholder, orig) && strings.Contains(out, orig) {
					t.Fatalf("finding %d (rule %q, %d bytes) is still present in the output", i, fd.Rule, len(orig))
				}
			}
		}
		again, againFindings := tr().Redact(out)
		if again != out {
			t.Fatalf("not idempotent: second pass changed %d findings into %d", len(findings), len(againFindings))
		}
		if len(findings) == 0 && out != in {
			t.Fatal("output changed without findings")
		}
		out2, findings2 := tr().Redact(in)
		if out2 != out || !reflect.DeepEqual(findings, findings2) {
			t.Fatal("not deterministic")
		}
	})
}

// FuzzCredentialPath checks that arbitrary paths and home directories never
// panic, give deterministic answers and, when they match, fill every field.
func FuzzCredentialPath(f *testing.F) {
	for _, tc := range pathCases() {
		f.Add(tc.path, tc.home)
	}
	for _, p := range []string{
		"", "~", "~/", "~~", "~/.", "~/..", "$", "${", "${}", "$HOME", "$HOME/", "%", "%%", "%A", "%APPDATA%", "{", "{a,b}", "[", "[]", "*", "**",
		"/../../..", `\\?\C:\x`, "C:", "C:/", "a\x00b", "./.", strings.Repeat("{a,b}", 100), strings.Repeat("../", 3000), strings.Repeat("*", 500),
	} {
		f.Add(p, "/home/dev")
	}
	f.Fuzz(func(t *testing.T, p, home string) {
		for _, fold := range []bool{false, true} {
			m, ok := trFold(fold).CredentialPath(p, home)
			m2, ok2 := trFold(fold).CredentialPath(p, home)
			if ok != ok2 || m != m2 {
				t.Fatal("not deterministic")
			}
			if ok && (m.Rule == "" || m.Category == "" || m.Why == "") {
				t.Fatalf("match with empty fields: %+v", m)
			}
			if !ok && m != (PathMatch{}) {
				t.Fatalf("non-match carries data: %+v", m)
			}
		}
	})
}

// FuzzSecretCommand checks the command classifier against arbitrary words.
func FuzzSecretCommand(f *testing.F) {
	f.Add("kubectl", "get secret -o yaml")
	f.Add("env", "")
	f.Add("", "")
	f.Fuzz(func(t *testing.T, name, args string) {
		m, ok := tr().SecretCommand(name, strings.Fields(args))
		if ok && (m.Rule == "" || m.Category == "" || m.Why == "") {
			t.Fatalf("match with empty fields: %+v", m)
		}
	})
}
