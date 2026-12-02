package main

import "regexp"

// excludedByPolicy lists upstream rules that are valid but deliberately not
// used, with the reason that ends up in the generated file. The generic rule
// matches any identifier-ish word followed by a separator and a high entropy
// value; on source code that costs about as much as all other rules together
// and redacts identifiers. The hand-written secret-assignment rule covers the
// same ground with credential-name segments and value plausibility checks. The
// upstream sourcegraph pattern has a bare 40 hex digit alternative, which is
// the shape of every git commit id; the hand-written sourcegraph-token rule
// keeps the prefixed forms only.
//
//nolint:gosec // The strings are reasons for leaving rules out; the word "secret" in them is prose, not a credential.
func excludedByPolicy() map[string]string {
	return map[string]string{
		"generic-api-key":          "superseded by the hand-written secret-assignment rule (slower, lower precision on code)",
		"sourcegraph-access-token": "bare 40 hex digit alternative matches git commit ids; replaced by sourcegraph-token",
	}
}

// literalSecret matches allowlist entries that are plain example credentials,
// for example the keys published in a vendor's documentation. They are stored
// as SHA-256 digests so the data does not contain secret-shaped literals that
// every secret scanner would flag.
func literalSecret() *regexp.Regexp {
	return regexp.MustCompile(`^[A-Za-z0-9_\\-]{20,}$`)
}
