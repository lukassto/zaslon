// Package ledger is the append-only, hash-chained record of held-out
// evaluations. It lives outside every working tree, so a run in a scratch copy
// of the repository cannot go unrecorded, and it holds the sealed registry: one
// SHA-256 per normalised case input of every sealed corpus, never the corpus
// itself. The package does no I/O of its own; the harness hands it a [Store].
package ledger
