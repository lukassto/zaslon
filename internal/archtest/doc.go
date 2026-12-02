// Package archtest holds architecture fitness functions: tests that check the
// real import graph of this module against the rules in data/layers.yml. It
// has no production code. Run it with `go test ./internal/archtest/...`.
//
// The rules are data, so a change to the architecture is a reviewed change to
// one YAML file. The checkers themselves are proven by tests on synthetic
// graphs that contain a forbidden edge and a forbidden network dependency.
package archtest
