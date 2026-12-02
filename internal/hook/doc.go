// Package hook is the host adapter for Claude Code hooks. It parses the hook
// input, hands it to an Evaluator and writes the documented JSON response.
//
// The package is the fail-closed wrapper of Zaslon. Claude Code treats a hook
// that crashes or exits with a code other than 0 or 2 as a non-blocking error
// and lets the tool call proceed, so every failure inside Run is turned into
// an "ask" answer with exit code 0 instead of an exit code the host ignores.
//
// Facts about the host that this package relies on (checked against
// https://code.claude.com/docs/en/hooks on 2026-12-01):
//
//   - Exit code 2 blocks, and a JSON "allow" cannot override it.
//   - PreToolUse decisions live in hookSpecificOutput.permissionDecision
//     (allow, deny, ask or defer). Deny and ask rules of the user still apply
//     after an allow.
//   - PostToolUse cannot block, it can only replace the output with
//     updatedToolOutput (which must match the tool's output shape) or add
//     additionalContext.
package hook
