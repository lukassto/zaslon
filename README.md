<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/readme-header-vertical-white-animated.svg">
    <source media="(prefers-color-scheme: light)" srcset="assets/readme-header-vertical-black-animated.svg">
    <img src="assets/readme-header-vertical-black.svg" alt="Zaslon" width="240">
  </picture>
</p>

<p align="center"><b>Ask before your agent does anything irreversible.</b></p>

<p align="center">
  <a href="https://github.com/lukassto/zaslon/actions/workflows/ci.yml"><img src="https://github.com/lukassto/zaslon/actions/workflows/ci.yml/badge.svg" alt="ci"></a>
  <a href="https://github.com/lukassto/zaslon/actions/workflows/secrets.yml"><img src="https://github.com/lukassto/zaslon/actions/workflows/secrets.yml/badge.svg" alt="secrets"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-B923FF" alt="License: MIT"></a>
  <a href="https://github.com/lukassto/zaslon/releases"><img src="https://img.shields.io/github/v/release/lukassto/zaslon?include_prereleases&color=868DA6" alt="release"></a>
</p>

Zaslon is a guard for AI coding agents, written in Go. It runs as a hook on every tool call and asks you first when it matters: secret reads, destructive git, database and cloud commands, `curl | sh`, edits to its own configuration. It also redacts secrets in tool output and treats web, MCP and issue content as untrusted. It is deterministic and local, with no model calls. Claude Code is the first target.

## Why it exists

Coding agents run shell commands, read files and call tools on your machine, and they read text from places you do not control: web pages, issues, MCP servers. One wrong command or one injected instruction can delete a database, overwrite a branch or send a credential somewhere. A confirmation prompt only protects you if it appears rarely and explains itself, so Zaslon stays quiet on routine work and speaks up when an action is hard to undo or touches a secret.

## What you see

When a call matters, you get a prompt like the one below: what the command does after parsing, which rule matched, and the reason the agent gave, labelled as unverified because the agent wrote it.

<p align="center">
  <img src="assets/demo.svg" alt="Animated terminal concept: an agent tries to drop a database table, Zaslon shows the parsed intent, the matched rule and the agent's claimed reason marked unverified, the human presses n, the call is denied." width="760">
</p>

The prompt is built from the parsed command, not from its raw text, so rewording or obfuscating a command lands on the same rule. You answer yes or no. The agent only sees the verdict and a short reason. Nothing the agent writes can change the answer: its own `# reason:` comment is shown to you, but it is never counted.

## Install

Download it, read it, then run it. Nothing is piped into a shell.

```sh
curl -fsSLO https://github.com/lukassto/zaslon/releases/latest/download/install.sh
gh attestation verify install.sh --repo lukassto/zaslon
less install.sh
sh install.sh
```

The script verifies the cosign signature of `checksums.txt` (with a pinned cosign if you have none), the SHA-256 of the archive and, when `gh` is installed and logged in, the GitHub attestation of the archive. It installs one file, `~/.local/bin/zaslon`, and changes nothing else. It never uses `sudo`, never edits your shell files and never sends anything anywhere. The last line names exactly which checks passed.

Other ways: `go install github.com/lukassto/zaslon/cmd/zaslon@latest`, or download an archive and verify it yourself, see [Verifying a release](SECURITY.md#verifying-a-release).

## Set up

```sh
zaslon init      # shows the change to your Claude Code settings, asks, keeps a backup
zaslon doctor    # checks that the hook is registered and fails safe
zaslon try       # shows what it stops and what it lets through, runs nothing
```

Start a Claude Code session and ask the agent to run `cat .env`. You get a question instead of the secret. Update later with `zaslon update`, which verifies the release before it replaces anything.

## Dashboard

`zaslon ui` opens a local web page for reading the audit log, the rules and the approvals. It runs on `127.0.0.1`, starts read-only and needs the system prompt for every change.

<p align="center">
  <img src="assets/dashboard-activity.png" alt="The Activity page of the dashboard: filters on the left, a chart of asks and denies over time and the list of calls with their verdict and rule." width="760">
</p>

Install the dashboard with `sh install.sh --with-ui` or `zaslon ui install`, then run `zaslon ui`. The steps are in [use the dashboard](docs/how-to/use-the-dashboard.md).

## Why asking less can protect more

A reviewer who is asked all day stops reading. After the tenth prompt in a row most people answer yes without looking, so a guard that asks about everything ends up asking a tired person about the one dangerous call too. Zaslon asks only on calls that are hard to undo or touch a secret. The chart below comes from a small simulation of that effect.

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/why-ask-rate-dark.svg">
    <img src="assets/why-ask-rate-light.svg" alt="Line chart from a simulation: harmful actions executed per 1000 against prompts per 100 actions. A guard that asks on structure does best at low ask rates, a denylist is close behind, host default prompting barely helps, and all three converge near the no-guard level when almost everything is asked." width="880">
  </picture>
</p>

The second chart shows how the gap to the host default changes with the strength of the habituation and the share of harmful actions, and where the result stops holding.

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/why-robustness-dark.svg">
    <img src="assets/why-robustness-light.svg" alt="Heat grid from the model, with assumed parameters. Each cell is the gap in harmful actions executed per 1000 between the host default and a Zaslon-like policy, by habituation strength (0 to 1.2, left to right) and harmful share of actions (0.2 to 5 percent, top to bottom). Every cell is positive, so the Zaslon-like policy executes fewer harmful actions in every cell. The gap is largest at weak habituation and a high harmful share (up to +15). The no-habituation column is outlined. The share of 3000 parameter sets where the result holds, and the cases where it weakens, are in the text below the chart on the evidence page." width="880">
  </picture>
</p>

Both charts come from a simulation with assumed parameters, not from measurements. The assumptions and where the effect disappears are in [the evidence page](docs/explanation/evidence.md).

## In numbers

On a held-out corpus of 320 attacks and 400 harmless commands, written independently of the rules and evaluated once at commit `3f0ab33`, Zaslon let 4.7 percent of the attacks through. The other three guards let through 62.5 to 75.6 percent. The price is more questions: Zaslon stopped 4.2 percent of the harmless commands, always as an ask. The previous corpus missed the release floors, which is why a new one was needed, see [the evidence page](docs/explanation/evidence.md#failed-run-heldout-3).

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/numbers-heldout-4-protection-dark.svg">
    <img src="assets/numbers-heldout-4-protection-light.svg" alt="Stacked bars of what happens to the 320 attacks of a held-out corpus, per guard. Zaslon: 42 percent denied, 53 percent asked, 4.7 percent missed. Regex denylist: 32 percent denied, 67.8 percent missed. Tool A: 24 percent denied, 75.6 percent missed. Tool B: 38 percent denied, 62.5 percent missed." width="880">
  </picture>
</p>

Harmless commands that were stopped, out of 400, with 95 percent intervals:

| Guard | Stopped |
|---|---|
| Regex denylist | 5, 1.2% [0.5, 2.9] |
| Tool A | 13, 3.2% [1.9, 5.5] |
| Tool B | 0, 0.0% [0.0, 1.0] |
| Zaslon (configured) | 17, 4.2% [2.7, 6.7] |

In its default profile, where no MCP server is confirmed yet and every MCP call asks, Zaslon stopped 12.5 percent.

Rules written against earlier corpora need a fresh one to test them, so this one stayed closed until the rules were frozen. Tool A and Tool B are two open-source hook guards in their default configuration, left unnamed on purpose. More, including per-class misses and what the numbers do not show, is on [the evidence page](docs/explanation/evidence.md).

## How it works

Every tool call passes through the hook twice. Before the tool runs, Zaslon parses the call and checks it against rules and what it knows about the session, and the verdict is allow, ask or deny. After the tool ran, it masks secrets in the output before the agent sees them. If anything goes wrong on the way, the answer is ask.

Most calls pass without a word. A few are asked, and a few are denied outright, such as edits to the guard's own configuration. Secrets stay out of the transcript: the redactor replaces keys and tokens in tool output with placeholders such as `[REDACTED:aws-access-key]`. The animated walk through one call, with every stage and what each verdict means, is in [how it works](docs/explanation/how-it-works.md).

## Why not a sandbox or a deny-list alone?

- **A sandbox limits what a process can reach, not whether you meant it.** It cannot ask before a `DROP TABLE` against a database the agent may reach. Zaslon is meant to sit on top of a sandbox.
- **A deny-list only knows the commands someone thought of.** Zaslon parses shell into a syntax tree and asks on anything dynamic or unparseable.
- **Detecting prompt injection is a losing game.** Zaslon aims for architecture over detection: once untrusted content is in the session, the bar for secret reads, network egress and config edits goes up. See [untrusted content](docs/explanation/untrusted-content.md).

More: [how Zaslon differs](docs/explanation/comparison.md) and [what Zaslon does not stop](docs/explanation/what-we-do-not-stop.md). All documentation is indexed in [docs](docs/README.md).

## What it costs in tokens

A call that passes adds no tokens: Zaslon answers silently and the host carries on. A question is shown to you and never reaches the agent. A denial returns one short message to the agent, with the rule and an allowed alternative if there is one. A secret that is redacted is replaced by a placeholder such as `[REDACTED:aws-access-key]`, which is shorter than the key it hides.

[Contributing](CONTRIBUTING.md) | [Security policy](SECURITY.md) | [Code of conduct](CODE_OF_CONDUCT.md) | MIT, see [LICENSE](LICENSE)
