# Documentation

Index of the Zaslon documentation.

## Tutorials

- [Getting started](tutorials/getting-started.md): build the binary, see what it stops, register the hooks, check the installation.
- [Stop the same ask from repeating](tutorials/repeated-asks.md): learned approvals, one approved command, and the release of a directory or a session.

## Explanation

- [How it works](explanation/how-it-works.md): the flow of a tool call and why errors fail closed.
- [Architecture](explanation/architecture.md): the layers, who may import whom, how tests enforce it, and the precise network claim.
- [Threat model](explanation/threat-model.md): assets, adversaries, trust boundaries and attack classes mapped to mitigations.
- [Rules bundles](explanation/rules-bundles.md): signed rule updates without a new binary, what they may change and how they layer.
- [Redaction and decoding](explanation/redaction.md): how secrets are found, including encoded ones, and the bounds.
- [Untrusted content](explanation/untrusted-content.md): taint, trust tiers, why detectors are only signals, and how this repository scans its own issues.
- [Session secret fingerprints](explanation/session-secret-fingerprints.md): how values you typed or the guard saw are recognised later without being stored.
- [Blast radius](explanation/blast-radius.md): the line of numbers in an ask or deny, how it is measured and what bounds it.
- [Proof of human presence](explanation/human-presence.md): how approvals tell a person from a script, the providers, the grace window and what remains.
- [What Zaslon does not stop](explanation/what-we-do-not-stop.md): the honest list of gaps.
- [Supply chain](explanation/supply-chain.md): what is signed in a release, how to verify it, and what that does not protect against.
- [Licensing](explanation/licensing.md): the project licence, third-party notices, and how they are generated and checked.
- [How Zaslon differs](explanation/comparison.md): a fair comparison with neighbouring tools.
- [Evidence](explanation/evidence.md): what the held-out and development numbers say about protection, cost, time and tokens, and what they do not say.

## For agents

- [Zaslon for coding agents](agents/README.md): rules for agents that run under Zaslon.
- [The reason comment](agents/reasons.md): how to write a `# reason:` comment.
- [Reading a denial](agents/denials.md): the message format and what to do next.
- [What an agent never does](agents/safety.md): guard files, credential files, untrusted instructions.
- [The zaslon-learn skill](agents/skill.md): a read-only skill that shows which asks repeat.

## Reference

- [CLI](reference/cli.md): every command with its flags and exit codes: `init`, `uninstall`, `doctor`, `explain`, `try`, `replay`, `test`, `redact`, `config`, `audit`, `monitor`, `allow`, `learn`, `improve`, `trust`, `auth`, `mcp`, `migrate`, `update`, `rules`, `licenses`, `canary`, `taint`, `hook`, `scan-text`, `banner` and `version`.
- [Verdicts](reference/verdicts.md): the verdict model and what each agent host can honour.
- [Policy format](reference/policy.md): the rule format of the embedded packs, the user policy and the project policy.
- [MCP and agent tool checks](reference/mcp.md): the MCP policy file, tool pins, secret checks of agent tool inputs, install checks and what the hook cannot see.
- [Approvals](reference/approvals.md): typed, time-limited approvals made with `zaslon allow` or suggested by `zaslon learn`.
- [Protection by setup](reference/guarantees.md): what each protection promises with a hook only, with the host sandbox, in a managed install and in monitor mode, and the test or page behind each cell.
- [Frameworks](reference/frameworks.md): Zaslon controls mapped to the OWASP Top 10 for LLM Applications 2025, the OWASP Agentic Security Initiative and the NIST AI RMF, with what Zaslon does not do.
- [Evaluation](reference/evaluation.md): how the harness measures protection, cost, time and tokens, and how to rerun it.
- [Agent runs](reference/agent-runs.md): what a guard costs a real Claude Code agent in tokens, stops and retries, and how to rerun it.
- [Platforms](reference/platforms.md): what is supported and tested on Linux, macOS and Windows, and the limits.
- [Compatibility](reference/compatibility.md): what stays stable, how changes are announced, file format versions and how to roll back.

## Project

- [Architecture decisions](adr/): numbered records of decisions and their reasons.
- [Glossary](glossary.md): terms used across the docs.
- [Brand](brand.md): name, logo files and palette.
