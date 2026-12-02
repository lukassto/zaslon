// Package taint keeps per-session trust state in files.
//
// The host starts one hook process per tool call, so nothing can live in
// memory. After untrusted content entered a session (a web fetch, an MCP
// result), [Store.Mark] records it, and later hook processes read it with
// [Store.Get] to raise the bar for risky actions. See
// docs/explanation/untrusted-content.md for the model.
//
// # Tiers
//
// [TierTrusted] is what the human wrote or reviewed. [TierSemi] is data the
// user did not write but that is not attacker controlled by default, such as a
// file read from outside the project. [TierUntrusted] is third party content:
// web pages, MCP output, issue text. A session's tier is the highest tier ever
// marked and never goes down, only [Store.Clear] (a human action) resets it.
//
// # Fail closed
//
// A missing state file is a clean session, because that is what a session that
// never read anything looks like. Everything else that prevents reading the
// state is treated as taint: a corrupt file, an unknown format version, an
// oversized file, a file that is not a regular file, an unreadable file.
// [Store.Get] then returns Tainted=true at [TierUntrusted] together with an
// error, so a caller that ignores the error still fails closed and a caller
// that wants to explain the situation can. [Store.Mark] on a corrupt file
// rewrites it from that same pessimistic base, so a damaged file never lowers
// the tier.
//
// # Storage
//
// One JSON file per session in a private directory, named by the SHA-256 of
// the session id. The id comes from the host and is untrusted, so it never
// reaches the file system as a name. Writes go to a temporary file in the same
// directory, are fsynced and renamed over the target, so a reader sees the old
// or the new state, never a mix. Writers take an exclusive lock on a lock file
// so that two hook processes cannot lose each other's update. Readers do not
// lock, the atomic rename is enough for them.
//
// # Configuration
//
// Limits, lock timing, the state directory rules and the tool classification
// are data in data/taint.yaml. [New] takes a validated [Config] and injected
// dependencies ([Deps]); [Open] wires the real clock, file system and locks
// with the embedded defaults.
package taint
