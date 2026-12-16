# Documentation

Index of the Zaslon documentation.

## Tutorials

- [Getting started](tutorials/getting-started.md): build the binary, see what it stops, register the hooks, check the installation.
- [Your first ask](tutorials/first-ask.md): see a destructive command stopped, read the prompt, use `explain` and `try`.
- [Write your first rule](tutorials/write-your-first-rule.md): add a user rule with examples and test it with `zaslon test`.
- [Tune a rule with monitor mode](tutorials/tune-a-rule-with-monitor-mode.md): observe a rule, read the audit log, then enforce it.
- [Rules in depth](tutorials/rules-in-depth.md): deny rules, expiring allows, context conditions and `explain`.
- [Look back with replay](tutorials/look-back-with-replay.md): judge past sessions against a policy before you enforce it.
- [Repeated asks](tutorials/repeated-asks.md): typed approvals with `zaslon allow`, suggestions from `zaslon learn` and the release of a directory or a session.
- [Untrusted content in practice](tutorials/untrusted-content-in-practice.md): taint after a web fetch and why an approval stops applying.
- [Keep secrets out of the agent's context](tutorials/keep-secrets-out-of-context.md): redaction and canary files.
- [Review MCP servers](tutorials/review-mcp-servers.md): an MCP policy, tool pins and what to review.
- [The permission popup](tutorials/permission-popup.md): a macOS window for the PermissionRequest hook, with timed permissions and reminders.
- [Project rules for a team](tutorials/project-rules-for-a-team.md): ship rules with a repository and pin them with `zaslon trust`.
- [Get notified on your phone](tutorials/get-notified-on-your-phone.md): send a message to Telegram or ntfy when an ask is waiting.
- [Check the audit log](tutorials/check-the-audit-log.md): verify the hash chain, write anchors and see a broken chain.

## How-to guides

- [Use the dashboard](how-to/use-the-dashboard.md): start `zaslon ui`, read the log, allow changes, set the language and export.
- [Set up notifications](how-to/set-up-notifications.md): add a channel, routes and a test in the dashboard.
- [Share a verified audit excerpt](how-to/share-a-verified-audit-excerpt.md): export part of the audit log as a bundle that someone else can check offline.
- [Use the analyst MCP server](how-to/use-the-analyst-mcp-server.md): turn it on, register it and which clients fit.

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
- [Security of the dashboard](explanation/dashboard-security.md): what the local server accepts, how a session starts, what a write needs and what remains.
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

- [CLI](reference/cli.md): every command with its flags and exit codes: `init`, `uninstall`, `doctor`, `explain`, `try`, `replay`, `test`, `redact`, `config`, `audit`, `monitor`, `allow`, `learn`, `improve`, `trust`, `auth`, `mcp`, `migrate`, `notify`, `update`, `rules`, `licenses`, `canary`, `taint`, `hook`, `scan-text`, `banner` and `version`.
- [Dashboard API](reference/dashboard-api.md): the JSON contract between the dashboard pages and `zaslon-ui`.
- [Verdicts](reference/verdicts.md): the verdict model and what each agent host can honour.
- [Policy format](reference/policy.md): the rule format of the embedded packs, the user policy and the project policy.
- [MCP and agent tool checks](reference/mcp.md): the MCP policy file, tool pins, secret checks of agent tool inputs, install checks and what the hook cannot see.
- [Remote notifications](reference/notify.md): `notify.yml`, the channels, what a message holds and when it is sent.
- [Approvals](reference/approvals.md): typed, time-limited approvals made with `zaslon allow` or suggested by `zaslon learn`.
- [Protection by setup](reference/guarantees.md): what each protection promises with a hook only, with the host sandbox, in a managed install and in monitor mode, and the test or page behind each cell.
- [Frameworks](reference/frameworks.md): Zaslon controls mapped to the OWASP Top 10 for LLM Applications 2025, the OWASP Agentic Security Initiative and the NIST AI RMF, with what Zaslon does not do.
- [Evaluation](reference/evaluation.md): how the harness measures protection, cost, time and tokens, and how to rerun it.
- [Agent runs](reference/agent-runs.md): what a guard costs a real Claude Code agent in tokens, stops and retries, and how to rerun it.
- [Platforms](reference/platforms.md): what is supported and tested on Linux, macOS and Windows, and the limits.
- [Compatibility](reference/compatibility.md): what stays stable, how changes are announced, file format versions and how to roll back.

## Project

- [Glossary](glossary.md): terms used across the docs.
- [Brand](brand.md): name, logo files and palette.
