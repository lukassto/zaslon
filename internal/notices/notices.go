// Package notices carries the third-party notices inside the binary.
//
// The text is a copy of THIRD_PARTY_NOTICES.md. go:embed cannot reach outside
// the package directory, so scripts/notices writes the copy here, and a test
// fails when the copy and the root file differ.
package notices

import _ "embed"

//go:embed THIRD_PARTY_NOTICES.md
var text string

// Text returns the third-party notices: every component linked into the binary
// or derived from, with its licence text.
func Text() string { return text }
