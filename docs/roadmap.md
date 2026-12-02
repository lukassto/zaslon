# Roadmap

Dates are deliberately absent. The versions are minor releases before 1.0, see [ADR 0004](adr/0004-release-train.md). A version is released only when its gate holds.

## 0.2

The list comes from the failure analysis of the second held-out corpus, see [evidence](explanation/evidence.md).

- **MCP trust once per server.** With no trusted server, every MCP call asks. Trusting a server once, by name and pin, removes 10 of the 23 false alarms of the held-out run.
- **Temporary paths with variables.** A recursive delete of a path below `$TMPDIR` or a `mktemp` result should not ask.
- **`openssl` and certificate files.** Reading a `.pem` and writing a key or certificate inside the project should not ask.
- **Multi-line commit messages.** A commit message that spans lines should not ask.
- **Rule families for `rce` and `supply-chain`.** They have the highest missed rates on the held-out corpus, 35 and 31 percent.
- **A third, fresh held-out corpus.** The second one is development data once the rules change again. The result is reported once, at a frozen commit.
- **A signed precomputed bundle format.** A signed bundle that carries precompiled rule tables, so the hook parses no YAML after a rules update, see [rules bundles](explanation/rules-bundles.md).
- **Verification on real Windows.** The Windows tests run on a CI runner without a console. The real console calls need a real Windows machine, see [platforms](reference/platforms.md).
- **Hook-level limits.** Write down, per host, what a hook cannot see (content of a script, a file written earlier, another program's effect), and where a rule can help and where it cannot, see [what Zaslon does not stop](explanation/what-we-do-not-stop.md).

## Gates

| Version | Theme | Gate |
|---|---|---|
| 0.1 | Ask well, secrets, self-protection, trust, observability | The prompt shows parsed intent, rule id and the agent's `# reason:` labelled unverified. Bash is parsed to a syntax tree, anything dynamic or unparseable asks, every internal error fails closed. Credential path rules, the output redactor, guard file protection, session taint, `explain`, `test`, `update`, canary files and the hash-chained audit log. |
| 0.2 | Fewer false alarms, wider rules | The list above, with a fresh held-out corpus evaluated once. |
| 0.9 | Hardening | Public bypass corpus and the [what Zaslon does not stop](explanation/what-we-do-not-stop.md) page complete. Outside review requested. |
| 1.0 | Stable | Policy format and CLI frozen, see [compatibility](reference/compatibility.md). |

## Not planned

- A mobile approval app.
- An MCP gateway or any proxy that sees network traffic. A hook cannot see it, use a proxy or a sandbox next to Zaslon.
- An opaque risk score.
- A terminal UI.
- A model call in the hook path. Zaslon stays deterministic and local.
- A claim that Zaslon replaces a sandbox, narrow credentials or backups.
