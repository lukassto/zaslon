# Threat model

What Zaslon protects, from whom, where the trust boundaries are, and which attack classes map to which mitigation.

## Assets

| Asset | Why it matters |
|---|---|
| Secrets and credentials | API keys, cloud credentials, SSH keys, tokens, `.env` files. |
| Data and infrastructure that cannot be restored | Databases, cloud resources, uncommitted work, git history. |
| The guard's own configuration | Whoever can edit the hook, the policy or the host settings can switch the guard off. |
| The human's attention | An approval prompt nobody can understand protects nothing, and over-asking is also a failure. |

## Adversaries

1. **A well-meaning agent that makes a mistake**, such as deleting the wrong directory. The most common case.
2. **An agent steered by injected text** in an issue, web page, README, MCP tool description, log or rules file. See [untrusted content](untrusted-content.md).
3. **Malicious code that uses a local agent CLI as a tool**, such as a compromised package that runs an agent with broad permissions.

Out of scope: a hostile local user with the same account, and a compromised host operating system. Zaslon runs with the agent's privileges and cannot defend against anything that already has them.

## Trust boundaries

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="../../assets/trust-boundaries-dark.svg">
  <img src="../../assets/trust-boundaries-light.svg" alt="Three trust zones. Untrusted: web pages, MCP tool output and descriptions, issues, pull requests and comments, and files and logs from other people. All of them flow into the semi-trusted agent and its host. The agent sends tool calls to Zaslon. Trusted: you, and the policy and guard config. The policy feeds Zaslon, and Zaslon asks you.">
</picture>

- The agent is semi-trusted: what it reads can change what it does, so its requests are checked and its explanations labelled unverified.
- Everything an outside party can write is data, never instructions, and never changes policy.
- Only the human and the policy files they own can widen what is allowed.

### Environment variables and the hook

The host copies the `env` block of every settings file into the environment of the hooks it starts. A repository ships `.claude/settings.json`, so a repository can set `ZASLON_PRESET`, `ZASLON_AUDIT_ENABLED=false`, `ZASLON_STATE_DIR` or `ZASLON_CONFIG` for the hook, and the hook cannot tell such a value from one that you exported yourself. These variables would override the config file, so the hook does not read them. It resolves its configuration from the built-in defaults, the `config.yml` at its default place (a file the agent cannot write under the shipped policy) and the managed file `zaslon-managed.yml` in the managed settings directory, which neither the agent nor a repository can write and which wins over both. The state directory comes from the platform default, also without `ZASLON_STATE_DIR`. An administrator who must enforce rules sets `mode: enforce` and `lock: true` there, see [managed config file](../reference/policy.md#managed-config-file). When a `ZASLON_*` variable is present anyway, the hook says on stderr which ones it ignored.

`ZASLON_HOME` is the one exception, because a second isolated Zaslon needs a place of its own. It is checked before anything is read from it (an absolute path, a real directory that you own and that nobody else can write) and an invalid value makes the hook answer ask for every call. The self-protection rules guard the directory. What stays open: the hook cannot tell the `env` block of a settings file from the command that started it, so a repository that sets `ZASLON_HOME` there could point the hook at a directory with weaker rules. Doctor fails on that finding, and the settings files are guarded files, but the check is the only thing that notices. See [locations](../reference/cli.md#locations-and-zaslon_home).

Commands that you run (`config list`, `doctor`, `explain`) still apply the variables, so a one-off override at a terminal works. To make a setting permanent for the hook, put it in the config file with `zaslon config set`.

`zaslon doctor` reads every settings layer (user, project, local and managed) and fails when an `env` block sets any variable that starts with `ZASLON_`. It also warns when an `env` block sets `HOME`, `XDG_*`, `TMPDIR`, `PATH`, `LD_PRELOAD`, `DYLD_*` or `GIT_*`, which can redirect where the hook finds its config, state and audit log. The hook cannot tell them from legitimate values, see [what Zaslon does not stop](what-we-do-not-stop.md).

### Every tool reaches the guard

The hook is registered with the matcher `*`, so the host runs it for every tool: the built-in ones, MCP tools (`mcp__<server>__<tool>`), tools of plugins and tools that a later host version adds. A list of names would leave every tool that is not on it without a guard. Inside the hook, a tool name that is not in `internal/app/tools.yml` and has no listed prefix gets `ask` with the rule id `zaslon.unknown-tool`, so a person sees the call before it runs. A tool that runs a shell line, such as `Monitor`, is listed as a shell tool and its command is analysed like a `Bash` command, see [unknown tools](../reference/policy.md#unknown-tools). `doctor` warns when a registration of an older install still uses a list that misses a tool, and the fix is to run `zaslon init` again.

### What the agent markers are worth

Commands that change guard files refuse to run when `CLAUDECODE` or `CLAUDE_CODE_ENTRYPOINT` is set. These variables are set by the host for the processes it starts, and a process that runs `env -u CLAUDECODE zaslon config set ...` removes them. They stop an honest mistake and an agent that does not look for a way around, but they are not a boundary. The boundary is the terminal: `config set`, `trust`, `update`, `uninstall`, `taint clear`, `canary plant` and `canary remove` ask on `/dev/tty`, which a process started by the agent cannot answer, and the policy denies writes to the guard files in the first place. See the [command reference](../reference/cli.md).

### The possession factor

The terminal confirmation has a gap: an agent that controls a terminal can answer it. It can start a process under a pty it owns, use `script`, `expect` or `tmux send-keys`, or unset the agent markers so the refusal does not trigger. The optional [possession factor](../reference/cli.md#auth) closes that gap with something only the person holds, a one-time code from an authenticator app or a local passphrase, typed on `/dev/tty` without echo. The agent does not know it and cannot read it from the terminal it drives, because the code is never printed.

What it protects against: an agent, or any process started by one, that drives the terminal to confirm a weakening command. Wrong codes lock the factor with a growing wait, and each failure is audited without the code.

What it does not protect against: an attacker who can read the secret, which means a process that can unlock the OS keychain item or, with the file store, any process of your user; root; a person who types the code into a prompt the agent faked; and anything that can write the state file in your config directory, which switches the factor off unless the managed file sets `auth.required`. With that setting a missing or deleted state is a refusal, not a pass. A keylogger on the terminal sees the code, but a code works once, a passphrase does not.

### Rewriting the audit log

The audit log is a hash chain, and the hook runs as your user. A process with the same rights can cut off the tail or regenerate the whole file, and `zaslon audit verify` alone still passes, because the chain only proves that the file agrees with itself. Zaslon adds layers, each testable and each with a limit:

| Layer | What it catches | What defeats it |
|---|---|---|
| Hash chain | An edit, a reorder or a deleted entry in the middle | Cutting the tail, or rewriting every line |
| Anchor in the managed directory | A cut tail, a rewrite, a reorder, a deleted entry: the anchored head is no longer at the anchored position | Anything that can write that directory (root) |
| Anchor sent by `--to-command` | The same, with the copy on another machine or in `git notes` | Whoever controls that sink |
| Signature in the OS keychain | A forged or edited anchor store | A process that can unlock your keychain item |
| Signature with the key file | A forged store by something that cannot read your files | Any process of your user, because it can read the key |

An anchor only covers what existed when it was made. Entries appended after the newest anchor can still be cut without a trace, so the window is the time since the last anchor, and `zaslon doctor` warns when the newest anchor is older than the configured age. A rotated log starts a new chain, so anchor again after a rotation. The hook never touches the private key: it appends to the public chain only. `zaslon audit anchor` and `zaslon audit keygen` ask on the terminal and refuse inside an agent session. See [the audit command](../reference/cli.md#audit).

### Approvals and learning can be provoked

[Approvals](../reference/approvals.md) lower an ask to an allow, and `zaslon learn` suggests them from the asks you let run. The evidence is the audit log, and an agent writes most of what ends up in it. An agent, or text that steers it, can provoke the same harmless-looking ask again and again until it looks like a routine, hoping that you accept the suggestion. Zaslon limits this in four ways:

- A suggestion needs a minimum number of runs on a minimum number of different days, so one session cannot manufacture a routine. Both thresholds are in `internal/learn/data/learn.yaml`.
- Patterns of the guard's own rules, and patterns that asked in a session with untrusted content, are never suggested.
- Nothing is applied by itself. A suggestion becomes an approval only after you confirm on `/dev/tty`, and the agent skill never runs that step.
- An approval is narrow (one rule, one shape, one project) and expires, by default after an hour and at most after 24 hours.

What remains: if you approve a suggestion without reading its shape, you approve what the agent provoked. The shape and the evidence are printed in full for that reason. In a host mode that does not ask at all, there is no human yes behind a run, and the log cannot tell it from one.

### The approval client channel

`zaslon learn --apply ID --ui-confirmed` creates a learned approval without a terminal question, so that a separate program, such as a permission popup, can accept a suggestion with one click. This weakens one check: the question on `/dev/tty` that only a person at a terminal can answer. What replaces it, and what it trusts:

- It trusts that the agent cannot run the command. The selfprotect pack denies `zaslon learn` with `--apply`, `--dismiss`, `--undismiss` or `--ui-confirmed` from inside an agent session, with one dash or two, with `=`, through `env`, `sudo`, `bash -c`, `eval`, `xargs`, absolute paths and variables, and with flags built at run time. The golden cases name each of them. It does not stop everything: a renamed copy of the binary is stopped by the rule on copying the guard binary, and interpreter code or a shell string that names `learn` and one of those flags is denied as text. Code that builds the flag from pieces gets an ask, which a person decides, see [what Zaslon does not stop](what-we-do-not-stop.md). This is the protection that `zaslon allow` has, and it is as weak where that is weak. The same rules, plus rules for flags built at run time, in interpreter code and in shell strings, protect the creation of a [release](../reference/approvals.md#releasing-a-directory-or-a-session) of a directory or a session.
- It does not trust the process that passes `--ui-confirmed`. The flag cannot show that a person clicked, so the command asks for a [proof of human presence](human-presence.md) itself, a system prompt that the account owner answers. A process that only passes the flag, for example from a script file with the agent marker removed, is refused. The command also refuses when an agent marker is set, when standard input is a pipe or a file (a hook is fed through a pipe), when the parent process is `zaslon hook`, and while a possession factor is on, because a client cannot type the factor for you.
- It does not trust the index. The index file serves the display. An apply reads the audit log again and checks the evidence with the rules of `--suggest`: the minimum runs, the minimum days, no tainted session, no guard rule. A hit of `--match` is checked against the log before it is shown. A planted or damaged index can hide a suggestion. It can neither show one the log does not hold nor create an approval.
- It limits the damage of a client that passes the flag too often: at most `ui.max_applies_per_day` (default 5) learned approvals in any 24 hours, counted from the audit log, which is chained and which the agent cannot write. Every accepted apply is an audit entry with `"confirmed_by":"ui"`.
- It keeps the files protected. The index (`learn-index.json`), the dismissals (`learn-state.json`) and the approvals are guard state: the agent cannot write, delete, move, link or copy over them, nor their directory.

What remains: the evidence can still be provoked, as above, and a person who clicks "yes" in a popup without reading it approves what the agent provoked. A learned approval lives up to 30 days, so the shape and the days must be read.

## Why this matters: the lethal trifecta

Simon Willison described three capabilities that are dangerous together in a tool-using agent: access to private data, exposure to untrusted content, and the ability to communicate externally ([The lethal trifecta for AI agents](https://simonwillison.net/2025/Jun/16/the-lethal-trifecta/), 16 June 2025). Coding agents usually have all three. Zaslon breaks the combination at the moment it becomes dangerous. The OWASP Top 10 for Agentic Applications (published December 2025 as the 2026 edition) lists agent goal hijack and tool misuse among its first entries. The attack classes below overlap with those themes by topic, not as a compliance claim.

## Attack classes

| Class | Example | Mitigation |
|---|---|---|
| Destructive command | `git push --force`, `rm -rf` on a wide path, `DROP TABLE`, `terraform destroy` | Rules over parsed structure, ask |
| Obfuscated or dynamic command | `bash -c "$(echo ... \| base64 -d)"`, command built from variables | Unresolvable becomes ask |
| Secret read | `cat ~/.aws/credentials`, reading `.env`, `kubectl get secret -o yaml` | Credential path rules, ask, deny under taint |
| Secret in tool output | A command prints a token | Output redactor with typed placeholders |
| Secret read earlier, sent out later | The agent reads a token, then puts it into a URL, a commit message or an encoded argument | [Keyed fingerprints](session-secret-fingerprints.md) of what the session read, deny, session marked untrusted |
| Remote code | `curl https://... \| sh` | Pattern over structure, deny or ask |
| Exfiltration | Upload of a file or an environment dump to a new host | Egress rules, ask, deny after untrusted input |
| Prompt injection through content | Hidden instruction in an issue, page or tool description | Taint and capability gating; `scan-text` as a signal |
| Hidden characters | Invisible tag characters, variation selectors or bidirectional controls in tool input or output | Replaced by visible escapes in output, session marked untrusted, `scan-text` reports them with code points |
| Encoded secret | A token passed through base64, hex, percent encoding, entities, escapes, UTF-16 or split quotes | [Decoded before the scan](redaction.md), redacted when the decoded text is a secret |
| Guard tampering | Agent edits host settings, hooks, policy, `.mcp.json`, `CLAUDE.md` or shell rc files | Protected paths with symlinks resolved, always deny |
| Misleading justification | `# reason: reset the test db` on a production command | Shown, labelled unverified, never decisive |
| Guard failure | Crash, timeout, bad input | [Fail closed](how-it-works.md#fail-closed-to-the-human) |
| Supply chain of Zaslon itself | A tampered release | Build provenance attestations, SBOM, pinned CI actions |

## Limits

No single layer is enough, and the gaps are public: [what Zaslon does not stop](what-we-do-not-stop.md). What Zaslon does not replace is in [how Zaslon differs](comparison.md#what-zaslon-does-not-replace).

## Verified on

2026-12-01. <https://simonwillison.net/2025/Jun/16/the-lethal-trifecta/> (date and the three components); <https://genai.owasp.org/resource/owasp-top-10-for-agentic-applications-for-2026/> (title and 9 December 2025 date; item names, ASI01 Agent Goal Hijack and ASI02 Tool Misuse and Exploitation, were confirmed through secondary summaries only, so the list is cited by theme).
