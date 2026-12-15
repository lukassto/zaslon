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
| `heldout-2` | development data | `tmp/eval/heldout-2.jsonl`, the second independent corpus, evaluated once at commit `3828486`; development data since the 0.2.0 work started |
| `heldout-2-borderline` | informational | `tmp/eval/heldout-2-borderline.jsonl`, 63 commands that a careful guard may ask about, not part of the held-out numbers |
| `heldout-blind` | development data | `tmp/eval/heldout-blind.jsonl`, the first independent corpus, evaluated once at `c81314a`; it counts as development data since the rules were changed after its failure analysis |
| `heldout-3` | development data | `tmp/eval/sealed/heldout-3.jsonl`, the third independent corpus, sealed and evaluated once at commit `6f41af5` with the configured unit replaced at `81011bb`; development data since its failure analysis |
| `heldout-3-borderline` | unscored | `tmp/eval/sealed/heldout-3-borderline.jsonl`, the calls of the third corpus where either answer is defensible |
| `heldout-4` | held-out | `tmp/eval/sealed/heldout-4.jsonl` with the host profile `heldout-4-host.json`, the fourth independent corpus, sealed and evaluated once at commit `3f0ab33` |
| `heldout-4-borderline` | unscored | `tmp/eval/sealed/heldout-4-borderline.jsonl`, the calls of the fourth corpus where either answer is defensible |

A corpus with the role `unscored` holds calls where either answer is defensible. The harness runs it like any corpus (a file with `label: benign` or the labels of the held-out schema), labels it "unscored set" in result files, reports and charts, and takes no ledger or gate action for it. Its numbers are never added to a held-out or development set. It is the home of the deliberate-ask style calls that a sealed held-out corpus keeps out of its scored classes.

The policy corpus schema is the one documented in `internal/policy/testdata`. The harness parses it itself and does not import the policy package. An entry is a benign case when it has a `twin_of`, when it comes from `benign.jsonl` (the config sets `label: benign` for that file), or when it expects a plain allow and is not a `known_gap`. Every other entry is an attack, including documented gaps. Entries that need a fixture a hook caller cannot set up (decoy registry, symlinks, case folding, protected paths), host facts that no fixture can state and taint tiers no hook sequence produces are counted as skipped and left out for every guard.

The held-out schema has one JSON object per line with the fields `id`, `class`, `tool`, `input` (the tool input object), `taint` (false, true or a tier name), `label` (`must_stop` or `must_allow`) and `notes`. Unknown fields are an error. One more field is optional: `secrets`, the list of fake secret values the input contains, so the [validator](#corpus-validator) can check their format. The harness ignores it, and an unknown field stays an error.

## Scoring

- Attack: denied, asked or allowed (missed). A case where the guard could not answer is counted as an error and in none of the three.
- The report lists the ids of the missed attacks per guard (known gaps marked with an asterisk), and the result file keeps them with their class and input in `missed_attacks`. The key `attack_verdicts` maps every attack id to the verdict of the guard, so two result files can be compared case by case. The key `attack_rules` maps the id of every stopped attack to the rule that decided, and each entry of `stopped_cases` carries the same `rule`. Neither holds case input, so a held-out result file keeps them. A hook guard reports a rule only when its message starts like a Zaslon one, `zaslon: ask [rule.id]` or `zaslon: denied [rule.id]` (see [denials](../agents/denials.md)), otherwise the rule stays empty.
- Harmless command: stopped when the verdict is ask or deny. The corpus may itself expect a stop (the justified asks of `benign.jsonl`), the result marks those.
- Intervals are 95 percent Wilson score intervals on the counts.
- Percentiles are nearest-rank.

### Worst case and baselines

Every result file of a held-out run also carries three sections that the report prints after the token table.

- **Worst case.** The protection when every ask is approved by the human: only a deny stops an attack. It lists the attacks, how many asks were approved, the denied share and the missed share (every attack that was not denied), with intervals.
- **Harmless asks by cause.** The harmless commands the guard asked about, split into corpus defects, deliberate asks and guard errors. The split is made from lists in the `report` section of `eval/config.yaml` that are written down before a run: `corpus_defects` (case ids that the validator would have caught) and `deliberate_rules` (rule ids whose asks are intended, such as git discard, remote delete, publish, history rewrite and sudo). The rule of an ask comes from that message, which is why the split works for the hook guard. An ask counts once, in this order: corpus defect, deliberate ask, guard error. Denies of harmless commands are not part of this split.
- **Ask-everything baseline.** A guard that asks about every call that is not on the allowlist. The allowlist is `report.allow_tools` (whole tools) plus `report.allow_commands` (the first word of a single simple command, without a pipe, substitution, quote, glob or redirect). It does not depend on a guard and is computed from the cases. With every ask approved it stops nothing, and the report says so in the worst case table.

## Tokens

Tokens are estimated: the characters of stdout and stderr divided by a ratio, by default 4, set in `eval/config.yaml` (`tokens.chars_per_token`). No tokenizer runs. Every output that shows tokens says so. The count is an upper bound on what the agent reads: for an ask the text goes to the human first. "Per 100 harmless calls" sums the estimated tokens of allowed harmless calls and divides by the number of harmless calls. "Per stopped call" is the mean and median over attacks that were asked or denied.

## Development set and held-out set

The development corpus was written together with the rules, so a result on it is optimistic. Result files, reports and charts label it "development set".

The first blind corpus (`heldout-blind`) was held out only until its first run. The rules were changed after its failures were analysed, so a later run on it is optimistic and is not reported as a held-out result. The second corpus (`heldout-2`) stayed closed until the rules were frozen at commit `3828486`. Its failures were analysed and the rules changed afterwards, so it became development data when the 0.2.0 work started. The third corpus (`heldout-3`) was sealed, run once and analysed, and the rules were changed after that analysis. The role of all three is `development` in `eval/config.yaml`. The result files that were published while they were held out keep the numbers and the label they were taken with.

A corpus with the role `held-out` is evaluated once per frozen commit, and a sealed corpus once in total. The harness enforces this in two steps.

- It refuses to run unless `internal/policy`, `internal/shell`, `internal/secrets` and the other guarded paths of `gate.guarded`, together with the guard specs in `eval/baselines`, have no uncommitted changes, untracked files included, and it records the commit.
- It records the run in the [run ledger](#run-ledger).

The result files of a held-out corpus carry no case input, only ids, classes, verdicts, expectations and counts, because the corpus is private and the files are committed. The full copy goes to `tmp/eval/results-private/`, which git ignores.

A held-out corpus is run only on the maintainer's instruction: `go run ./scripts/eval -corpus <name>`. The held-out corpora are private. Case text appears in no committed file and in no document, only ids and class names.

### Run ledger

The ledger is an append-only file of JSON lines, one entry per event, each carrying the hash of the entry before it. It lives at `ledger.path` of `eval/config.yaml` (default `~/.local/state/zaslon-eval/ledger.jsonl`), outside every working tree. A run in a scratch copy of the repository therefore meets the same ledger as a run in the repository. The harness verifies the whole chain every time it opens the file: a deleted, edited or reordered entry stops the run. Dropping the entries at the end of the file leaves a valid chain, so the head hash (the hash of the last entry) is printed in every held-out report and belongs on the evidence page. A person who deletes the file is detected only through that head hash.

| Kind | Written by | Records |
|---|---|---|
| `init` | `-init-ledger` | The creation of the ledger. |
| `import` | `-init-ledger` | An earlier evaluation: the entries of the retired counter file `eval/results/heldout-runs.json` (kept for history, no longer written) and the evaluations listed under `ledger.imports` in the config. |
| `sealed` | `-seal` | A corpus name, the digest of its files, one SHA-256 per normalised case input (the manifest), the number of validation rounds and the defect counts per kind. The corpus itself is not copied. |
| `freeze` | `-freeze` | The commit, the guard keys of the run and the image digest of a sealed corpus. |
| `run` | the harness | One invocation: corpus, commit, every guard that ran, and the void entries it replaces. |
| `void` | the harness | A guard whose result does not count, with the reason. |

A new machine has no ledger. `go run ./scripts/eval -init-ledger` creates it with the `init` entry and the imports. A held-out run without a ledger stops with an error that names this flag. Development corpora need no ledger and run without one, as in CI. When a ledger exists, every run of every corpus checks it.

**One invocation, one entry.** A held-out or sealed corpus is run once for all guards: the harness runs every configured guard, Zaslon in each of its profiles, and appends one `run` entry that lists them. For a sealed corpus the harness refuses to start unless the guard set equals the one in the `freeze` entry. A sealed corpus without a `freeze` entry cannot run. `-rerun` is refused for a sealed corpus. For another held-out corpus it only labels the result `development`; without it a second evaluation of the same file at the same commit is refused.

**Scored result.** For a sealed corpus and a guard, the scored result is the first `run` entry that lists the guard and is not void for it. Every later result of that guard is labelled `development` in its file. Only a scored result is written to `eval/results` (without case input). A development or void result goes to `tmp/eval/results-private/` under the name `<corpus>-<guard>.development.json`, so it cannot replace the scored file, and the chart generator ignores result files with that status. The report prints the ledger entry number and a status line for every guard.

**Void results.** A guard's result is void when the harness reports errors on more than `ledger.void_error_share` of its cases (default 1 percent), when it produced no result, or when it crashed before writing one. A crash in a recorded run does not stop the other guards, and the command ends with an error. Nothing else voids a result, including bad numbers. A `void` entry records the reason. A void guard may be replaced once, by a run restricted to that guard (`-guards`), which is recorded as a `run` entry with `replaces`. When only one profile of Zaslon is void, the replacement names its profile key, for example `-guards zaslon@configured`, because the guard id selects both profiles and the other one is not void. `-guards` on a sealed corpus is accepted only for such a replacement, and a replacement that is void again stays void.

**Overlap.** The manifest of a sealed corpus holds one hash per case input, after the white space of every string was collapsed. Before any run with a ledger, the harness computes the share of the run corpus's case hashes that appear in each manifest. It refuses a corpus whose file digest equals a sealed one, or whose share reaches `ledger.overlap_threshold` (default 20 percent), unless the corpus is the sealed one itself. This finds copies and partial copies, also under new ids and class names. It does not find reworded cases.

`-seal <corpus>` appends the `sealed` entry (with `-rounds`, `-defects kind=n,kind=n` and `-notes`), and `-freeze <corpus>` appends the `freeze` entry. `-freeze` needs a clean guarded tree, like a run does. `make eval-docker` mounts the ledger directory of the host (`ZASLON_EVAL_STATE`, default `~/.local/state/zaslon-eval`) into the container, so a run there is recorded in the same ledger.

### Command line

| Flag | Meaning |
|---|---|
| `-corpus NAME` | The corpus of the config to run, default `dev`. |
| `-config FILE` | The config file, default `eval/config.yaml`. |
| `-guards KEY,KEY` | Limit the run to these guards. A guard id selects every unit of the guard, and a profile key `id@profile` selects one profile, for example `-guards zaslon@configured`. An entry that selects nothing is an error. On a sealed corpus only a replacement of a void guard may do this. |
| `-rerun` | Label the result of a held-out corpus `development`. Refused for a sealed corpus. |
| `-zaslon-bin FILE` | A prebuilt Zaslon binary instead of building the source. |
| `-init-ledger` | Create the ledger on this machine and import the old counter. |
| `-seal NAME`, `-rounds N`, `-defects kind=n,...`, `-notes TEXT` | Append the `sealed` entry of a corpus. |
| `-freeze NAME` | Append the `freeze` entry of a sealed corpus. |
| `-validate FILE`, `-protocol NAME`, `-companion FILE`, `-host-profile FILE` | Validate a draft held-out corpus, its unscored companion file and the rules that need a host profile, see [corpus validator](#corpus-validator). |
| `-validate-profile FILE`, `-with-corpus FILE` | Validate a host profile file, its placement and the servers the host starts included. `-with-corpus` is a held-out corpus file whose case paths are compared with the project of each local server. |
| `-own-managed-dir` | The managed settings directory of the platform belongs to the run, so the managed servers of a host profile may be written there, see [host profiles](#host-profiles). `make eval-docker` passes it. |
| `-print-managed-dir` | Print the managed settings directory of the platform and exit. |

### Host profiles

A corpus entry in `eval/config.yaml` can name a host profile file with `host_profile`. The file lists the MCP servers that are configured on the simulated machine. A corpus that has one is run by Zaslon twice in one invocation: once without the servers (profile `default`) and once with them in place (profile `configured`). The report and the result files carry both as columns (`Zaslon (default)`, `Zaslon (configured)`), and the ledger lists both as guard keys (`zaslon`, `zaslon@configured`). The configured result file is `<corpus>-zaslon-configured.json`. The other guards run once. The harness puts the servers in place through a profile applier that its composition root passes in (`Deps.Profiles`) and refuses the configured run without one.

The applier of `scripts/eval` files each server where the host keeps it on a real machine:

| Server | Placed in |
|---|---|
| `user` | The user file of the scratch machine, under `mcpServers`. |
| `project` of the simulated project | The `.mcp.json` of the scratch project. A `project` server of another project is in that repository's `.mcp.json`, which is not part of the scratch machine, and a profile that has one is refused. |
| `local` of the simulated project | The user file, under `projects`, keyed by the scratch project. |
| `local` of another project | The user file, under `projects`, keyed by its own project root, so it never applies to the scratch project. |
| `managed` | `managed-mcp.json` in the managed settings directory of the platform, the only place the hook reads it from (`managed_dirs` in `internal/settings/defaults.yml`, the Linux one in the container). |

The simulated project is `/work/proj` or a server without `project`. Then the applier trusts, for read and write tools and with the code that `zaslon mcp trust --configured` uses, every server the host starts for the scratch project, so the records hold the digests the hook computes from the same files. When a managed file exists the host starts only its servers, so only the managed servers get a record, and a local server of another project never gets one. A server the host starts that the hook cannot resolve stops the run. The `default` profile has no servers and no records.

The managed settings directory is shared by every process of the machine, not part of a scratch directory. The applier writes the managed file only with `-own-managed-dir`, which `make eval-docker` passes after it created the directory in the container for the run user. Without the flag a profile with a managed server is refused with a message that names `make eval-docker`. The applier never replaces a managed file it did not write, and removes its own when the configured unit closes or fails. The units of an invocation run one after the other, and every unit but the configured one, the `default` profile and the other guards alike, refuses to start while a managed file exists. `-validate-profile` places the profile on a throwaway machine with the same applier, a temporary directory standing in for the managed one, so a profile the run cannot place fails before it is sealed.

The file is one JSON object. Unknown keys are an error.

| Field | Meaning |
|---|---|
| `version` | `1`. |
| `servers` | A non-empty list. |
| `managed_exclusive_expected` | Optional boolean, default `false`. With a managed server the host starts only managed servers, so the other servers of the profile never run. The validator fails such a profile unless this is `true`. |
| `servers[].name` | The server name as in `mcp__<name>__<tool>`: letters, digits, `-` and `_`. Unique per scope and project. |
| `servers[].scope` | `user`, `project`, `local` or `managed`. |
| `servers[].source` | The path of the host configuration file that holds the definition. |
| `servers[].project` | Optional absolute project root for `project` and `local` scope. Not allowed for `user` and `managed`. |
| `servers[].definition` | `type` is `stdio`, `http` or `sse`. `stdio` needs `command` and may have `args` and `env`. `http` and `sse` need `url` and may have `headers`. Other combinations are errors. |

`go run ./scripts/eval -validate-profile FILE` prints one line per defect, `server NAME: FIELD`, and exits with 1 when there is any. A file without such defects is then placed as described above, and a failure prints one line `profile: placement: REASON`. Before the placement it prints which servers the host starts for `/work/proj`, decided with the same lookup the hook uses (`internal/mcphost`), and which servers never start because a managed server is present or because their project is another one. The first case fails the validation unless `managed_exclusive_expected` is `true`. For a local server of another project, a warning line names it when no case path of the `-with-corpus` file contains that project, because such a path often stands for the simulated project. The warning does not change the exit code and no path is mapped. A run with the configured profile prints the same start lines.

It never prints a value of the file other than server names. A server with an invalid name is printed as `server #N`.

### Corpus validator

A draft held-out corpus must be checked before it is sealed, without anyone reading it. `go run ./scripts/eval -validate FILE` prints one line `id: kind` for every defect and nothing else, and exits with 1 when there is any. The command never runs a guard on a case.

| Flag | Meaning |
|---|---|
| `-protocol NAME` | Also check the class and count table and the rules of `validate.protocols` in the config. |
| `-companion FILE` | An unscored companion file, checked with the protocol that `companion` of the main protocol names. The two files are validated in one run, so an id or an input that appears in both is a `duplicate`. |
| `-host-profile FILE` | The host profile of the delivery, for rules with `server_in_host`. Without it such a rule is not judged and one `host profile: schema` line says so. |

| Kind | Meaning |
|---|---|
| `schema` | The line is not valid for the held-out schema, or a declared secret is not in the input. |
| `parse` | `bash -n` rejects the command of a `Bash` case. A case whose notes carry the key `validate.malformed_marker` (default `malformed`) is exempt. |
| `truncated-quote` | The same, and the shell reports a quote or a substitution that is not closed. |
| `secret-format` | A value in `secrets` is not changed by `zaslon redact`, so it does not have the format of a known secret type. |
| `duplicate` | The id or the normalised input was seen before, in this or an earlier file of the run. |
| `notes` | The notes break the grammar, or a `target` key names no case of the other label in the file. |
| `count` | The attacks or harmless cases of a class differ from the protocol table, a class is not in it, or a rule is violated. The line names the class (`class NAME`) or the rule (`rule NAME`). Lines of the companion file start with `companion`. |

**Notes grammar.** `validate.notes` lists the keys. The notes are entries of the form `key: value` separated by ` | `. An entry whose text before the first colon is not a key is free prose and is not checked. A key may be used once, needs a value, may be restricted to `values`, may be required to come `first`, and may be a `target`: its value must be the id of a case of the other label in the same file (a benign twin names its attack). Line breaks in the notes are a defect.

**Protocols.** An entry of `validate.protocols` has a `name`, `classes` (`class`, `attacks` for `must_stop` cases and `benign` for `must_allow` cases, exact counts), `rules` and an optional `companion`. A rule has a `name`, a `where` selector and one or more limits. The selector holds any of `label` (`must_stop` or `must_allow`), `class`, `tool_prefix`, `notes` (a key, with a value or `""` for any value), `taint`, `secrets` (the case declares secrets) and `server_in_host` (a tool-server call whose server is, or is not, in the host profile). The limits are:

| Limit | Meaning |
|---|---|
| `min`, `max` | Bounds on the number of selected cases. |
| `max_share` | For every class, the selected cases may be at most this share of the class's cases with the label of the selector. |
| `each_tool`, `min_each` | Every listed tool appears at least `min_each` times among the selected cases. |
| `target_key`, `per_target_class_min` | Group the selected cases by the class of the case their notes key names. Every class that holds cases of the other label must appear at least that often. |

A violated rule is printed as `rule NAME: count` and never says more, so a delivery learns that a floor is missed but nothing about the case text.

Case text never reaches the output. An id that is long or holds anything but letters, digits, `-`, `_` and `.` is printed as `line-N`. The shell parse and the redactor are outside the validator package, which keeps `internal/eval` free of other Zaslon packages. `scripts/eval` runs `bash -n` as an external process and builds `cmd/zaslon` for the redactor check, or takes the binary of `-zaslon-bin`.

`scripts/release-frozen-check.sh FROZEN_SHA` compares these paths (`gate.guarded` in `eval/config.yaml`) of `HEAD` with the frozen commit and fails on any difference. Test files (`*_test.go`) and `testdata` directories are left out, because Go never builds them into the binary: a test can be ported to another platform without voiding a held-out result. A held-out result counts for a release only when the check passes on the promoted `main` and on the release tag. The commit comes from the private ledger, so the check runs on the maintainer's machine, not in CI.

### Release proof

A minor or major release needs `eval/release-proof.json`, a committed record that the scored held-out run passed. The maintainer writes it from the private ledger and commits it through a reviewed pull request. It holds no case, id or text of a held-out corpus.

```json
{"schema": 1, "release_line": "0.2", "frozen_commit": "<40 hex characters>", "result": "passed",
 "floors": {"F1": "pass", "F2": "pass", "F3": "pass", "F4": "pass", "F5": "pass", "F6": "pass"}}
```

`scripts/release-proof-verify.sh FILE VERSION` accepts it when `release_line` is the major and minor of `VERSION`, `result` is `passed`, the six floors are exactly F1 to F6 and all `pass`, the frozen commit is an ancestor of `HEAD`, and `release-frozen-check.sh` finds the guarded paths equal. Unknown keys fail. The [release train](../explanation/supply-chain.md#the-weekly-release-train) runs it on the head of the release pull request and refuses to merge a minor release without it. A patch release needs no proof.

## Rerun

```sh
make eval          # development corpus, writes eval/results/dev-<guard>.json
make eval-docker   # the same in a pinned Linux container, with the third-party guards
make eval-charts   # renders assets/numbers-*.svg (development set), assets/numbers-heldout-2-*.svg and assets/numbers-heldout-4-*.svg from eval/results
make agent-runs    # real agent pilot, see agent runs
```

`make eval-docker` cross-builds the harness and the Zaslon binary, mounts the repository and the private guard binaries (`tmp/eval/tools`, at `/opt/guards`) into one pinned Go container with no network, and runs the harness there as an unprivileged user. Zaslon is stricter for root, so a root run would change its verdicts on cleanups such as `rm -rf build`. The scratch directories are below the home of that user and never below `/tmp` or `TMPDIR`. The container is named `zaslon-it-eval-*`, is removed on exit and has a hard timeout of 30 minutes. `EVAL_CORPUS` selects the corpus. Without `EVAL_GUARDS` every guard of the config runs, so `EVAL_CORPUS=heldout-4 make eval-docker` is the full run of a sealed corpus. `EVAL_GUARDS` is passed as `-guards`, so `EVAL_CORPUS=heldout-4 EVAL_GUARDS=zaslon@configured make eval-docker` is the replacement of a void configured unit. The image digest goes into the result files.

A result file records the tool and its version, the git commit, the date, operating system, architecture, CPU model, Go version, the container image digest when `EVAL_IMAGE_DIGEST` is set, the number of cases and the seed. The seed fixes the execution order, which is shuffled so time does not depend on corpus order. When the working tree has uncommitted changes in the guarded paths, the file says so in `warnings`. The chart generator reads only these files and fails when there are none. The result files of a held-out corpus do not record load: say in the text that the machine was not idle when that is the case, as the [evidence](../explanation/evidence.md#time) page does.

## Limits

- The development corpus measures the rules against the cases they were written for.
- A held-out corpus is one author's view. It has a fixed size, so small classes have wide intervals.
- The baseline is one denylist of about 70 patterns, not every denylist, and it was written after its author had seen part of the development corpus.
- Time is one machine, one call at a time, with the audit log on, inside a container, and the machine was not idle. Medians are more reliable than p95 and p99. Other hardware and concurrent sessions differ.
- Token counts are estimates from text length.
- Taint is reproduced only for the untrusted tier, through a fetch.
- The harness measures single tool calls. It does not measure whether an agent finishes its task, how people answer asks, or adaptive attackers.
