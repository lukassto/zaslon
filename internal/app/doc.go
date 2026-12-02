// Package app wires the policy engine to the host. It maps the host's hook
// input to a policy call, asks a [Judge], records the outcome in the audit log
// and implements the PostToolUse side: marking untrusted content in the
// session's taint state and removing secrets from tool output.
//
// The package depends on small interfaces ([Judge], [TaintStore], [AuditSink],
// [Notifier]) that the composition root fills, so every behaviour here is
// tested with fakes. It owns no file paths, environment lookups or clocks.
package app
