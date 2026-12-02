# 0008: Credential reads ask, guard files deny

Status: accepted, 2026-12-01. Applies [0002](0002-ask-instead-of-block.md).

## Context

Two kinds of protected paths exist. Credential stores (`.env`, SSH keys, cloud credentials) are sometimes read for a good reason. The guard's own files (hook entries, policy, settings, `.mcp.json`, agent instruction files, shell rc files) are different: an agent that can edit them can switch the guard off.

## Decision

- Reading a credential store or running a command that prints secrets is `ask`. The prompt names the rule, the resolved path and the agent's claimed reason, labelled unverified. Examples and templates such as `.env.example` are allowed.
- Writing to a guard file, or running `update`, `config`, `init` or `uninstall`, is `deny`. The denial says that a person must make the change outside the agent session.
- After untrusted content entered the session (taint), a credential read or network upload that would ask is denied, and one that policy would allow asks.
- A person can change these defaults in policy, except the protection of the guard's own files.

## Consequences

- A person can approve the occasional legitimate secret read, and no prompt appears for harmless files.
- Tampering is stopped without a prompt that could be clicked through by habit.
- Redaction applies to the output of every allowed call, so an approved read does not put the secret into the transcript in clear text.
