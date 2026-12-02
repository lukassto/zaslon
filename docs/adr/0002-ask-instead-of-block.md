# 0002: Ask instead of block

Status: accepted, 2026-12-01.

## Context

Guards for coding agents commonly block. Users who are blocked too often switch the guard off, and a blocked agent tends to rewrite the command until it passes. A guard that cannot parse its input must choose between a silent allow, which looks like protection and is not, and a block that may be wrong.

## Decision

The default verdict for risky and for unparseable input is `ask`, with a prompt that shows the parsed intent, the matched rule id and the agent's `# reason:` labelled as unverified. Hard `deny` is reserved for a small set of rules and for policy that a human sets explicitly.

## Consequences

- Fewer reasons to turn the guard off.
- Hosts differ in what they can ask. An adapter for a host without `ask` answers `deny`. See [verdicts](../reference/verdicts.md#mapping-to-hosts).
- The prompt text is part of the product and needs design and testing.
