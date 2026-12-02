# 0007: Redaction lives in this repository

Status: accepted, 2026-12-01.

## Context

The redactor replaces secret-shaped values in tool output with typed placeholders. A standalone redaction tool could be a separate project, but it is tied to the hook: it runs after the tool and answers through the host's output replacement.

## Decision

- The redactor is a package of this repository, not a separate repository.
- It also has its own command: `zaslon redact` reads standard input and writes standard output, so it is useful in logs and pipelines without an agent.
- The package stays internal until another program needs it as a library. Then it moves to a public package and, if there is demand, to its own module.
- No network code in the redactor. It never checks a secret against a live service.

## Consequences

- One release, one set of docs and one issue tracker.
- The standalone command gives the redactor its own audience at no extra repository cost.
- The rule set derives from MIT-licensed sources and is generated at build time. Sources and notices are in `THIRD_PARTY_NOTICES.md`.
