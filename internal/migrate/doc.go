// Package migrate upgrades the documents Zaslon reads from disk to the
// format version this build knows.
//
// Every versioned file format has a [Format]: the name of its version field,
// the oldest version still read and the current one. A document without the
// field is version 0, which is how every file looked before versioning. The
// steps between two versions are small pure functions over a yaml.Node, so
// comments and key order survive (blank lines do not: the YAML library drops
// them, and `zaslon migrate` shows the diff before it writes). They live in this package and are tested
// against embedded fixtures.
//
// Two rules hold for every caller:
//
//   - A document with a newer version than the build knows is refused with a
//     [NewerError]. A build never guesses at a format it has not seen.
//   - Migration is forward only and happens in memory. Writing the result back
//     is a separate act that only a person triggers (`zaslon migrate`).
//
// The package has no dependency on other Zaslon packages, so the loaders of
// every format can use it.
package migrate
