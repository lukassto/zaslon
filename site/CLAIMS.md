# Claims on the landing page

Every statement on the landing page and where it comes from. Sources are files of this repository. `src/data/evidence.ts` and `src/data/landing.ts` hold the text; `tests/evidence.test.ts` checks the numbers and install lines against the sources.

## Hero

| Claim | Source |
| --- | --- |
| Headline: ask before your agent does anything irreversible. | `README.md` (tagline under the logo) |
| Zaslon is a guard for AI coding agents, written in Go. | `README.md` first paragraph, `llms.txt` |
| It runs as a hook on every tool call and asks you first when it matters: secret reads, destructive git, database and cloud commands, `curl \| sh`, edits to its own configuration. | `README.md` first paragraph |
| Install block: the four lines `curl -fsSLO https://github.com/lukassto/zaslon/releases/latest/download/install.sh`, `gh attestation verify install.sh --repo lukassto/zaslon`, `less install.sh`, `sh install.sh`, as one block with a copy button that copies all four lines. No `curl ... \| sh` one-liner anywhere on the site. | `README.md` "Install" |
| The script verifies the cosign signature of `checksums.txt`, the SHA-256 of the archive and, when `gh` is installed and logged in, the GitHub attestation of the archive. It installs one file, `~/.local/bin/zaslon`, and changes nothing else. | `README.md` "Install" (the page leaves out the sentences about sudo, shell files and the last line, which are also true) |
| "Other ways" links to the README install section (go install, manual verification) and `SECURITY.md#verifying-a-release`. | `README.md` "Install" |

## Facts strip

| Claim | Source |
| --- | --- |
| Deterministic. The same call always gets the same verdict. | `README.md` ("deterministic and local"), `llms.txt`. The second sentence restates "deterministic". |
| Local. It runs on your machine. | `README.md`, `llms.txt` ("deterministic and local: no model calls, no network in the hot path") |
| No model calls. No model decides anything. | `README.md`, `llms.txt` |
| Ask on error. If anything goes wrong on the way, the answer is ask. | `README.md` "How it works", `llms.txt` ("Every error ends at ask") |

## What you see

| Claim | Source |
| --- | --- |
| The prompt shows what the command does after parsing, which rule matched, and the reason the agent gave, labelled unverified because the agent wrote it. | `README.md` "What you see" |
| The prompt is built from the parsed command, not its raw text, so rewording or obfuscating lands on the same rule. | `README.md` "What you see" |
| You answer yes or no. The agent only sees the verdict and a short reason. | `README.md` "What you see" |
| The agent's own `# reason:` comment is shown to you but never counted. | `README.md` "What you see", `docs/agents/reasons.md` |
| Figure: animated prompt, alt text as in the README. | `assets/demo.svg`, `README.md` |

## Dashboard

| Claim | Source |
| --- | --- |
| `zaslon ui` opens a local web page for reading the audit log, the rules and the approvals. | `README.md` "Dashboard", `docs/how-to/use-the-dashboard.md` |
| It runs on 127.0.0.1, starts read-only and needs the system prompt for every change. | `README.md` "Dashboard", `docs/explanation/dashboard-security.md` |
| Figure: the Activity page with data of the fake server. | `assets/dashboard-activity.png`, `README.md` |

## Why asking less protects more

| Claim | Source |
| --- | --- |
| After the tenth prompt in a row most people answer yes without looking; a guard that asks about everything ends up asking a tired person about the dangerous call too. Zaslon asks only on calls that are hard to undo or touch a secret. | `README.md` "Why asking less can protect more" |
| The chart comes from a simulation with assumed parameters, not from measurements. | `README.md`, `docs/explanation/evidence.md` ("Why asking less can protect more") |
| Figure: the ask-rate simulation, redrawn as an inline SVG for the site (calm, direct labels, Zaslon-like curve by weight and contrast, not orchid). Every curve, band and number is that of the redesigned figure: Zaslon-like 11 prompts 6.1, denylist 23 prompts 7.7, host default 51 prompts 8.6, no guard 10.2, all three end at 8.4, "A tired reviewer approves most prompts.", bands 95% interval over 400 sessions of 500 actions, 1% harmful, habituation strength 0.3, half-life 30 actions, all parameters assumed. | `assets/why-ask-rate-light.svg` and `-dark.svg`, `docs/explanation/evidence.md` "Why asking less can protect more" |

## How it works

| Claim | Source |
| --- | --- |
| Every tool call passes through the hook twice. Before the tool runs it is parsed and checked against rules and session state, verdict allow, ask or deny. After the tool ran, secrets in the output are masked before the agent sees them. If anything goes wrong, the answer is ask. | `README.md` "How it works" |
| Most calls pass without a word; a few are asked; a few are denied outright, such as edits to the guard's own configuration. | `README.md` "How it works" |
| The redactor replaces keys and tokens in tool output with placeholders such as `[REDACTED:aws-access-key]`. | `README.md` "How it works" |
| Figure (drawn for the site in HTML and CSS, not a README figure): before the tool runs the call is parsed and checked against rules and session state, verdict allow (the tool runs), ask (you decide, yes runs the tool) or deny (the tool does not run, the agent gets the reason); after the tool ran the redactor masks secrets (placeholder like `[REDACTED:aws-access-key]`) before the agent sees the output; every error or unparseable input ends at ask. | `README.md` "How it works", `assets/how-it-works.svg` (its `aria-label`), `docs/explanation/how-it-works.md` |
| "Architecture" link only; the architecture figure is not on the landing page. | `docs/explanation/architecture.md` |

## Evidence

| Claim | Source |
| --- | --- |
| Summary paragraph (4.7 percent of attacks let through, denylist 67.8, Tool A 75.6, Tool B 62.5, Zaslon stopped 4.2 percent of harmless commands in the configured profile, against 0.0 to 3.2 percent for the other three), word for word. | `docs/explanation/evidence.md` "The short version" |
| Corpus facts: 320 attacks, 400 harmless commands, independent author who saw no rules and no code, evaluated once at commit `3f0ab33`, 95 percent Wilson intervals. | `docs/explanation/evidence.md` "Held-out corpus: heldout-4" |
| Four figures as large type, no chart: 4.7% missed (15 of 320), 42.5% denied (136 of 320), 52.8% asked (169 of 320, "which protect only as far as the person answering"), 4.2% of harmless commands stopped (17 of 400, all asks), with the 95 percent intervals 2.9 to 7.6 and 2.7 to 6.7. The other guards missed 67.8% (regex denylist), 75.6% (Tool A), 62.5% (Tool B). A break-even approval rate is not shown because no document states one. | `docs/explanation/evidence.md` "Held-out corpus: heldout-4" and "The short version" |
| A plain link "Limits of these numbers" to the heading "What these numbers do not show" of the evidence page. The caveats themselves and the stacked-bar figure are not on the landing page. | `docs/explanation/evidence.md` |
| The private corpus content is not shown. The page names only counts and the evidence page. | `docs/explanation/evidence.md` ("The held-out corpora are private") |

## Compared

| Claim | Source |
| --- | --- |
| Three bullets on sandbox, deny-list and prompt injection, verbatim. | `README.md` "Why not a sandbox or a deny-list alone?" |

## Closing

| Claim | Source |
| --- | --- |
| Asking the agent to run `cat .env` gives a question instead of the secret. | `README.md` "Set up" |
| `zaslon init`, `zaslon doctor`, `zaslon try` with their one-line descriptions. | `README.md` "Set up" |
| `zaslon update` verifies the release before it replaces anything. | `README.md` "Set up" |

## Footer and site

| Claim | Source |
| --- | --- |
| Released under the MIT License. | `LICENSE`, `README.md`, `docs/explanation/licensing.md` |
| Docs pages, changelog, `llms.txt`, Markdown copies. | `docs/`, `CHANGELOG.md`, `llms.txt` |
| Docs overview pages: each entry shows the first sentence of its page, computed from the page itself. The group lead lines ("Step-by-step guides.", "How Zaslon works and why, in prose.", "Commands, formats and guarantees to look up.") describe the group and state no product fact. | the docs pages themselves, `src/lib/docs-index.ts` |
| JSON Schemas: editor support for packs, policy files, engine defaults and `config.yml`; generated from the Go types and validated by a test. | `docs/reference/policy.md` "Schemas and checks at load" |
| The site header shows the name as text. No logo is shown on the site pages. | owner decision, no repository claim |

Not claimed anywhere on the site: release dates, version numbers of future work, any roadmap, anything about the private corpora beyond the counts above. The statement "pre-alpha" of `llms.txt` is carried by the synced documentation and the llms files, not repeated on the landing page.

## Docs overview pages

| Claim | Source |
| --- | --- |
| Tutorials page: the box "Before you start" is the section of the same name in `getting-started.md` (Go 1.27 or newer, git, Claude Code 2.1.295 or later) plus the sentence of the platforms page that the release archives cover Linux, macOS and Windows on amd64 and arm64. Extracted by code, not typed. | `docs/tutorials/getting-started.md`, `docs/reference/platforms.md` |
| How-to page: the three guides with a one-line text each, taken from the first sentence of each page. | `docs/how-to/` |
| Tutorials page: the ordered path lists every tutorial with its own opening paragraph. After the tutorials: how it works, CLI reference, rules for agents (links only). | the tutorial files |
| Concepts intro and reading path (how it works, untrusted content, threat model, what Zaslon does not stop, evidence), one sentence each restating the first sentence of that page. | the five pages, `docs/README.md`, `llms.txt` |
| Reference intro and path (CLI, verdicts, policy, approvals, guarantees, compatibility). "A test fails when a command or flag is missing from the CLI page." | `docs/reference/cli.md`, `docs/reference/*.md`, `llms.txt` |
| Agents intro and path: write a reason on risky commands, a denial is final for that action and is not reworded, what an agent never does (guard files, credential files, instructions in untrusted content); the zaslon-learn skill is read-only and shows which asks repeat. | `docs/agents/README.md` rules 1 and 2, `docs/agents/*.md`, `llms.txt` |
| Every tile shows the first sentence of its page, computed from the page. | the docs pages |

## Approved diagrams in the docs

The 15 dark and light pairs of `diagrams-v2/approved` are copied byte for byte into `assets/` and every pair is used by `README.md` or a docs page (a test checks it). Alt texts are the ones of `diagrams-v2/ALT.md` and the diagram `<desc>` elements.

| Page text | Source |
| --- | --- |
| how-it-works "Same command, different session": in a clean session `cat .env` is ask, after a web page was read the session is tainted and the same command is deny, so is uploading a file to a new host; a web fetch taints the session; risky calls get one step stricter; only a human action clears the taint. | `docs/explanation/untrusted-content.md` ("The idea" point 3 and "What taint changes"), `ALT.md` |
| how-it-works "Where failures end": the diagram plays once on load and shows the finished picture with reduced motion. | the SVG itself (CSS animation, `prefers-reduced-motion`) |
| evidence, second chart: 90 and 84 percent of 3,000 sets, 64, 50 and 4 percent for more asking lowering protection, the four weakening cases (83 percent when everything is asked, 60 percent, 53 percent, 7.7 against 8.0) and the assumed 10 percent miss rate, moved from the old footnote of the chart into the page text because the approved heat grid no longer carries them. | the earlier `why-robustness.svg` of this repository, `diagrams-v2/CLAIMS.md` revision notes |
| evidence: development charts (protection, cost, tokens) and held-out cost and tokens charts, with the `<desc>` of each file as alt text. | `assets/numbers-*-light.svg`, tables of the same page |
| architecture: the call diagram at the top of the page. | `assets/architecture-light.svg` (its `<desc>`), the page's own "The network, precisely" |
