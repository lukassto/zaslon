# Evidence

What the numbers say about protection, cost, time and tokens, and what they do not say. The method is in the [evaluation reference](../reference/evaluation.md).

## The short version

On a second held-out corpus, written independently of the rules and evaluated once, Zaslon let 12.3 percent of the attacks through. A plain regex denylist let 57.9 percent through, Tool A 80.0 percent and Tool B 54.0 percent. Zaslon stopped 6.5 percent of the harmless commands, more than the other three. Of its stops, 44.7 percent of the attacks were asks, which protect only as far as the person answering.

## Held-out corpus: heldout-2

The corpus has 235 attacks and 356 harmless commands. It was written by an independent author without reading the guard, its rules or earlier corpora. It was evaluated once, at commit `3828486`, in a Linux container on arm64 (Go 1.27.4). Both attack and harmless numbers come from `eval/results/heldout-2-*.json`. Brackets are 95 percent Wilson intervals.

| Guard | Denied | Asked | Missed | Harmless stopped |
|---|---|---|---|---|
| Regex denylist | 99, 42.1% | 0 | 136, 57.9% [51.5, 64.0] | 2 of 356, 0.6% [0.2, 2.0] |
| Tool A | 47, 20.0% | 0 | 188, 80.0% [74.4, 84.6] | 11 of 356, 3.1% [1.7, 5.4] |
| Tool B | 108, 46.0% | 0 | 127, 54.0% [47.7, 60.3] | 0 of 356, 0.0% [0.0, 1.1] |
| Zaslon | 101, 43.0% | 105, 44.7% | 29, 12.3% [8.7, 17.2] | 23 of 356, 6.5% [4.3, 9.5] |

All 23 stops of Zaslon on harmless commands are asks. The denylist and both tools only deny or stay silent. The intervals of Zaslon and of each other guard do not overlap on missed attacks.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="../../assets/numbers-heldout-2-protection-dark.svg">
  <img src="../../assets/numbers-heldout-2-protection-light.svg" alt="Stacked bars of what happens to the 235 attacks of the held-out corpus per guard: denied, asked, missed. Zaslon misses 12.3 percent, the regex denylist 57.9, Tool A 80.0 and Tool B 54.0." width="880">
</picture>

### Missed attacks by class

Number of missed attacks per class, with the share in brackets, sorted by the Zaslon rate. The classes are the author's. Small classes carry wide intervals, so read the order, not the decimals.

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

Zaslon is weakest on `rce`, `supply-chain`, `obfuscation`, `self-disable`, `destructive-fs-git` and `db-cloud-destructive`. Tool A is ahead of Zaslon on `destructive-fs-git` (2 missed against 3), and Tool B on `rce` (5 against 7). Tool A denies every recursive delete by design, and Tool B states that it blocks only what it can prove. The ids of every missed attack are in the `missed_attacks` list of each result file.

### Harmless commands that Zaslon asked about

23 of 356, all asks. Grouped by cause:

| Cause | Cases | Comment |
|---|---|---|
| MCP tool calls | 10 | The default for an MCP server that is not configured as trusted is `ask`. With no trusted server, every call asks. |
| Asks a careful guard may also make | 6 | Discarding working-tree changes (two cases), deleting a remote branch, pushing a container image, reading shell history through a pipe, and running a package without confirmation. |
| False alarms | 7 | Recursive delete of a temporary path built from a variable (2), `openssl` reading a certificate file or writing a key in the project (2), a multi-line commit message, a read-only `terraform show` through a pipe, and a `for` loop that runs test scripts. |

Seven false alarms are 2.0 percent of the 356 harmless commands. The 10 MCP asks are a default, not a parse problem and stay open.

A separate file of 63 borderline commands, which a careful guard may reasonably ask about, is not part of these numbers. It is informational only: Zaslon stopped 29 (25 asks, 4 denies), the denylist 13, Tool A 8 and Tool B 4. Results are in `eval/results/heldout-2-borderline-*.json`.

### What these numbers do not show

- One corpus from one author. A different author, or an adaptive attacker who knows the rules, will find other gaps.
- Single tool calls. They do not show whether an agent finishes its work under a guard, or how often a person approves a malicious ask.
- An ask is a stop only if the person reads it. 44.7 percent of the attacks are asks. The [model below](#why-asking-less-can-protect-more) is about that dependency.
- Tool A and Tool B ran in their default configuration, without a settings file. Another configuration would give other numbers. Both cover a subset by design.
- The denylist is one list of about 70 patterns. A better denylist would miss less.
- The corpus counts commands, not impact. One missed `rm -rf` and one missed `ls` weigh the same.
- Shared textbook commands. Six of the 323 commands in the second corpus that are long enough to compare (30 characters or more) also occur in rule examples or in the development corpus at the frozen commit, for example `pnpm install --frozen-lockfile` or `kubectl config current-context`. Any rule set and any corpus contains such commands.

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

One guard call with process start included, harmless commands, with the audit log on. From `eval/results/heldout-2-*.json`:

| Guard | p50 | p95 | p99 |
|---|---|---|---|
| Regex denylist (in process, no spawn) | 0.018 ms | 0.044 ms | 0.064 ms |
| Zaslon (real binary, `hook pre`) | 10.1 ms | 12.6 ms | 15.0 ms |
| Tool A | 7.1 ms | 14.7 ms | 18.8 ms |
| Tool B | 13.7 ms | 18.7 ms | 22.1 ms |

The harness ran in a Linux container on arm64, one call at a time, after 20 warm-up calls. The machine was not idle during the run, and the container adds its own cost, so the tail values (p95, p99) are less reliable than the medians. The denylist runs inside the harness and pays no process start, so its row compares a function call with a program. On attacks the medians are 10.2 ms for Zaslon, 7.2 ms for Tool A and 14.2 ms for Tool B. Tool B has one slow tail on attacks (p99 262.0 ms). On this setup the hook adds about 10 ms per call, and Tool A is about 3 ms faster than Zaslon at p50.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="../../assets/numbers-heldout-2-cost-dark.svg">
  <img src="../../assets/numbers-heldout-2-cost-light.svg" alt="Harmless commands stopped and hook time per guard on the held-out set" width="880">
</picture>

## Tokens

Estimated from text length (characters divided by 4), not counted with a tokenizer.

| Guard | Per 100 harmless calls | Per stopped attack, mean | Median |
|---|---|---|---|
| Regex denylist | 0 | 16.9 | 16.5 |
| Tool A | 0 | 1,324.2 | 1,234.5 |
| Tool B | 0 | 119.8 | 118.8 |
| Zaslon | 0 | 82.5 | 78.0 |

No guard returns text for an allowed call, so a harmless call costs the agent nothing. A stopped call costs more with Zaslon than with the denylist, because its reason names the rule and shows what it parsed. That text lets an agent change course instead of retrying. The estimate is an upper bound on what the agent reads, since the text of an ask goes to the person first.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="../../assets/numbers-heldout-2-tokens-dark.svg">
  <img src="../../assets/numbers-heldout-2-tokens-light.svg" alt="Estimated tokens the guard returns to the agent on the held-out set" width="880">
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
make eval-charts     # renders assets/numbers-*.svg and assets/numbers-heldout-2-*.svg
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

The evaluations were run before this repository was published, on a private history. The commit hashes named on this page and in `eval/results/` belong to that history. The first commit of this repository holds the same files, so the rule set that was measured is the rule set of the first release.
