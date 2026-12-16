// Package bundle writes and checks a verified excerpt of the audit log: a
// single file that someone else can check offline, with no access to the log.
//
// # What a bundle holds
//
// The chain of package audit links every entry to the one before it, and an
// anchor (package anchor) states that the entry at position N has a given hash,
// optionally under an ed25519 signature. An excerpt is therefore proven when
// every entry from the first shown one to the anchored head is accounted for:
//
//   - a selected entry is carried as its stored line, byte for byte, already
//     redacted as the log itself is;
//   - an entry in between that was not selected is carried as an
//     [audit.Commitment], enough to compute its hash but not its text;
//   - the covering anchor, the one with the smallest count that is not below
//     the newest selected entry, is carried as its stored line.
//
// [Verify] recomputes every hash from the first shown entry on, requires the
// last to be the anchored head, and so fixes the position of every shown entry
// in the chain.
//
// # What it proves, and what it does not
//
// It proves that each shown entry is, byte for byte, the entry that stood at
// its position in a chain whose entry at the anchored count has the anchored
// head, and that no entry between the first shown one and that head was
// removed, added or reordered. With an anchor whose key the verifier pinned, it
// shows the anchor was made by the holder of that key.
//
// It does not prove that the exporter selected honestly: omitted entries are
// there, but nothing says what they are. It says nothing about entries before
// the first shown one or after the anchored head. It does not prove that the
// log was untouched before the anchor was made, which is what an anchor can
// never prove. The anchor key sits in the vault of the exporting machine: with
// the file vault, a process of the same user can sign. The digest and the
// manifest catch accidents, not forgery.
//
// # Format
//
// One JSON object, see [Document]. The writer is deterministic and the reader
// accepts exactly the writer's spelling of what it parsed, so every byte of a
// bundle matters. A file is untrusted input: [Verify] caps the size, refuses
// unknown fields and versions, and never trusts a count the file states.
package bundle
