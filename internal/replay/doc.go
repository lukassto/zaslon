// Package replay judges past agent transcripts against the current policy.
//
// It reads Claude Code and Codex CLI session files as a stream, turns every
// tool call into a [Call], asks an injected [Evaluator] for a verdict and
// aggregates the answers into a [Report]. Nothing is executed, nothing is
// written, and every command that reaches the report went through the
// injected redactor first.
//
// The package knows no policy engine, no file system and no clock: the
// composition root injects all three, so tests run on in-memory fixtures.
// Parsers are tolerant: a line that does not look like a tool call is
// skipped, never an error, because both transcript formats change often.
package replay
