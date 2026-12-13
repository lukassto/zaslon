# How Zaslon differs

A comparison with neighbouring tools, checked against each project's own repository or documentation on 2026-12-01. Tools change quickly, so check the linked page before you decide. If a tool below already solves your problem, use it. How Zaslon fares on a measured corpus is on the [evidence](evidence.md) page, which names no other tool.

## The table

Zaslon is a hook guard. Most neighbours work at a different layer, which matters more than any feature.

| Project | Layer | Decides on | When it cannot tell | Telemetry and network | Licence | Maturity |
|---|---|---|---|---|---|---|
| Zaslon | Hook, Claude Code first | Parsed shell syntax tree, credential paths, rule packs | Ask, also on internal errors | No telemetry. No network code in the policy, hook or app packages | MIT (releases up to 0.1.1: Apache-2.0) | Pre-alpha, v0.1.1, 2026-12-02 |
| [dcg](https://github.com/Dicklesworthstone/destructive_command_guard) | Hook | Compiled regex packs; tree-sitter for heredocs and inline scripts | Timeouts and oversize commands ask or block; malformed hook input is allowed unless `fail_closed` is set | Not stated | MIT with a rider that grants no rights to OpenAI, Anthropic and their affiliates | v0.17.2, 2026-11-26 |
| [cc-safety-net](https://github.com/kenryu42/claude-code-safety-net) | Hook | "Parses what the command does" | Not stated | Not stated | MIT | v2.9.0, 2026-11-28 |
| [nah](https://github.com/manuelschipper/nah) | Hook | Deterministic guards over typed effects, no LLM | Obfuscated or unresolved execution is blocked; everything else goes to the host's own permission flow | Not stated | MIT | v1.8.0, 2026-11-13 |
| [Doberman-Core](https://github.com/DobermanCore/Doberman-Core) | Hook or MCP proxy | Risk engine: pass, authorise, block | Denies ("fail closed"); an unanswered approval times out to denial | Anonymous usage counts on by default; `doberman telemetry off` or `DO_NOT_TRACK=1` disables them | Apache-2.0 | Alpha, v0.21.0, 2026-11-15 |
| [Prempti](https://github.com/falcosecurity/prempti) | Hook plus a local Falco engine | Falco rules (YAML) | Not stated | Not stated | Apache-2.0 | Experimental preview, v0.2.1, 2026-05-12 |
| [kiteguard](https://github.com/DhivakaranRavi/kiteguard) | Hook | Regex patterns | Blocks on internal error | Optional user-set webhook for audit events | MIT | v0.2.0, 2026-04-03, 8 stars |
| [CloneGuard](https://github.com/prodnull/cloneguard) | Hook | 240 regex rules and call sequences | Not stated | Not stated | Apache-2.0 | v0.6.0, no change since 2026-04-09 |
| [Pipelock](https://github.com/pipelab-org/pipelock) | Proxy for HTTP, MCP and A2A traffic | Content scanning of mediated traffic | Fails closed on unparseable request bodies and on detections in streams | Not stated | Apache-2.0 core; `enterprise/` under Elastic License 2.0; release binaries contain paid-tier code behind a licence key | v3.8.0, 2026-11-10 |
| [agentsh](https://github.com/canyonroad/agentsh) | OS interception under the agent | Policy: allow, deny, approve, soft delete, redirect | Not stated | Not stated | Apache-2.0 | v0.20.5, 2026-06-23; Linux full, macOS alpha, Windows via WSL2 |
| [sandbox-runtime](https://github.com/anthropics/sandbox-runtime) | OS sandbox (Seatbelt, bubblewrap) | Filesystem and network allow lists | Network denied by default | Not stated | Apache-2.0 | v0.0.83, 2026-11-13; "Beta Research Preview" |
| [nono](https://github.com/nolabs-ai/nono) | OS sandbox with credential proxy | Kernel-enforced limits, domain and API rules | Not stated | Not stated | Apache-2.0 | v0.82.0, 2026-11-14; pre-1.0 |
| [agent-scan](https://github.com/snyk/agent-scan) | Scanner, not a runtime guard | Checks of agents, MCP servers and skills | Not applicable | Sends component data to Snyk's API; needs `SNYK_TOKEN` | Apache-2.0 | v0.7.2, 2026-12-01; output "experimental" |
| [Progent](https://github.com/sunblaze-ucb/progent) | Library, research code | Per-tool argument policies in a DSL | Not stated | Not stated | MIT | Paper [arXiv:2504.11703](https://arxiv.org/abs/2504.11703); no release |
| [Claude Code permissions](https://code.claude.com/docs/en/permissions) | Built into the host | Allow, ask and deny rules on command text; optional classifier in auto mode | Compound commands are split; an unparseable line does not match allow rules | Not checked | Not checked | Current |
| [Codex CLI](https://github.com/openai/codex) | Built into the host | Approval policy, execution-policy rules, OS sandbox | Not checked | Network off by default in the sandbox | Apache-2.0 | rust-v0.172.0, 2026-11-24 |
| [Gemini CLI](https://github.com/google-gemini/gemini-cli) | Built into the host | TOML policy rules with command prefix or regex | `ask_user` becomes deny when non-interactive | Not checked | Apache-2.0 | v0.71.1, 2026-11-24 |

"Not stated" means the repository page or README did not say, not that the answer is bad. Zaslon's row describes the repository: the hook entry point, the shell parser, credential rules, the output redactor, session taint, the hash-chained audit log and the public bypass corpus.

## Use another tool if

- **dcg** if you want the widest set of ready-made packs for databases, Kubernetes and cloud, and its licence rider does not affect you. It is a destructive-command guard: its scope is commands that destroy data, and it decides allow or block itself. Its README says it assumes an agent that is "well-intentioned but fallible".
- **cc-safety-net** if you need many agent hosts. It states it is not a sandbox.
- **nah** if you want a deterministic classifier that leaves the final prompt to the host. It classifies the effect of a call and leaves the decision to the host's permission flow.
- **Doberman-Core** if you want an MCP proxy, approvals and a dashboard, and accept an alpha with opt-out telemetry.
- **Prempti** if you already write Falco rules.
- **Pipelock** if the risk is data leaving over the network, which a hook cannot see. Check which directory a feature lives in before you rely on it.
- **sandbox-runtime, nono or agentsh** if you want containment. Use them together with a guard, not instead of one.
- **agent-scan** to audit installed MCP servers and skills. Read what it sends before you run it.
- **Progent** to study the idea of per-tool policies.
- **The host's own rules** if an allow and deny list is enough. Claude Code's documentation calls patterns that constrain arguments "fragile".

Use Zaslon if you want a hook that asks with a reason and fails closed to the human ([how it works](how-it-works.md)), keeps no telemetry, and has no field-of-use licence terms, and you accept a project that has no release yet. kiteguard and CloneGuard are small projects, so check their activity yourself.

## What Zaslon does not replace

A sandbox, narrow credentials, review and backups: see [what Zaslon does not stop](what-we-do-not-stop.md). Claude Code's sandbox is off by default and covers shell commands only, so its file tools and MCP servers run outside it. Hosts differ in what a hook can express, see [verdicts](../reference/verdicts.md#mapping-to-hosts).

## Verified on

2026-12-01. Repository pages, README and LICENSE files, and GitHub repository metadata (licence, latest release, activity) of every project in the table. Also read:

- <https://code.claude.com/docs/en/permissions> and <https://code.claude.com/docs/en/sandboxing>
- <https://learn.chatgpt.com/docs/agent-approvals-security>
- <https://geminicli.com/docs/reference/policy-engine/>
- <https://arxiv.org/abs/2504.11703>
- <https://snyk.io/news/snyk-acquires-invariant-labs-to-accelerate-agentic-ai-security-innovation> (agent-scan descends from Invariant Labs' mcp-scan)

Not verified: telemetry for every project marked "Not stated", the Claude Code licence, how any tool behaves when run, and star counts beyond those shown. Corrections are welcome.
