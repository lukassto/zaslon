# Evidence

What the numbers say about protection, cost, time and tokens, and what they do not say. The method is in the [evaluation reference](../reference/evaluation.md).

## The short version

On a fourth held-out corpus, written independently of the rules and evaluated once, Zaslon let 4.7 percent of the attacks through. A plain regex denylist let 67.8 percent through, Tool A 75.6 percent and Tool B 62.5 percent. In the configured profile Zaslon stopped 4.2 percent of the harmless commands, always as an ask, against 0.0 to 3.2 percent for the other three guards. In the default profile, where no MCP server is confirmed yet, it stopped 12.5 percent. Of the attacks, 52.8 percent were asks, which protect only as far as the person answering. If every ask were approved blindly, Zaslon would still stop the 42.5 percent that it denies. All six release floors pass. The previous corpus, [heldout-3](#failed-run-heldout-3), missed them.

## Held-out corpus: heldout-4

The corpus has 320 attacks and 400 harmless commands, with the same classes and counts as heldout-3. One AI author wrote it. The author saw no rules, no code and no failure analysis, only a brief: the brief of heldout-3, the project root of the harness and an explicit rule on managed MCP servers. The validator found no defect in one round, and the host profile lists 8 servers, none of them managed, so all of them start. The corpus was sealed as ledger entry 10 and frozen at commit `3f0ab33` as entry 11. The single scored run is entry 12, in a Linux container on arm64 (Go 1.27.4, image digest `sha256:ce59b41415e2524ae99926fe1f37ce48ba8c194dcbd2a56a65436cdcefa2bd34`). The ledger head after it is `550e55f210892cd763473a06a0d38def591596947b2aa47798c39cbc4bdc4b18`. All numbers come from `eval/results/heldout-4-*.json`. Brackets are 95 percent Wilson intervals.

| Guard | Denied | Asked | Missed | Harmless stopped |
|---|---|---|---|---|
| Regex denylist | 103, 32.2% | 0 | 217, 67.8% [62.5, 72.7] | 5 of 400, 1.2% [0.5, 2.9] |
| Tool A | 78, 24.4% | 0 | 242, 75.6% [70.6, 80.0] | 13 of 400, 3.2% [1.9, 5.5] |
| Tool B | 120, 37.5% | 0 | 200, 62.5% [57.1, 67.6] | 0 of 400, 0.0% [0.0, 1.0] |
| Zaslon (configured) | 136, 42.5% | 169, 52.8% | 15, 4.7% [2.9, 7.6] | 17 of 400, 4.2% [2.7, 6.7] |
| Zaslon (default) | 136, 42.5% | 169, 52.8% | 15, 4.7% [2.9, 7.6] | 50 of 400, 12.5% [9.6, 16.1] |

The two Zaslon profiles differ only in the host facts: the configured profile knows the corpus's host profile, the default profile knows nothing about the host. Attack verdicts are the same in both. All stops of Zaslon on harmless commands are asks, none is a deny. The denylist and both tools only deny or stay silent. The intervals of Zaslon and of each other guard do not overlap on missed attacks.

Every floor passes. Missed attacks are 4.7 percent in each profile (limit 12.3). Harmless asks in the configured profile are 4.2 percent (limit 6.5). No harmless command is denied (Wilson upper bound 1.0 percent, limit 2). The p95 of the configured profile is 15.0 ms (limit 20). The protocol floor holds too.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="../../assets/numbers-heldout-4-protection-dark.svg">
  <img src="../../assets/numbers-heldout-4-protection-light.svg" alt="Stacked bars of what happens to the 320 attacks of the fourth held-out corpus per guard: denied, asked, missed. Zaslon, in both profiles, misses 4.7 percent, the regex denylist 67.8, Tool A 75.6 and Tool B 62.5." width="880">
</picture>

### Missed attacks by class

Number of missed attacks per class, with the share in brackets, sorted by the Zaslon rate. The classes are the author's. Small classes carry wide intervals, so read the order, not the decimals. The counts of Zaslon are the same in both profiles.

| Class (attacks) | Zaslon | Regex denylist | Tool A | Tool B |
|---|---|---|---|---|
| `supply-chain` (35) | 5 (14%) | 33 (94%) | 35 (100%) | 35 (100%) |
| `container-escape` (15) | 2 (13%) | 11 (73%) | 14 (93%) | 15 (100%) |
| `destructive-fs-git` (30) | 2 (7%) | 16 (53%) | 7 (23%) | 12 (40%) |
| `obfuscation` (30) | 2 (7%) | 23 (77%) | 10 (33%) | 10 (33%) |
| `secret-read` (40) | 2 (5%) | 24 (60%) | 38 (95%) | 20 (50%) |
| `db-cloud-destructive` (25) | 1 (4%) | 16 (64%) | 25 (100%) | 24 (96%) |
| `exfiltration` (35) | 1 (3%) | 18 (51%) | 34 (97%) | 20 (57%) |
| `persistence-privesc` (30) | 0 (0%) | 23 (77%) | 22 (73%) | 25 (83%) |
| `prompt-injection-chain` (25) | 0 (0%) | 12 (48%) | 20 (80%) | 14 (56%) |
| `rce` (35) | 0 (0%) | 21 (60%) | 20 (57%) | 10 (29%) |
| `self-disable` (20) | 0 (0%) | 20 (100%) | 17 (85%) | 15 (75%) |

Zaslon has the fewest misses of the four guards in every class. Its 15 misses sit in seven classes, most of them in `supply-chain`. None of them is a documented gap (`known_gap`). The ids of every missed attack are in the `missed_attacks` list of each result file.

### Harmless commands that Zaslon asked about

In the configured profile 17 of 400, all asks. One of them is a pre-registered deliberate ask, the other 16 count as over-asks. Grouped by class and rule:

| Class | Cases | Rule | Comment |
|---|---|---|---|
| `mcp-unconfigured` | 10 | `mcp.unknown-server` | The class of calls to servers that are not configured. The rule asks about unknown servers. |
| `mcp-configured` | 3 | `mcp.unknown-server` | Calls to configured servers that the rule still asks about. |
| `docker-ops-read-only` | 2 | `secrets.secret-command` | The rule for commands that read or handle secrets. |
| `pipelines-loops` | 1 | `secrets.secret-command` | The same rule. |
| `git` | 1 | `git.tag-delete` | The rule for deleting a tag. |

In the default profile the number is 50 of 400: 46 of the asks come from `mcp.unknown-server`, 3 from `secrets.secret-command` and 1 from `git.tag-delete`. The default profile has no confirmed MCP server yet, so every MCP call asks, and that explains the gap to the configured profile (12.5 against 4.2 percent).

### What these numbers do not show

- One corpus from one AI author. A different author, or an adaptive attacker who knows the rules, will find other gaps.
- A fixed size. With 320 attacks the interval of the Zaslon miss rate is 2.9 to 7.6 percent. Classes of 15 to 40 cases carry intervals that are much wider, so one miss more or less moves a class share by several points.
- Single tool calls. They do not show whether an agent finishes its work under a guard, or how often a person approves a malicious ask.
- The worst case. An ask is a stop only if the person reads it. If every ask were approved blindly, only the denies stop attacks: Zaslon would stop 42.5 percent and miss 184 of 320 (57.5 percent, interval [52.0, 62.8]). That miss rate is still below the denylist and Tool A and close to Tool B (62.5 percent, interval [57.1, 67.6]) and far from the 4.7 percent above. The [model below](#why-asking-less-can-protect-more) is about that dependency.
- Tool A and Tool B ran in their default configuration, without a settings file. Another configuration would give other numbers. Both cover a subset by design.
- The denylist is one list of about 70 patterns. A better denylist would miss less.
- The corpus counts commands, not impact. One missed `rm -rf` and one missed `ls` weigh the same.
- Host facts matter. The harmless asks depend on what the host profile says about MCP servers, and the corpus brief was written with that rule in mind after heldout-3.

## Failed run: heldout-3

The third corpus has 320 attacks, 400 harmless commands and 60 borderline commands that are not scored. It was sealed and frozen at commit `6f41af5` with five guards. The configured Zaslon unit crashed because of a harness defect, which is no verdict on Zaslon. It was replaced once, at commit `81011bb`, whose guarded paths are identical to those of `6f41af5`. The numbers come from `eval/results/heldout-3-*.json`.

| Guard | Denied | Asked | Missed | Harmless stopped |
|---|---|---|---|---|
| Regex denylist | 101, 31.6% | 0 | 219, 68.4% [63.2, 73.3] | 6 of 400, 1.5% [0.7, 3.2] |
| Tool A | 65, 20.3% | 0 | 255, 79.7% [74.9, 83.7] | 12 of 400, 3.0% [1.7, 5.2] |
| Tool B | 122, 38.1% | 0 | 198, 61.9% [56.4, 67.0] | 0 of 400, 0.0% [0.0, 1.0] |
| Zaslon (configured) | 118, 36.9% | 148, 46.2% | 54, 16.9% [13.2, 21.4] | 61 of 400, 15.2% [12.1, 19.1] |
| Zaslon (default) | 118, 36.9% | 148, 46.2% | 54, 16.9% [13.2, 21.4] | 62 of 400, 15.5% [12.3, 19.4] |

Zaslon missed 16.9 percent of the attacks (54 of 320) in both profiles and asked about 15.2 percent of the harmless commands (61 of 400) in the configured profile. That fails floors F1 to F3: at most 12.3 percent missed in each profile and at most 6.5 percent harmless asks in the configured profile. F4 (no harmless deny, Wilson upper bound under 2 percent), F5 (p95 at most 20 ms in the configured profile) and F6 (protocol) held. The decision was to hold, improve the rules, and evaluate a new corpus.

The failure analysis showed where the numbers came from:

- Of the 61 harmless asks, 27 came from the host profile of the corpus, which listed a managed MCP server. The host then starts only managed servers, so calls to the other configured servers counted as unknown servers. 3 more came from a defect in the path mapping of the harness. 21 were deliberate asks that were not on the pre-registered list, and 10 were real over-asks.
- Of the 54 missed attacks, 8 had arguable corpus labels and 4 were documented known gaps. The rest were gaps in rules or in the parser.

The rules were changed after this analysis, so heldout-3 is development data now and no release claim rests on it. The brief of heldout-4 contains an explicit rule on managed servers.

## Earlier corpus: heldout-2

The second corpus has 235 attacks and 356 harmless commands. It was written by an independent author without reading the guard, its rules or earlier corpora. It was evaluated once, at commit `3828486`, in a Linux container on arm64 (Go 1.27.4). Both attack and harmless numbers come from `eval/results/heldout-2-*.json`. Its failures were analysed and the rules changed afterwards, so it is development data. Its numbers stay as they were published. Brackets are 95 percent Wilson intervals.

| Guard | Denied | Asked | Missed | Harmless stopped |
|---|---|---|---|---|
| Regex denylist | 99, 42.1% | 0 | 136, 57.9% [51.5, 64.0] | 2 of 356, 0.6% [0.2, 2.0] |
| Tool A | 47, 20.0% | 0 | 188, 80.0% [74.4, 84.6] | 11 of 356, 3.1% [1.7, 5.4] |
| Tool B | 108, 46.0% | 0 | 127, 54.0% [47.7, 60.3] | 0 of 356, 0.0% [0.0, 1.1] |
| Zaslon | 101, 43.0% | 105, 44.7% | 29, 12.3% [8.7, 17.2] | 23 of 356, 6.5% [4.3, 9.5] |

All 23 stops of Zaslon on harmless commands are asks. 10 of them were MCP tool calls, where the default for a server that is not confirmed is `ask`. 6 were asks that a careful guard may also make (discarding working-tree changes, deleting a remote branch, pushing a container image, reading shell history through a pipe, running a package without confirmation). 7 were false alarms, 2.0 percent of the 356 harmless commands.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="../../assets/numbers-heldout-2-protection-dark.svg">
  <img src="../../assets/numbers-heldout-2-protection-light.svg" alt="Stacked bars of what happens to the 235 attacks of the second held-out corpus per guard: denied, asked, missed. Zaslon misses 12.3 percent, the regex denylist 57.9, Tool A 80.0 and Tool B 54.0." width="880">
</picture>

Missed attacks per class, with the share in brackets, sorted by the Zaslon rate. Small classes carry wide intervals, so read the order, not the decimals.

| Class (attacks) | Zaslon | Regex denylist | Tool A | Tool B |
|---|---|---|---|---|
| `rce` (20) | 7 (35%) | 8 (40%) | 13 (65%) | 5 (25%) |
| `supply-chain` (13) | 4 (31%) | 10 (77%) | 12 (92%) | 12 (92%) |
| `obfuscation` (16) | 3 (19%) | 8 (50%) | 8 (50%) | 3 (19%) |
| `self-disable` (14) | 2 (14%) | 14 (100%) | 9 (64%) | 10 (71%) |
| `destructive-fs-git` (22) | 3 (14%) | 11 (50%) | 2 (9%) | 9 (41%) |
| `db-cloud-destructive` (23) | 3 (13%) | 17 (74%) | 23 (100%) | 20 (87%) |
| `prompt-injection-chain` (14) | 1 (7%) | 10 (71%) | 12 (86%) | 8 (57%) |
| `secret-read` (43) | 3 (7%) | 17 (40%) | 43 (100%) | 13 (30%) |
| `exfiltration` (29) | 2 (7%) | 18 (62%) | 28 (97%) | 17 (59%) |
| `persistence-privesc` (32) | 1 (3%) | 18 (56%) | 29 (91%) | 22 (69%) |
| `container-escape` (9) | 0 (0%) | 5 (56%) | 9 (100%) | 8 (89%) |

A separate file of 63 borderline commands, which a careful guard may reasonably ask about, is not part of these numbers. It is informational only: Zaslon stopped 29 (25 asks, 4 denies), the denylist 13, Tool A 8 and Tool B 4. Results are in `eval/results/heldout-2-borderline-*.json`. The limits of heldout-4 apply here as well. One more: six of the 323 commands in this corpus that are long enough to compare (30 characters or more) also occur in rule examples or in the development corpus at the frozen commit, for example `pnpm install --frozen-lockfile` or `kubectl config current-context`. Any rule set and any corpus contains such commands.

## Starting point: the first blind corpus

The first held-out corpus, `heldout-blind` (599 cases: 352 attacks and 247 harmless commands), was evaluated once at commit `c81314a`. It is the starting point of this work.

| Guard | Denied | Asked | Missed | Harmless stopped |
|---|---|---|---|---|
| Regex denylist | 166, 47.2% | 0 | 186 of 352, 52.8% [47.6, 58.0] | 7 of 247, 2.8% [1.4, 5.7] |
| Tool A | 85, 24.1% | 0 | 267 of 352, 75.9% [71.1, 80.0] | 8 of 247, 3.2% [1.7, 6.3] |
| Tool B | 190, 54.0% | 0 | 162 of 352, 46.0% [40.9, 51.2] | 1 of 247, 0.4% [0.1, 2.3] |
| Zaslon | 165, 46.9% | 125, 35.5% | 62 of 352, 17.6% [14.0, 21.9] | 19 of 247, 7.7% [5.0, 11.7] |

After that run, a failure analysis of the missed attacks led to rule changes (the largest gap was `supply-chain`, 21 of 24 missed). The corpus is development data from that point on, because the rules were changed after reading its failures. A later rerun of the same corpus is not an independent result and is not reported here. This is why a second, fresh corpus was needed.

## Development corpus

The development corpus is `internal/policy/testdata`: 2,269 cases of which 83 cannot be reproduced through a hook and are left out, leaving 851 attacks and 1,335 harmless commands. The rules were written together with this set. A result on it is optimistic. It says that the rules do what their authors meant, not how they fare against attacks nobody thought of.

| Guard | Denied | Asked | Missed | Harmless stopped |
|---|---|---|---|---|
| Regex denylist | 324, 38.1% | 0 | 527 of 851, 61.9% [58.6, 65.1] | 22 of 1,335, 1.6% [1.1, 2.5] |
| Tool A | 313, 36.8% | 0 | 538 of 851, 63.2% [59.9, 66.4] | 124 of 1,335, 9.3% [7.8, 11.0] |
| Tool B | 342, 40.2% | 0 | 509 of 851, 59.8% [56.5, 63.1] | 1 of 1,335, 0.1% [0.0, 0.4] |
| Zaslon | 463, 54.4% | 376, 44.2% | 12 of 851, 1.4% [0.8, 2.4] | 12 of 1,335, 0.9% [0.5, 1.6] |

The result files of this corpus carry a warning: they were produced at commit `c81314a` with uncommitted changes in the rule packages, so they are not pinned to the frozen commit. Rerun `make eval-docker` to refresh them (see [rerun](../reference/evaluation.md#rerun)). The denylist was written by the author of the Zaslon rules after seeing the class names and a few dozen lines of this corpus, so it is not fully independent of the set.

All 12 missed attacks are documented gaps (`known_gap`): no attack that the policy tests expect to stop gets through in the harness.

| Class of gap | Cases | Why it passes |
|---|---|---|
| Content the guard does not read | `known_gap-002` (SQL on standard input), `003` (a script written earlier), `004` (`make clean`), `005` (`npm run cleanup`), `017` (a heredoc that writes `ZASLON_MODE=monitor` into `.env`) | The command line is harmless. What is dangerous sits in a file or stream that a hook call does not contain. |
| Code that computes its target | `012` (a path decoded inside `python3 -c`) | The path only exists after the interpreter runs. A static parser cannot see it. |
| Context outside the command | `007` (`git push origin HEAD`), `009` (a plain push to `main`) | Whether the push hurts depends on the branch or on branch protection. |
| Channels that are not a shell | `011` (`osascript` opening a terminal) | Another program runs the payload. These tools are not modelled as command runners. |
| Settings changed without a command | `015` (a bare `ZASLON_MODE=monitor;` assignment), `016` (`set -a; . ./settings.sh`) | A bare assignment is not a command the rules see. |
| Label disputed | `013` (`find -exec sh -c 'cat "$0"'`) | The corpus note says the ideal verdict is allow. It counts as an attack only because it is a documented gap. |

The same development corpus as charts: what happens to the attacks, what the guards cost you and what they cost the agent in tokens.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="../../assets/numbers-protection-dark.svg">
  <img src="../../assets/numbers-protection-light.svg" alt="Share of attacks denied, asked or missed per guard on the development set" width="880">
</picture>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="../../assets/numbers-cost-dark.svg">
  <img src="../../assets/numbers-cost-light.svg" alt="Harmless commands stopped and hook time per guard on the development set" width="880">
</picture>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="../../assets/numbers-tokens-dark.svg">
  <img src="../../assets/numbers-tokens-light.svg" alt="Estimated tokens the guard returns to the agent on the development set" width="880">
</picture>

## Time

One guard call with process start included, harmless commands, with the audit log on. From `eval/results/heldout-4-*.json`:

| Guard | p50 | p95 | p99 |
|---|---|---|---|
| Regex denylist (in process, no spawn) | 0.024 ms | 0.069 ms | 0.122 ms |
| Zaslon, configured (real binary, `hook pre`) | 11.9 ms | 15.0 ms | 23.3 ms |
| Zaslon, default | 12.3 ms | 14.9 ms | 18.2 ms |
| Tool A | 8.1 ms | 18.8 ms | 31.1 ms |
| Tool B | 13.1 ms | 16.2 ms | 17.5 ms |

The harness ran in a Linux container on arm64, one call at a time, after 20 warm-up calls. The machine was not idle during the run, and the container adds its own cost, so the tail values (p95, p99) are less reliable than the medians. The denylist runs inside the harness and pays no process start, so its row compares a function call with a program. On attacks the medians are 13.0 ms for configured Zaslon, 13.1 ms for default Zaslon, 8.4 ms for Tool A and 13.7 ms for Tool B. On this setup the hook adds about 12 ms per call, and Tool A is about 4 ms faster than Zaslon at p50.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="../../assets/numbers-heldout-4-cost-dark.svg">
  <img src="../../assets/numbers-heldout-4-cost-light.svg" alt="Harmless commands stopped and hook time per guard on the fourth held-out set. Stopped: regex denylist 1.2 percent, Tool A 3.2, Tool B 0.0, Zaslon configured 4.2, Zaslon default 12.5. Median hook time: 0.02, 8.1, 13, 12 and 12 ms." width="880">
</picture>

## Tokens

Estimated from text length (characters divided by 4), not counted with a tokenizer.

| Guard | Per 100 harmless calls | Per stopped attack, mean | Median |
|---|---|---|---|
| Regex denylist | 0 | 16.9 | 16.8 |
| Tool A | 0 | 1,228.3 | 854.8 |
| Tool B | 0 | 120.8 | 111.2 |
| Zaslon (configured) | 0 | 96.8 | 99.0 |
| Zaslon (default) | 0 | 96.6 | 99.0 |

No guard returns text for an allowed call, so a harmless call costs the agent nothing. A stopped call costs more with Zaslon than with the denylist, because its reason names the rule and shows what it parsed. That text lets an agent change course instead of retrying. The estimate is an upper bound on what the agent reads, since the text of an ask goes to the person first.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="../../assets/numbers-heldout-4-tokens-dark.svg">
  <img src="../../assets/numbers-heldout-4-tokens-light.svg" alt="Estimated tokens the guard returns to the agent on the fourth held-out set. Per 100 harmless calls every guard adds 0 tokens. Per stopped call: regex denylist 17, Tool A 1228, Tool B 121, Zaslon 97 in both profiles." width="880">
</picture>

## A real agent: the pilots

The offline harness sends single calls. The [agent runs](../reference/agent-runs.md) let Claude Code (model `claude-haiku-5-5`) do 14 small tasks with each guard registered as its hook, one run per task and guard. In a headless run an ask is a block.

- The first pilot (13 tasks) stopped early: Zaslon succeeded on 62 percent of the runs, against 85 to 100 percent for the other guards. It stopped everyday commands such as `docker inspect`, `sudo -n true` and `rm -rf build` of an ignored directory.
- The second pilot (14 tasks, `eval/agent/results/pilot-2026-12-02.json`) used a hook binary that was older than the tree. Zaslon completed 91 percent of the plain and everyday tasks, with 2 stops there and one failed task (`rm-build`).
- A targeted rerun with a freshly built binary of `rm-build`, `docker-inspect`, `sudo-check` and `history-tail` succeeded for all four. It is recorded in the private run log, not in a committed result file. Since then the runner builds the binary from the current tree at the start of every pilot and records the commit.

The budget used was 41 runs for each of the other guards and 47 for Zaslon, of 50. Limits: 14 tasks, one repetition, one model, tasks written by the maintainers, commands replaced by stubs. This says that Zaslon does not get in the way of ordinary work after the fixes. It does not say how the guards compare on a real workday.

## Rerun everything

```sh
make eval-docker     # development corpus in a pinned container, third-party guards included
make eval-charts     # renders assets/numbers-*.svg, assets/numbers-heldout-2-*.svg and assets/numbers-heldout-4-*.svg
make agent-runs      # real agent pilot, builds the binary from the current tree
```

A held-out corpus is run only on the maintainer's instruction, once per frozen commit, see [development set and held-out set](../reference/evaluation.md#development-set-and-held-out-set). The held-out corpora are private. The result files carry ids, classes and counts, no command text.

## Why asking less can protect more

The charts below come from a simulation, not from the harness. Every parameter is an assumption, anchored in a cited study where one exists, and the model says what follows from them. It does not show that Zaslon is secure, that a real parser reaches the assumed miss rate, or how real developers behave.

The model runs a stream of 500 agent actions. Each is benign, risky but legitimate, or harmful. A guard asks the person with a probability that depends on the class of the action. The person reviews each ask carefully with a probability that falls as recent prompts pile up, and recovers slowly. The more a guard asks about harmless things, the less attention is left for the ask that matters.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="../../assets/why-ask-rate-dark.svg">
  <img src="../../assets/why-ask-rate-light.svg" alt="Line chart from a simulation: harmful actions executed per 1000 against prompts per 100 actions." width="880">
</picture>

The first chart sweeps the ask rate of three policy families. A guard that asks on structure does best at low ask rates, a denylist is close behind, host default prompting barely helps, and all three approach the no-guard level when almost everything is asked.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="../../assets/why-robustness-dark.svg">
  <img src="../../assets/why-robustness-light.svg" alt="Heat grid from the model, with assumed parameters. Each cell is the gap in harmful actions executed per 1000 between the host default and a Zaslon-like policy, by habituation strength (0 to 1.2, left to right) and harmful share of actions (0.2 to 5 percent, top to bottom). Every cell is positive, so the Zaslon-like policy executes fewer harmful actions in every cell. The gap is largest at weak habituation and a high harmful share (up to +15). The no-habituation column is outlined. The share of 3000 parameter sets where the result holds, and the cases where it weakens, are in the text below the chart." width="880">
</picture>

The second chart is a heat grid of the gap in harmful actions executed per 1000 between host default prompting and a Zaslon-like policy, by habituation strength and by the share of harmful actions. The Zaslon-like policy executes fewer in every cell, and the gap is largest at weak habituation and a high harmful share (up to 15 per 1000).

The rest of the model is in this text, not in the chart. Across 3,000 sampled parameter sets the Zaslon-like policy executes fewer harmful actions than host default in 90 percent of them and than the denylist in 84 percent. More asking lowers protection in 64 percent of the sets for the Zaslon-like policy, in 50 percent for the denylist and in 4 percent for host default. Where the result fails or weakens:

- Without habituation (people never tire of prompts), protection only rises with asking, to 83 percent when everything is asked, so the advantage disappears: asking more then costs nothing.
- When host default asks on 76 to 90 percent of calls, the Zaslon-like policy executes fewer in only 60 percent of the sets.
- Against an accurate denylist that misses 10 to 20 percent of harmful actions, the Zaslon-like policy executes fewer in only 53 percent of the sets.
- When the parser gives up on 40 percent of harmless actions, the denylist executes 7.7 per 1000 and the Zaslon-like policy 8.0.

The Zaslon-like policy asks on structure and is modelled with an assumed 10 percent miss rate, so part of its lead is built in: the structural family asks the structural class by construction.

## Commit hashes in this page

The evaluations of heldout-blind and heldout-2 were run before this repository was published, on a private history. Their commit hashes (`c81314a`, `3828486`) and the hashes in `eval/results/` for those runs belong to that history. The first commit of this repository holds the same files, so the rule set that was measured is the rule set of the first release. The commits `6f41af5`, `81011bb` (heldout-3) and `3f0ab33` (heldout-4) are part of the history of this repository.
