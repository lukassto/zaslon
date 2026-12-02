# Verdicts

The verdict model and what each agent host can honour. The host table is a verified snapshot as of December 2026 and changes with the hosts.

## The model

| Verdict | Meaning |
|---|---|
| `allow` | Proceed without a prompt from Zaslon. |
| `ask` | A human decides. The reason is shown with the prompt. |
| `deny` | Do not run. The reason is returned to the agent. |
| `defer` | Stop and let a human resume later. Only for non-interactive runs, only some hosts. Zaslon does not emit it. |

When several rules match, the strictest verdict wins. Order of strictness: deny, defer, ask, allow (the same order Claude Code uses across multiple hooks).

A redirect is not a fourth verdict. It is an `ask` or an `allow` that carries a rewritten tool input, see [redirect](policy.md#redirect).

A reason names the matched rule, shows the parsed intent and never contains the secret it is about. How an agent should read a reason: [denials](../agents/denials.md).

## Mapping to hosts

The adapter for Claude Code maps each verdict to the strictest equivalent its hook protocol offers. A verdict a host cannot express must not become allow.

| Host | allow | ask | deny | Rewrite input | Replace output | Notes |
|---|---|---|---|---|---|---|
| Claude Code | Yes | Yes | Yes | Yes (`updatedInput`, replaces the whole input) | Yes (`updatedToolOutput` in PostToolUse, after the tool ran) | `defer` works only with `-p` and a single tool call. Deny and ask rules in the user's settings still apply after an allow. For crashes and `onFailure`, see [how it works](../explanation/how-it-works.md#fail-closed-to-the-human). |
| OpenAI Codex CLI | Yes | No | Yes | Yes, only with allow | Not checked | `ask` is parsed but not implemented: the hook run is marked failed and the tool call continues. Hosted tools such as web search are not covered. A guard for it has to answer deny instead of ask. |
| Gemini CLI | Yes | Not documented | Yes | Yes (`BeforeTool` can rewrite arguments) | Not checked | Only allow and deny are documented for `BeforeTool`. |
| Cursor | Not verified | Not verified | Not verified | Not verified | Not verified | The documentation page could not be verified in this review. |

The rows for the other hosts record what they honour. Zaslon has an adapter for Claude Code only.

## Claude Code details

Hook output for a PreToolUse event goes inside `hookSpecificOutput`:

```json
{
  "hookSpecificOutput": {
    "hookEventName": "PreToolUse",
    "permissionDecision": "ask",
    "permissionDecisionReason": "zaslon: ask [database.sql-destructive] psql would run a statement that drops or empties data (-c DROP TABLE users)."
  }
}
```

- For `ask` the reason is shown to the user, for `deny` to Claude.
- Exit code 2 blocks the call and the stderr text is the reason. A JSON `allow` does not override it.
- Output replacement in PostToolUse: for built-in tools the replacement must match the tool's output shape (for Bash: `stdout`, `stderr`, `interrupted`, `isImage`), otherwise the original output is used. For MCP tools the output is passed through without schema validation. The tool has already run, and telemetry may hold the original output.

An allow verdict writes no `permissionDecision` unless the config key `hook.emit_allow` is true, so the host's own permission prompt still applies. Keep it false.

## Verified on

2026-12-01. Claude Code: <https://code.claude.com/docs/en/hooks> (exit codes, `onFailure`, PreToolUse decision control, PostToolUse output replacement). Codex: <https://learn.chatgpt.com/docs/hooks>, the redirect target of developers.openai.com/codex/hooks. Gemini CLI: <https://geminicli.com/docs/hooks/reference/>. Cursor: not verified, the documentation URL redirected to an unrelated domain. Output replacement for Codex and Gemini CLI: not verified.
