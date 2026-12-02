// Package audit writes an append-only, hash-chained JSONL log of guard
// decisions, so that edits, deletions and reordering are detectable.
//
// # Format
//
// One JSON object per line. Every entry carries the SHA-256 of the previous
// line's entry in "prev" and its own hash in "hash". The hash covers the
// canonical JSON of the entry without the "hash" field, which includes "prev",
// so changing, removing or reordering any line breaks the chain from that point
// on. [Verify] also requires every line to be byte for byte the canonical
// encoding, so whitespace edits, duplicate keys and unknown fields are caught.
//
// The log never holds command text or content. It holds a SHA-256 of the input
// and, if the caller supplies one, a redacted preview of at most Config.Limits.MaxPreview bytes (200 by default). The
// session id is stored only as a truncated hash.
//
// # What the chain proves
//
// It detects accidental damage and edits that do not rebuild the whole chain.
// It does not stop an attacker with write access from recomputing all hashes
// after their edit, or from deleting lines at the very start or end of a file:
// without an external anchor (a hash kept elsewhere) a chain the writer can
// rewrite proves little. [Report.LastHash] is meant to be that anchor.
//
// # Concurrency and crashes
//
// Every hook is its own process, so [Log.Append] takes an exclusive lock on
// "<log>.lock" around reading the last hash and writing the entry, and each
// entry is written with one O_APPEND write. If a crash tears the final line,
// the next Append removes the torn fragment before continuing the chain, and
// [Verify] flags a torn final line instead of failing the whole file. Entries
// are not fsynced one by one: a power loss may drop the newest entries, but
// the lock and the single write keep the file a valid chain.
//
// # Configuration
//
// Field caps, lock timing, rotation defaults, file names and the genesis
// value are data in data/audit.yaml. [New] takes a validated [Config] and
// injected dependencies ([Deps]); [Open] wires the real clock, file system and
// locks with the embedded defaults.
package audit
