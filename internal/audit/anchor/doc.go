// Package anchor makes the audit log tamper evident against a rewrite.
//
// The hash chain of package audit proves that a log is consistent with
// itself. A process that can write the file can still cut off the tail or
// regenerate the whole chain, and the result verifies. An anchor is a small
// checkpoint (entry count, head hash, time, hash of the previous anchor) that
// lives somewhere the writer of the log cannot reach: a file in the managed
// config directory, the input of a user defined command, or a piece of paper.
// [Check] then proves that the anchored head is still at the anchored
// position of the chain. Anchors can carry an ed25519 signature.
//
// The package has no network code and never runs in the hook: the hook only
// appends to the public chain and needs no key. Everything that touches the
// outside world (files, commands, key stores) is an interface here and is
// wired in cmd/zaslon, so tests use fakes.
package anchor
