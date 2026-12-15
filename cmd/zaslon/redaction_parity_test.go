package main

import (
	"strings"
	"testing"
)

// Both ways to redact, `zaslon redact` and the post hook for a Bash output,
// give the same answer for the same text. The keys are assembled from parts so
// that no scanner finds a key in this file.
func TestRedactAndPostHookAgreeOnAWSKeys(t *testing.T) {
	docKey := "AKIA" + "IOSFODNN7" + "EXAMPLE"
	docPair := "wJalrXUtnFEMI/" + "K7MDENG/" + "bPxRfiCY" + "EXAMPLEKEY"
	realKey := "AKIA" + "QX7K2M5PLR4TW3NB"
	cases := []struct {
		name     string
		text     string
		redacted bool
	}{
		// The documentation keys of AWS end in EXAMPLE. The rule set keeps them on
		// purpose, see "Example keys" in docs/explanation/redaction.md.
		{"documentation key", "aws_access_key_id = " + docKey, false},
		{"documentation key and secret", "AWS_ACCESS_KEY_ID=" + docKey + "\nAWS_SECRET_ACCESS_KEY=" + docPair + "\n", false},
		{"key in a command line", "aws s3 ls --access-key " + docKey, false},
		{"key of the right shape", "aws_access_key_id = " + realKey, true},
		{"key in a json output", `{"AccessKeyId":"` + realKey + `"}`, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newSandbox(t)
			out, _, code := s.run(t, tc.text, "redact")
			if code != 0 {
				t.Fatalf("redact: exit %d", code)
			}
			viaRedact := out != tc.text
			doc := s.hookDoc("PostToolUse", "parity", "Bash", `{"command":"env"}`,
				`,"tool_response":{"stdout":`+quote(tc.text)+`,"stderr":"","interrupted":false,"isImage":false}`)
			post, stderr, code := s.run(t, doc, "hook", "post")
			if code != 0 {
				t.Fatalf("post: exit %d: %s", code, stderr)
			}
			viaPost := strings.Contains(post, "[REDACTED:")
			if viaRedact != tc.redacted || viaPost != tc.redacted {
				t.Errorf("redact changed the text: %v, post hook redacted: %v, want both %v", viaRedact, viaPost, tc.redacted)
			}
			for _, secret := range []string{docKey, realKey} {
				if tc.redacted && (strings.Contains(out, secret) || strings.Contains(post, secret)) {
					t.Errorf("a redacted output still holds the key")
				}
			}
		})
	}
}
