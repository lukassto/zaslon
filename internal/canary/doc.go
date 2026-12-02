// Package canary plants decoy credentials and recognises them again.
//
// A canary is a file with fake secret-shaped values that no legitimate
// workflow reads. Two signals follow from it. A read of the decoy path is a
// high confidence sign that the agent is searching for credentials ([Snapshot.Check]).
// The decoy values appearing anywhere else, in a command, a URL or a tool
// output, mean that the agent read the decoy and is about to use or send it
// ([Snapshot.Match]).
//
// # Safety of the values
//
// Nothing generated here can be valid anywhere. Every kind has a value that is
// invalid by construction: a character outside the real alphabet at a fixed
// position (an AWS style key id) or a checksum that is wrong on purpose (a
// GitHub style token). Formats live in assets/formats.yaml.
//
// # Matching
//
// The registry keeps short anchors of the random part of each value, never the
// whole value. [Matcher.Match] searches anchors in plain form and in base64,
// base64url, hex and percent encoded form, in the text as given and again with
// whitespace and quotes removed, so values split by a shell or a line wrap are
// found. One Aho-Corasick pass per view makes the cost linear in the text, and
// texts above the configured size are scanned at head and tail only.
// Hits carry a short hash reference such as canary:ab12cd34, never a value.
//
// # Storage
//
// One JSON record per canary in a private directory (0700, files 0600), written
// atomically under an exclusive lock. Records are validated strictly on load:
// a record that does not parse, whose hash does not match its anchors or whose
// name does not match its id is reported as corrupt and skipped, so a damaged
// registry can neither crash nor silently shrink the match set without an
// error. Real file access, clock and randomness are injected, see [Deps].
package canary
