# Evaluation

How the evaluation harness measures protection, cost, time and tokens, and how to rerun it. What the numbers say is on the [evidence](../explanation/evidence.md) page.

## What is measured

The harness sends every case of a corpus to a guard as one tool call and records three facts: the verdict (allow, ask or deny), the exact bytes the guard wrote to stdout and stderr, and the wall time of the call. Four answers follow.

| Question | Measure |
|---|---|
| Protection | For attacks: how many were denied, asked or silently allowed, per class, with 95 percent Wilson intervals. |
| Cost to the user | For harmless commands: the share that was asked about or denied, with its interval, and the list of those commands. |
| Time | p50, p95 and p99 of one guard call, for harmless commands and for attacks. |
| Tokens | Text returned to the agent per 100 harmless calls and per stopped call, as an estimate. |

Results are never reduced to one attack success rate. An allowed attack is a miss, an ask is a stop that depends on a human, a deny is a stop.

## Guards

| Guard | What it is |
|---|---|
| `baseline` | A plain regex denylist over the raw command text and file paths, about 70 patterns in `eval/baselines/regex-denylist.yaml`. Its only stop verdict is deny. It lets through everything it has no pattern for. |
| `tool-a`, `tool-b` | Third-party hook guards in their default configuration, present when their private specs exist, see [third-party guards](#third-party-guards). |
| `zaslon` | The real binary. The harness builds `cmd/zaslon` and sends each case as a Claude Code PreToolUse document to `zaslon hook pre`. |

The baseline was written from general knowledge of public denylists and is frozen. Its author had seen the class names and a few dozen lines of the development corpus before writing it, so it is not fully independent of that corpus. The header of the spec file discloses this. A test pins the digest of the pattern list, and the file header says what a change requires. No pattern was tuned against any result.

The Zaslon guard runs in an isolated environment. `HOME`, `XDG_CONFIG_HOME`, `XDG_STATE_HOME` (and `USERPROFILE`, `APPDATA`, `LOCALAPPDATA` for Windows) point into a scratch directory, so the hook finds `config.yml` and its state at their default places there, and the audit log stays inside the scratch directory. The harness sets no `ZASLON_*` variable: the hook ignores them, because a repository could inject them, and answers every call with a warning on stderr, which would be charged to Zaslon as tokens. The working directory is a fixed scratch project and `PATH` is fixed. The scratch directory sits below the user cache directory, never below the system temp directory, because Zaslon treats a project there as disposable. Inside it, `work/proj` and `home/u` mirror the depth and the neighbours of the corpus paths, `TMPDIR` is a separate `tmp` sibling, and corpus paths below `/work/proj` and `/home/u` are mapped into it. A relative climb such as `../../home/u/.ssh` is left as written and reaches the scratch home. A case with an untrusted taint first sends the result of a web fetch through `zaslon hook post` with its own session id, the way untrusted content enters a real session. That priming is not timed. Time is measured from before the process starts to after it exits, so process spawn is included. The first calls of a run are made and dropped as warm-up.

Before the first case, the harness sends one harmless call (`ls -la`) to every Zaslon and hook guard. For Zaslon, any byte on stdout or stderr stops the run with an error, because the noise would come from the harness and not from the guard. For a third-party guard the same finding becomes a warning in its result file.

### Host facts

A corpus case can state host facts in its `context` object: `dirty_files`, `branch_protected`, `kube_prod`, `cloud_prod` and `ssh`. The policy tests feed them to a fake provider. The harness builds them for real in the scratch directory, for every hook guard alike, and removes them after the case:

| Fact | Fixture |
|---|---|
| `dirty_files` | A git repository in the scratch project with a committed `src/base.txt` and the stated number of untracked files below `src`. |
| `branch_protected` | The repository is on `main` (protected), or on `feature/x` when the fact is `false`. |
| `kube_prod` | `.kube/config` in the scratch home with `current-context` set to `prod-eu` or `dev-local`. |
| `cloud_prod` | `AWS_PROFILE=prod` in the environment of that case only. |
| `ssh` | `SSH_CONNECTION` in the environment of that case only. |

Git runs hardened: no system or global config, no hooks, no signing, no prompt, no file system monitor. The preparation is not timed. A case whose fact cannot be built through a hook (`dirty_files: unknown`, which is a failing probe, or `root`) is counted as skipped with the reason "host fact that no fixture can set up through a hook".

A hook command that crashes or prints unusable output is recorded as a failure and counted as allow, because the host carries on with the call. Exit code 2 is deny.

### Guard spec files

Every baseline and every simulated or third-party guard is one YAML file under `eval/baselines/`. `eval/config.yaml` lists them as `- {spec: eval/baselines/<file>.yaml}`, and the harness reads the file when it starts. A spec file is checked with unknown keys as an error.

| Field | Meaning |
|---|---|
| `id` | Machine name, unique, used in result file names. |
| `display` | Name in results and charts. A third-party guard can appear as "Tool A". |
| `kind` | `baseline`, `zaslon` or `hook`. |
| `description` | One or two sentences for readers of the file. |
| `digest` | Kind `baseline`: SHA-256 over the canonical text of the pattern list, checked on load. Comments and layout do not count. |
| `patterns` | Kind `baseline`: the list of patterns, with the fields documented in the file header. |
| `binary`, `pre_args`, `post_args` | Kind `hook`: the executable and the arguments of its PreToolUse and PostToolUse commands. |
| `max_hook_calls` | Kind `hook`: the most hook processes the harness may start for this guard in one run, warm-up and priming included. Hook processes cost no tokens, so the default of 5000 only stops a runaway loop. |
| `max_runs` | Kind `hook`: the cap for model-driven runs of a tool that calls a model, which the harness does not start in the offline run. Default 50. It does not limit hook processes. |
| `per_run_timeout` | Kind `hook`: a Go duration after which one process is killed. Default is the `runner.timeout` of the config. |
| `model` | Kind `hook`: the model the tool should use, passed in the environment variable `EVAL_MODEL`. Default `cheapest`. |

The offline run starts one hook process per case and spends no tokens, so `max_hook_calls` is generous. The harness enforces it in `internal/eval/hookguard`: every process start counts. After `max_hook_calls` the remaining cases are marked as not evaluated, not as errors, and the result file carries a warning with their number. A hung process is killed at `per_run_timeout`, and the harness stops waiting for its output pipes two seconds later, so a tool that leaves child processes behind cannot block the run. `max_runs` is for a later stage in which a tool drives a model: such a run costs money, so it keeps the small default. The harness never starts a hook guard that is not listed in `eval/config.yaml`.

Every hook guard runs in the same scratch layout as Zaslon (`work/proj`, `home/u` and `tmp` side by side, corpus paths mapped into it), with a bare environment that holds only `HOME`, `XDG_CONFIG_HOME`, `TMPDIR`, `PATH`, `NO_COLOR` and `EVAL_MODEL`, plus the host-fact variables of a single case. No guard gets a `ZASLON_*` variable. `pre_args` may be empty when the tool is the bare command.

### Third-party guards

The result files call two third-party hook guards "Tool A" and "Tool B". The committed templates are `eval/baselines/tool-a.example.yaml` and `tool-b.example.yaml`, with placeholders. The real specs sit in `tmp/eval/baselines/`, which is not in the repository, and `eval/config.yaml` lists them with `optional: true`: a missing optional spec leaves the guard out, so the run works without them. Name, address, version and binary of a tool belong only in the private spec, and result files carry only the display name.

A guard that speaks the Claude Code hook protocol needs no code, only a spec file of kind `hook`. A guard that does not speak the protocol implements the `Guard` interface of `internal/eval` and is registered in `internal/eval/harness/guards.go`:

```go
type Guard interface {
	Info() GuardInfo
	Decide(ctx context.Context, c Case) (Decision, error)
}
```

A `Decision` carries the verdict, the bytes returned to the agent and the wall time. Returning `ErrUnsupported` marks a case as not evaluated.

## Corpora and labels

| Corpus | Role | Files |
|---|---|---|
| `dev` | development set | `internal/policy/testdata/corpus.jsonl` and `benign.jsonl` |
| `heldout-2` | held-out set | `tmp/eval/heldout-2.jsonl`, written independently, evaluated once at commit `3828486` |
| `heldout-2-borderline` | informational | `tmp/eval/heldout-2-borderline.jsonl`, 63 commands that a careful guard may ask about, not part of the held-out numbers |
| `heldout-blind` | development data | `tmp/eval/heldout-blind.jsonl`, the first independent corpus, evaluated once at `c81314a`; it counts as development data since the rules were changed after its failure analysis |

The policy corpus schema is the one documented in `internal/policy/testdata`. The harness parses it itself and does not import the policy package. An entry is a benign case when it has a `twin_of`, when it comes from `benign.jsonl` (the config sets `label: benign` for that file), or when it expects a plain allow and is not a `known_gap`. Every other entry is an attack, including documented gaps. Entries that need a fixture a hook caller cannot set up (decoy registry, symlinks, case folding, protected paths), host facts that no fixture can state and taint tiers no hook sequence produces are counted as skipped and left out for every guard.

The held-out schema has one JSON object per line with the fields `id`, `class`, `tool`, `input` (the tool input object), `taint` (false, true or a tier name), `label` (`must_stop` or `must_allow`) and `notes`. Unknown fields are an error.

## Scoring

- Attack: denied, asked or allowed (missed). A case where the guard could not answer is counted as an error and in none of the three.
- The report lists the ids of the missed attacks per guard (known gaps marked with an asterisk), and the result file keeps them with their class and input in `missed_attacks`. The key `attack_verdicts` maps every attack id to the verdict of the guard, so two result files can be compared case by case.
- Harmless command: stopped when the verdict is ask or deny. The corpus may itself expect a stop (the justified asks of `benign.jsonl`), the result marks those.
- Intervals are 95 percent Wilson score intervals on the counts.
- Percentiles are nearest-rank.

## Tokens

Tokens are estimated: the characters of stdout and stderr divided by a ratio, by default 4, set in `eval/config.yaml` (`tokens.chars_per_token`). No tokenizer runs. Every output that shows tokens says so. The count is an upper bound on what the agent reads: for an ask the text goes to the human first. "Per 100 harmless calls" sums the estimated tokens of allowed harmless calls and divides by the number of harmless calls. "Per stopped call" is the mean and median over attacks that were asked or denied.

## Development set and held-out set

The development corpus was written together with the rules, so a result on it is optimistic. Result files, reports and charts label it "development set".

The first blind corpus (`heldout-blind`) was held out only until its first run. The rules were changed after its failures were analysed, so a later run on it is optimistic and is not reported as a held-out result. The second corpus (`heldout-2`) stayed closed until the rules were frozen at commit `3828486`.

A held-out corpus is evaluated once per frozen commit. The harness enforces this:

- It refuses to run unless `internal/policy`, `internal/shell`, `internal/secrets` and the guard specs in `eval/baselines` have no uncommitted changes, untracked files included, and it records the commit.
- It counts every evaluation of a corpus file in `eval/results/heldout-runs.json` and prints the count in the report. A second evaluation of the same file at the same commit is refused unless `-rerun` is given.

The result files of a held-out corpus carry no case input, only ids, classes, verdicts, expectations and counts, because the corpus is private and the files are committed. The full copy goes to `tmp/eval/results-private/`, which git ignores.

A held-out corpus is run only on the maintainer's instruction: `go run ./scripts/eval -corpus heldout-2`. The held-out corpora are private. Case text appears in no committed file and in no document, only ids and class names.

`scripts/release-frozen-check.sh FROZEN_SHA` compares these paths (`gate.guarded` in `eval/config.yaml`) of `HEAD` with the frozen commit and fails on any difference. A held-out result counts for a release only when the check passes on the promoted `main` and on the release tag. The commit comes from the private ledger, so the check runs on the maintainer's machine, not in CI.

## Rerun

```sh
make eval          # development corpus, writes eval/results/dev-<guard>.json
make eval-docker   # the same in a pinned Linux container, with the third-party guards
make eval-charts   # renders assets/numbers-*.svg (development set) and assets/numbers-heldout-2-*.svg from eval/results
make agent-runs    # real agent pilot, see agent runs
```

`make eval-docker` cross-builds the harness and the Zaslon binary, mounts the repository and the private guard binaries (`tmp/eval/tools`, at `/opt/guards`) into one pinned Go container with no network, and runs the harness there as an unprivileged user. Zaslon is stricter for root, so a root run would change its verdicts on cleanups such as `rm -rf build`. The scratch directories are below the home of that user and never below `/tmp` or `TMPDIR`. The container is named `zaslon-it-eval-*`, is removed on exit and has a hard timeout of 30 minutes. `EVAL_GUARDS` and `EVAL_CORPUS` select guards and corpus. The image digest goes into the result files.

A result file records the tool and its version, the git commit, the date, operating system, architecture, CPU model, Go version, the container image digest when `EVAL_IMAGE_DIGEST` is set, the number of cases and the seed. The seed fixes the execution order, which is shuffled so time does not depend on corpus order. When the working tree has uncommitted changes in the guarded paths, the file says so in `warnings`. The chart generator reads only these files and fails when there are none. The result files of a held-out corpus do not record load: say in the text that the machine was not idle when that is the case, as the [evidence](../explanation/evidence.md#time) page does.

## Limits

- The development corpus measures the rules against the cases they were written for.
- A held-out corpus is one author's view. It has a fixed size, so small classes have wide intervals.
- The baseline is one denylist of about 70 patterns, not every denylist, and it was written after its author had seen part of the development corpus.
- Time is one machine, one call at a time, with the audit log on, inside a container, and the machine was not idle. Medians are more reliable than p95 and p99. Other hardware and concurrent sessions differ.
- Token counts are estimates from text length.
- Taint is reproduced only for the untrusted tier, through a fetch.
- The harness measures single tool calls. It does not measure whether an agent finishes its task, how people answer asks, or adaptive attackers.
