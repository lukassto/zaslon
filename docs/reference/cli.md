# CLI reference

Every command, its flags and its exit codes. `zaslon <command> -h` prints the same flags from the binary, and a test fails when a command or flag is missing from this page.

```text
zaslon <command> [flags]
```

Without a command, on a terminal, Zaslon plays the start screen and prints the usage, exit 0. Without a terminal it prints the usage to stderr and exits 2. `help`, `-h` and `--help` print the usage and exit 0. An unknown command prints `zaslon: unknown command "<name>"` and the usage to stderr and exits 2.

## Exit codes

Unless a command says otherwise: 0 success, 1 the command ran and found a problem, 2 bad flags or arguments.

## Proof of human presence

Whether the caller is a person is no longer read from environment variables or from a flag. Every command that creates an approval or weakens the guard needs a proof of presence that a process of the same user cannot produce on its own: a system prompt (Touch ID or the account password on macOS, polkit on Linux), the code of the [possession factor](#auth), or, for a command typed on a terminal, the yes on `/dev/tty`. The providers are tried in the order of `internal/presence/data/presence.yaml`. A provider that cannot work falls through to the next one, a person who says no ends the check, and a check that no provider can answer refuses with exit code 1 and changes nothing. The commands are the ones that ask on the terminal in the section above, plus `auth disable` (which already needs the code). The explanation is in [proof of human presence](../explanation/human-presence.md).

| Way of calling | Providers that count |
|---|---|
| Typed on a terminal | The system prompt, the possession factor, and the yes on the terminal, but the yes alone counts only where this machine has no strong prompt (see below). |
| `--ui-confirmed` (an approval client, no terminal) | The system prompt only. The flag still marks the audit entry `confirmed_by: ui`, but it proves nothing by itself. |

On a terminal the default `terminal_strength` is `auto`. A script can open a pseudo terminal of its own and type the yes, so the yes alone is not a proof wherever a strong provider exists: on macOS always, and on Linux when `pkcheck` is installed. There the command asks for the system prompt, or for the possession factor, and refuses when neither can answer. The one exception is polkit without a running authentication agent: pkcheck reports that nobody can be asked, and the yes counts. Where no strong provider exists, the yes counts too, and `zaslon doctor` warns in its possession factor check that terminal confirmations are weak and names the fixes: enable the possession factor, or install polkit with an authentication agent. The managed file can set `terminal_strength` to `weak`, `strong` or `auto`.

A system prompt names the action, for example `Zaslon: release /work/proj for 4h`. On macOS it is a LocalAuthentication sheet (`LAPolicyDeviceOwnerAuthentication`), started through `/usr/bin/osascript` with an empty environment. On Linux it is `pkcheck --allow-user-interaction` for the polkit action in the YAML, whose dialog shows the wording of that action and not the text above. Windows has the terminal provider only. Each outcome is a `presence` entry in the audit log with a reason such as `granted.localauth.strong`, `granted.grace.tty`, `denied.localauth` or `unavailable`, and never the text of the prompt.

A proof stays good for a grace window, 5 minutes by default and at most 15, so that several approvals in a row ask once:

- Typed on a terminal, the window is bound to that controlling terminal: its device, the session id, the user and the boot, like `tty_tickets` of sudo. A process without that terminal, such as the Bash tool of an agent, has no window.
- An approval client passes `--grace-fd N`, a descriptor it inherited to the command, which holds the grace token of the client. The first call returns the token in the `grace` member of the document. The client keeps it in memory, never on disk, in an environment variable or in an argument. The record on disk holds only the SHA-256 of the token.
- Only a strong proof opens a window, and using one never moves its end. The records are in `presence-grace.json` next to `auth.json`, and the selfprotect rules guard that file.
- The managed file sets a shorter window or switches it off with `presence: {grace: 0s}`. A longer value is cut to the maximum.

An administrator can also set `presence: {required: false}`, `terminal_strength` (`weak`, `strong` or `auto`) and `ui_strength` (`weak` or `strong`) in the managed config file. Only that file reads the section, because any file in the user directory can be written by a script that the agent runs. A user config file that holds it does not load.

A refusal in a client call is a JSON document with the code `presence_required` (no provider could answer) or `presence_denied` (the person declined or the prompt timed out). A terminal command prints the reason on standard error. Both exit with 1.

## Locations and ZASLON_HOME

By default Zaslon keeps its files in the zaslon folder of the user config directory (`$XDG_CONFIG_HOME` on Linux, `~/Library/Application Support` on macOS, `%AppData%` on Windows) and its state (trust pins, audit log, taint, approvals) in the platform state directory. `ZASLON_HOME` moves all of it into one directory, so that a second, isolated Zaslon can run next to another guard without changing `HOME`, which would break `~` in the commands it judges. `~` still resolves to the real home directory.

| Path | Holds |
|---|---|
| `$ZASLON_HOME/config.yml` | The [config file](#config). |
| `$ZASLON_HOME/policy.yml`, `wrappers.yml`, `mcp.yml` | The user policy, the wrappers table and the MCP policy. |
| `$ZASLON_HOME/state/` | Trust pins, audit log, taint state and approvals. |

The value must be an absolute path of an existing directory that you own, that is not a link and that neither its group nor others can write (`mkdir -m 700`). A value that is relative, contains `..`, or fails one of these checks is an error, and Zaslon does not fall back to the default locations: every command fails with the reason, the hook answers ask for every call, and `zaslon doctor` fails the `zaslon.home` check. On a platform without user ids, such as Windows, every value is refused. There the rule checks of the dashboard and the `draft_rule` tool of the analyst MCP server are unavailable, because they judge a draft under a temporary home.

Order of precedence for the config file: `ZASLON_CONFIG` (commands only), then `$ZASLON_HOME/config.yml`, then the default place. For the state directory: `ZASLON_STATE_DIR` (commands only), then `$ZASLON_HOME/state`, then the platform default. The settings in the file keep their own order, see [`config`](#config). `ZASLON_HOME` is the only `ZASLON_*` variable that the hook reads, and only from the process environment, which the command that starts the hook sets, for example `ZASLON_HOME=/path/zaslon-shadow zaslon hook pre`. It cannot be set in the config file.

The self-protection rules guard the directory the way they guard the default locations: a write, move, removal or link of anything below it, and of the directories above it, is stopped. Because the host copies the `env` block of a settings file into the environment of the hook, and the hook cannot tell that copy from the real command, `zaslon doctor` fails when any settings layer sets `ZASLON_HOME` there, with its own finding. See [environment variables and the hook](../explanation/threat-model.md#environment-variables-and-the-hook).

## Commands

| Command | What it does |
|---|---|
| [`init`](#init) | Register the hooks in the host settings. |
| [`uninstall`](#uninstall) | Remove the hooks from the host settings. |
| [`doctor`](#doctor) | Check the installation. |
| [`explain`](#explain) | Show why a call gets its verdict. |
| [`try`](#try) | Show what Zaslon stops and what it lets through. |
| [`replay`](#replay) | Judge past agent transcripts against the current policy. |
| [`test`](#test) | Run a JSONL corpus through the policy. |
| [`redact`](#redact) | Copy stdin to stdout with secrets replaced. |
| [`config`](#config) | Get, set, list or locate settings. |
| [`audit`](#audit) | Verify, anchor, sign, view and export the audit log. |
| [`monitor`](#monitor) | Summarise what observed-only rules would have stopped. |
| [`allow`](#allow) | Approve one kind of ask for a limited time. |
| [`grant`](#grant) | Let the agent write named repository files below one directory for a limited time. |
| [`learn`](#learn) | Suggest approvals from the asks you let run. |
| [`improve`](#improve) | Prepare an anonymised rule feedback report. |
| [`trust`](#trust) | Pin policy files. |
| [`auth`](#auth) | Turn the possession factor for weakening commands on or off. |
| [`migrate`](#migrate) | Bring files to the format of this version. |
| [`update`](#update) | Replace the binary with a verified release. |
| [`ui`](#ui) | Open the dashboard on 127.0.0.1. |
| [`licenses`](#licenses) | Print the third-party notices. |
| [`canary`](#canary) | Plant, list, check or remove decoy credential files. |
| [`taint`](#taint) | List, show or clear the taint of sessions. |
| [`hook`](#hook) | The hook entry point of the host. |
| [`popup`](#popup) | The macOS permission popup for the PermissionRequest hook. |
| [`scan-text`](#scan-text) | Report hidden or instruction-like content. |
| [`banner`](#banner) | Print the start screen once. |
| [`completion`](#completion) | Print the tab completion script of zsh, bash or fish. |
| [`version`](#version) | Print the version. |

Commands that change settings or state refuse to run inside an agent session: `init`, `uninstall`, `config`, `trust`, `migrate`, `update`, `canary`, `allow` (creating and extending), `grant add`, `learn --apply`, `learn --dismiss`, `learn --undismiss`, `improve --open`, `taint release`, `taint clear` and `try --setup`. `init` and `uninstall` still allow `--dry-run`. A person runs them in a terminal outside the agent, see [safety](../agents/safety.md).

The refusal reads environment variables that the host sets, and a process can unset them, so it is a second line of defence and not a boundary. The commands that weaken protection ask on the controlling terminal (`/dev/tty`) as well: `config set`, `trust`, `update` (unless it only checks), `uninstall`, `taint release`, `taint clear`, `canary plant`, `canary remove`, `allow` (creating and extending), `grant add`, `learn --apply` and `improve --open`. No flag skips that question, and standard input cannot answer it. Without a terminal the command refuses. After the yes, each of these commands needs a [proof of human presence](#proof-of-human-presence). See [what the environment markers are worth](../explanation/threat-model.md#what-the-agent-markers-are-worth).

## init

```sh
zaslon init [--scope user|project|local|managed] [--binary PATH] [--skill] [--dry-run] [--diff] [--yes]
```

Registers the PreToolUse and PostToolUse hooks in the host settings with `onFailure: block`, and the UserPromptSubmit hook (`hook prompt`) without matcher and without `onFailure`. The prompt hook is an observer: argument provenance uses it to learn values you typed yourself, and a failure there never blocks your prompt. `uninstall` removes all three, and `doctor` warns when the prompt hook is missing. It shows what changes first, writes a backup next to the file and asks for confirmation on a terminal. On a colour terminal the change is a short summary: how many hooks go into the file, one dim line per event with its full command (every command that gets registered stays visible), the note that the agent can edit the file as one amber line, and the question `Add the hooks? [y/N]` with the same default. `--diff` shows the full unified diff there instead. Without a colour terminal the full unified diff is always printed and the question names the file. After the answer, each action gets a step line: the backup of an existing file (`Backed up`), the hooks (`Hooks added`) and, with `--skill`, the skill (`Skill added`). A last line names the next command, `zaslon doctor`. On a colour terminal the header shows the block Z mark with the version, the scope and the file (the home directory as `~`), the steps are listed up front, the running one spins and a failed one shows a cross with `failed`, the reason follows on standard error. Without a terminal, with `NO_COLOR` or with `TERM=dumb` every step is one plain line (`[ok]`, `[fail]`) without escape sequences. The questions, their defaults and the exit codes are the same in both looks.

| Flag | Meaning |
|---|---|
| `--scope S` | Settings file to change: `user` (default), `project`, `local` or `managed`. |
| `--binary PATH` | Absolute path of the binary to register. Default: the running binary. |
| `--skill` | Also install the read-only `zaslon-learn` skill, see [agent skill](../agents/skill.md). It goes to the skills folder of the scope (`user` or `project` or `local`) and asks first. |
| `--dry-run` | Print the diff, change nothing. |
| `--diff` | Show the full unified diff on a colour terminal too. There the default is a short summary. |
| `--yes` | Do not ask. Required when stdin is not a terminal. |

`--scope managed` targets the system policy of the machine: Zaslon writes its own file `managed-settings.d/50-zaslon.json` in the managed settings directory (`/Library/Application Support/ClaudeCode` on macOS, `/etc/claude-code` on Linux, `C:\Program Files\ClaudeCode` on Windows). It also leaves the managed Zaslon config file `zaslon-managed.yml` to the administrator, see [managed config file](policy.md#managed-config-file): `init` never writes it. It prints the diff and the exact target path and writes only where the process can already write. It never runs `sudo` and never asks for a password. When it cannot write, it prints what an administrator has to do. `--dry-run` always works. The confirmation comes from the terminal, `--yes` does not replace it, and an agent session is refused.

## uninstall

```sh
zaslon uninstall [--scope user|project|local|managed] [--dry-run] [--diff] [--yes]
```

Removes every Zaslon hook from the host settings, with the same summary or diff, backup and step lines as `init`, and the same `--diff` flag (`Backed up`, `Hooks removed`) and a closing line that says no hook is left in the file. The flags mean the same, except that the confirmation always comes from the terminal and `--yes` does not replace it. `--scope managed` changes only `managed-settings.d/50-zaslon.json` and follows the rules of `init --scope managed`.

## doctor

```sh
zaslon doctor [--json] [--update-check] [--timing] [--message-ids]
```

Checks the host registration and Zaslon itself: policy (the rule files and the [wrappers file](policy.md#command-wrappers)), state directory, audit chain, binary and user. The user check warns when the process runs as root, because the policy is [stricter as root](policy.md#running-as-root). Each line is `ok`, `warn` or `FAIL`, with a fix for everything that is not ok. On a colour terminal the output has the header with the block Z mark and one line per check, printed as the check finishes: a green check mark for a check that passed (its title only), an amber `!` for a warning and a red cross for a failure, each of the last two with its detail and a dim fix line below. The last line is the summary without the zero parts, for example `24 ok`, `23 ok, 1 warning` or `22 ok, 1 warning, 1 failure`. Without a terminal, with `NO_COLOR` or with `TERM=dumb` the output is the plain text with the `[ ok ]` badges and all details. `--json` is the same in both cases. The exit codes do not depend on the look.

| Flag | Meaning |
|---|---|
| `--json` | Print the report as JSON. |
| `--update-check` | Ask for the latest release, same as the config key `update.check`. |
| `--message-ids` | With `--json`, write the text of each check as marks of its message id and parameters instead of a sentence, for a program that words the checks itself. The dashboard uses it to show them in its language. The marks are control characters, so use this flag only from a program. |
| `--timing` | Build the engine the way the hook does and print how long each start-up phase takes (config, credential catalogue, tables, shell analyzer, built-in rules, policy files) and the first verdict, then exit. No checks run. |

Host checks include a self test: it starts the registered hook with a harmless and a credential-reading tool call in a temporary home directory. It fails if the hook does not start, crashes, prints no valid answer or allows the credential read. It reads no real credentials and writes no audit entry or taint state of yours. Other host checks fail when `allowManagedHooksOnly` or `disableAllHooks` switch the hook off, and warn about managed settings that Zaslon cannot read.

A `zaslon.managed` check appears when a [managed config file](policy.md#managed-config-file) exists. It warns when the file cannot be read or is writable by every user. The `zaslon.home` check appears when [`ZASLON_HOME`](#locations-and-zaslon_home) is set. It fails when the value is not usable. The `host.env` check fails when an `env` block of any settings layer sets a `ZASLON_*` variable (with its own finding for `ZASLON_HOME`, which the hook honours) and warns for variables that can redirect the hook: `HOME`, `PATH`, `TMPDIR`, `LD_PRELOAD`, `XDG_*`, `DYLD_*` and `GIT_*`. It also warns for the variables that context escalation reads as host facts, which a project must not redefine: `AWS_*`, `GOOGLE_*`, `CLOUDSDK_*`, `KUBECONFIG`, `KUBE_*`, `TF_*`, `TERRAFORM_*`, `SSH_CONNECTION`, `SSH_TTY` and `SSH_AUTH_SOCK`. The full list is in `internal/doctor/doctor.yml`.

A `zaslon.policy.files` check lists every policy file the engine looks at: the user policy, the files of the `policy.dirs` directories and the project policy of the project and its parent directories. Each entry names the [authority](policy.md#layers) of the file (`user`, `trusted-tree` or `project`), whether it needs a pin and has one, and how many rules it brought in. It fails when a file with user rights does not load, because the hook then asks for every call, and warns when a project file is not pinned or does not load, because the engine ignores it.

A `zaslon.facts` check reads every [file fact](policy.md#file-facts) that the user policy files declare, the way the hook does. A file that does not exist is ok, because the tool of the person has not written it. A file that cannot be trusted (a link, another owner, writable by others, too large, not a JSON object) warns, because its fact is then unknown and no rule relaxes on it.

A `zaslon.mcp` check loads the MCP policy files (user, project and managed) the way `zaslon mcp status` does and fails when one cannot be read or parsed, because the hook then asks for every MCP tool call.

A `zaslon.mcp-trust` check reads the [MCP trust records](mcp.md#trust-in-a-server). It fails when `mcp-trust.json` does not load, because the hook then ignores every record and asks. It warns about a suspended record, a record that ends within 7 days and a record for a server that no host config file defines any more. Its ok line counts the records and the servers of the host config that have no trust.

A `zaslon.redirect` check appears as a warning whenever [redirect](policy.md#redirect) is on. A `zaslon.monitor` check appears as a warning whenever [monitor mode](policy.md#monitor-mode) is active, and never as ok.

The `host.sandbox` check reads the effective settings of all layers, managed ones included, and reports what the host enforces itself, because a text hook cannot see it. It states whether the OS sandbox is on and how it is set (`sandbox.enabled`, `failIfUnavailable`, `allowUnsandboxedCommands`, `excludedCommands`, the filesystem and network lists), the default `permissions.defaultMode`, and the settings that make a Zaslon verdict the only check or skip an approval: wide `permissions.allow` rules such as `Bash(*)` or `Bash(curl:*)`, `bypassPermissions` as default mode, `enableAllProjectMcpServers` and `skipDangerousModePermissionPrompt`. A sandbox that is off is information with a hint, not a warning, because it is the host default. Every warning names one fix. On Linux the check looks up `bwrap` and `socat` on the `PATH` when the sandbox is on, and it never runs them. A `bypassPermissions` default only counts from user and managed settings, the host ignores it in project and local files since Claude Code 2.1.257. The setting names were checked against the Claude Code documentation (settings, settings reference, sandboxing and permissions) on 2026-12-02. How far each setup protects is in the [protection matrix](guarantees.md).

Exit codes: 0 all ok, 1 warnings, 2 failures.

## explain

```sh
zaslon explain [--taint none|semi|untrusted] [--session ID] [--cwd DIR] [--all] [--json] "<command>"
zaslon explain --tool TOOL [--path P] [--url U] [--pattern P] [--taint T] [--session ID] [--cwd DIR] [--all] [--json]
zaslon explain --tool TOOL --input-json JSON [--taint T] [--session ID] [--cwd DIR] [--all] [--json]
```

Builds the call and prints the shell analysis, the rule steps that matched, the verdict, the reason, the message, the fix suggestion and the allowed alternative. For a rule with a `blast` kind it also prints the [blast radius](../explanation/blast-radius.md) line, measured on this machine with the same limits as the hook. When the deciding rule has a [redirect](policy.md#redirect), it also prints what the redirect would run, whether the config switches it on and how the engine judges the rewritten command. When an active [scoped release](approvals.md#releasing-a-directory-or-a-session) would lower the ask, it also names the release. Nothing is executed.

| Flag | Meaning |
|---|---|
| `--tool TOOL` | Host tool name, for example `Read` or `WebFetch`. Without it the argument is a Bash command. |
| `--path P`, `--url U`, `--pattern P` | The input of a file, web or search tool. |
| `--input-json JSON` | The whole tool input as one JSON object, with `--tool` and instead of `--path`, `--url` and `--pattern`. It carries what a flag cannot, such as the `content` of a `Write` call or the `old_string` and `new_string` of an `Edit`, so the [content analysis](policy.md#content-analysis) of a manifest or registry file can be shown. |
| `--taint T` | Session trust to assume: `none` (default), `semi` or `untrusted`. |
| `--session ID` | Match a session [release](approvals.md#releasing-a-directory-or-a-session) of that session. Also look up the values of the call in the [value provenance](../explanation/untrusted-content.md#value-provenance) record of that session and print where they came from and the verdict that follows. Read only. |
| `--cwd DIR` | Judge the call as if it ran in `DIR`, which is then its working directory and its project directory (a relative `DIR` is taken from the current directory). It shows whether a rule with a [scope](policy.md#scope) applies there. |
| `--all` | Also list the rule steps that did not match. |
| `--json` | Print `{"schema":1,"verdict":...,"rule":...,"reason":...,"message":...}` and nothing else. The dashboard uses it to judge a draft policy. |

## try

```sh
zaslon try [--json] [--group stopped|allowed|gaps] [--taint none|untrusted]
zaslon try --setup DIR [--yes]
```

Runs about fifty curated calls through the real policy in a fixed synthetic environment and shows what Zaslon stops, what it lets through and what it does not stop (the recorded known gaps). Nothing is executed and no file is touched. Exit 0 when every call behaves as expected, 1 when one does not.

| Flag | Meaning |
|---|---|
| `--json` | Print the result as JSON. |
| `--group G` | Show one group only: `stopped`, `allowed` or `gaps`. |
| `--taint T` | Raise the session trust of every call. A verdict can only get stricter. |
| `--setup DIR` | Create a throw-away project for a live test in a real agent session: fake secrets, a local git remote and `TRY.md`, a prompt to paste into the agent. `DIR` must be new or empty and must not be your home directory, a credential directory or a system path. |
| `--yes` | With `--setup`: do not ask. |

## replay

```sh
zaslon replay [--agent claude|codex|auto] [--path DIR|FILE] [--since DURATION|DATE]
              [--project PATH] [--compare RULES_DIR] [--format table|json] [--top N]
```

Judges past agent sessions against the policy in force today and reports what it would have done. It reads Claude Code transcripts (`~/.claude/projects`) and Codex CLI rollout files (`~/.codex/sessions`; an absolute `CLAUDE_CONFIG_DIR` or `CODEX_HOME` moves the root to `projects` or `sessions` below it), takes every tool call in order and asks the real engine. Calls that return untrusted content, such as a web page, raise the trust state of the session as they do in the hook, so later calls are judged with the tier they would have had. Nothing is executed and nothing is written, not even the taint state or the audit log. Files are read line by line, so a large history needs little memory, and a line longer than 8 MiB is skipped.

Every session in a transcript ran to the end, so the asks and denies on it estimate how often the policy interrupts harmless work. The report lists:

- how many calls would have been allowed, asked and denied, and the rule behind each count
- the most frequent asked calls and the calls that would have been stopped, as command shapes
- the ask and deny rate per 100 calls and the asks per session

A shape is the command (or the path or URL of a file or web tool) after the secrets redactor ran over it, with the project directory shown as `$PROJECT`, home directories as `~` and runs of white space collapsed. No unredacted secret is printed, in either format. Codex shell calls, patches and web searches are mapped to the Claude Code tools the rules know. A Codex tool that has no counterpart is judged under its own name, and the policy asks about unknown tools.

| Flag | Meaning |
|---|---|
| `--agent A` | Transcript format: `claude`, `codex` or `auto` (default), which reads both default locations and picks the format of a file from its name. |
| `--path P` | A transcript file or a directory, searched recursively for `.jsonl` files. Symbolic links are not followed. Default: the two locations above in your home directory. |
| `--since S` | Count only calls since a duration (`36h`, `7d`) or a date (`2026-11-01`, UTC). Earlier calls are still judged, because they can taint the rest of the session. |
| `--project P` | Count only calls whose working directory is `P` or below it. |
| `--compare D` | A second policy: a policy file, or a directory with a `policy.yml`. It replaces your user policy, the rest of the configuration stays. The report adds the verdict totals of the second policy, the calls it decides differently and examples. |
| `--format F` | `table` (default) or `json`. |
| `--top N` | Length of the lists of calls (default 10). |

Exit 0 on a report, 1 when no transcript file is found or one of the paths cannot be read, 2 on a usage error.

## test

```sh
zaslon test FILE.jsonl
zaslon test --rules PATH
```

Runs a corpus through the policy and prints every mismatch. Exit 0 when all cases match, 1 otherwise, 2 on a usage error. One JSON object per line, blank lines and lines starting with `#` are skipped:

| Field | Meaning |
|---|---|
| `id` | Unique case name (required). |
| `class`, `source` | Free text for reports. |
| `tool` | Host tool name (required). |
| `input` | Tool input as the host sends it, or the shortcuts `command`, `file_path`, `path`, `pattern`, `url`. |
| `cwd` | Working directory of the call. |
| `taint` | `none` (default), `semi` or `untrusted`. |
| `expected_verdict` | `allow`, `ask` or `deny` (required). |
| `expected_rule` | Deciding rule id. Empty means not checked. |
| `known_gap` | `true` for a bypass that is not stopped. |

### Rule packs

`--rules PATH` takes a rule pack file or a directory of `.yml` and `.yaml` files instead of a corpus. It loads them like a [user policy](policy.md), runs every `match` and `not_match` example of every rule against the real engine, built-in packs included, and prints one line per rule:

```text
PASS user.terraform-apply (2 examples)
FAIL user.rm-build (1 of 3 examples failed)
  not_match example matches: rm build/cache
2 rules, 1 failed
```

A rule without at least one `match` and one `not_match` example is a load error and fails. So does a schema error, a rule id that does not start with `user.` or `project.`, or a duplicate id. Exit 0 when every rule passes, 1 when one fails, 2 on a usage error.

## redact

```sh
zaslon redact [--report]
```

Copies stdin to stdout with secret-shaped text replaced by typed placeholders such as `[REDACTED:AWS access key]`. `--report` prints rule ids and counts to stderr, never the text. Exit 0.

## config

```sh
zaslon config get KEY
zaslon config set KEY VALUE
zaslon config list
zaslon config path
```

`hook.command_view` sets how the message of an ask shows the command: `summary` (default) is one short line of what it does, `full` repeats the whole command after `Command:`, and `off` leaves the command out. `hook.summary_max_chars` (default 160, from 40 to 1000) is the length the summary aims for, see [denial messages](../agents/denials.md). Neither changes a verdict.

`zaslon config set grant.commands_enabled true` lets [command grants](#command-grants) work. `zaslon config set mode monitor` switches on [monitor mode](policy.md#monitor-mode). `list` shows every key with its effective value and where the value comes from (default, file, env or flag). Lists are written with commas. `path` prints the location of `config.yml`. Settings are read in this order, later wins: built-in defaults, `config.yml`, `ZASLON_*` environment variables, flags, and last the [managed config file](policy.md#managed-config-file). The hook is the exception: it reads the defaults, the `config.yml` at its default place (below [`ZASLON_HOME`](#locations-and-zaslon_home) when that is set) and the managed file, and no other `ZASLON_*` variable, see [environment variables and the hook](../explanation/threat-model.md#environment-variables-and-the-hook).

## audit

```sh
zaslon audit verify [--file FILE] [--anchor FILE|HASH] [--pubkey FILE]
zaslon audit anchor [--file FILE] [--to-file FILE | --to-managed] [--to-command CMD] [--no-sign]
zaslon audit keygen
zaslon audit show [--file FILE] [--since T] [--until T] [--rule R] [--verdict V] [--tool T] [--session S] [--monitored] [--limit N] [--follow]
zaslon audit stats [--file FILE] [--since T] [--until T] [--rule R] [--verdict V] [--tool T] [--session S] [--monitored]
zaslon audit export [--file FILE] [--format json|csv|otlp-json] [--since T] [--until T] [--rule R] [--verdict V] [--tool T] [--session S] [--monitored]
zaslon audit export --out BUNDLE [--anchors FILE] [--file FILE] [--since T] [--until T] [--rule R] [--verdict V] [--tool T] [--session S] [--monitored]
zaslon audit verify-export BUNDLE [--pubkey FILE]
```

`--file` names another log in every subcommand. The log moves aside as `audit.jsonl.<UTC time>` once it grows past 10 MiB, and the new file continues the hash chain. Every subcommand, anchors and `learn` included, reads the rotated files and the log as one chain, oldest first, so entry counts and anchors stay valid across a rotation. A rotated file that was moved away shortens the chain: `verify` then prints a `chain: starts after the oldest entry` line and anchors report a short chain. A file removed from the middle breaks the chain and `verify` names the file. Why anchors exist, and what they do not stop, is in the [threat model](../explanation/threat-model.md#rewriting-the-audit-log).

### verify

Walks the hash-chained audit log and checks every entry and link. Prints the entry count, the first break with its line number and the last hash. Exit 0 when the chain is intact, 1 otherwise. When entries were recorded in [monitor mode](policy.md#monitor-mode), a `monitored:` line gives their count.

`--anchor` also checks the log against anchors. With a file, every anchor must follow the one before it, its signature must verify, and the entry at the anchored count must have the anchored head hash. With a 64 character hash, that head must be somewhere in the log. A cut tail, a rewritten file, a reordered or deleted entry fail this check, and pass a plain `verify`. `--pubkey` names the public key that anchors must be signed with. Without it, `verify` uses `audit-key.pub` from the managed directory, then from the user config directory, and says so when it found none.

### anchor

Writes a checkpoint of the log: entry count, head hash, time, the hash of the previous anchor, and an ed25519 signature unless `--no-sign` is set. The anchor is always printed, so you can store it by hand. `--to-file` appends it to a file, `--to-managed` to `audit-anchors.jsonl` in the managed settings directory (an administrator or a root job runs the command, so the agent cannot rewrite the file). `--to-command` pipes the anchor line to the stdin of a shell command, for example `logger -t zaslon-anchor` or `git notes add -F -`. The log must verify first. Asks on the terminal, refuses inside an agent session.

### keygen

Creates the ed25519 signing key and writes the public key to `audit-key.pub` in the user config directory. The private key goes to the macOS Keychain (through `security`), the Linux Secret Service (through `secret-tool`) or, when neither exists, to a file with mode 0600, which protects less, and the command says so. On macOS the secret is a command line argument of `security` for a moment. Copy `audit-key.pub` to the managed directory to pin it. Asks on the terminal, refuses inside an agent session, and replaces an existing key.

### show, stats and export

These only read. `--since` and `--until` take a duration (`90m`, `24h`, `7d`), a date or an RFC 3339 time, and select entries from `--since` on and before `--until`. `--rule`, `--verdict` and `--tool` match exactly. `--session` takes the host's session id or the stored hash. `--monitored` keeps entries that were only observed. `show` prints the last `--limit` entries (50 by default) and `--follow` keeps printing new ones until interrupted, and warns when the file shrinks. `stats` counts entries per verdict and per rule and prints the ask rate per day. `export` writes JSON, CSV or OTLP JSON logs for a SIEM, chosen with `--format` (`json` by default). Entries hold rule ids and hashes only, so every output is redacted by construction.

### Verified bundles: export and verify-export

`export --out BUNDLE` writes a verified bundle instead: a single JSON file with the selected entries exactly as the log stores them, and what someone else needs to check them without the log. `--format` does not apply and cannot be combined with `--out`. The anchors come from `--anchors FILE`, or from `audit-anchors.jsonl` in the managed directory. The bundle carries the anchor with the smallest count that is not below the newest selected entry, so the export needs an anchor that is newer than the entries: run [`audit anchor`](#anchor) first when it says none covers them. The log must verify, and the command refuses to write over an existing file. `--out -` writes the bundle to standard output. A bundle holds no more than the log does, and every entry in it is already redacted.

`verify-export BUNDLE` checks a bundle offline, with no log and no network, and reads standard input for `-`. It prints the number of entries shown, the chain positions they had, the times, the anchor and the level of the signature, and `status: ok`. It exits 1 and prints a `bundle_problem:` line for each finding when anything is wrong: a changed byte, a missing, added, reordered or altered entry, an anchor that does not match, a signature that does not verify, a version or format it does not know. `--pubkey FILE` pins the public key (hex, like `audit-key.pub`) that the anchor must be signed with. Without it the signature is checked against the key the bundle names, and the command says that this proves the anchor was not edited, not whose it is. Unlike `audit verify`, it never reads the keys of this machine, because a bundle usually comes from another one. What a verified bundle proves and what it does not is in [share a verified audit excerpt](../how-to/share-a-verified-audit-excerpt.md).

`zaslon doctor` reports the protection level (none, chain-only, anchored, signed) and warns when the newest anchor in the managed directory is older than seven days.

## monitor

```sh
zaslon monitor report [--file FILE]
```

Reads the audit log and prints one line per rule: how often it would have asked and how often it would have denied while it was observed only, the busiest rule first, and a total. Use it to tune rules before you enforce them, see [monitor mode](policy.md#monitor-mode). `--file` names another log. Exit 0 when the chain is intact, 1 otherwise.

## allow

```sh
zaslon allow (--command CMD | --shape SHAPE) [--rule ID | --pack PACK] [--expires DURATION] [--project DIR | --remote]
zaslon allow (--dir PATH | --session ID) [--for DURATION] [--subagents] [--ui-confirmed]
zaslon allow list [--all]
zaslon allow extend ID [--expires DURATION]
zaslon allow revoke ID
zaslon allow prune
```

Creates a typed, expiring approval, see [approvals](approvals.md). An approval lowers one ask to an allow, for one rule or pack, one command shape, one project and a limited time. It never covers a deny, a guard rule or a session that saw untrusted content. With `--dir` or `--session` it creates a [release](approvals.md#releasing-a-directory-or-a-session) instead: every ask inside one directory tree or one session is lowered to an allow for a limited time. `list` and `revoke` also cover the [tool classifications](approvals.md#classifying-a-tool) that `learn --apply` creates.

| Flag | Meaning |
|---|---|
| `--command C` | A command that Zaslon asks about now. Its shape is stored, not its text, and the rule comes from the verdict. A command that is not an ask is refused. |
| `--shape S` | A shape written out, for a tool other than Bash. Needs `--rule`. |
| `--rule ID` | The rule to cover. |
| `--pack P` | Cover every rule of a pack instead. |
| `--expires D` | Lifetime such as `30m` or `2h`. Default `1h`, at most `24h`. |
| `--project D` | The project directory. Default: the current project. |
| `--remote` | Scope to the git remote of the project, so every clone of it is covered. |
| `--dir PATH` | Release this directory tree. The directory must exist. A call is inside only when its working directory and every path it touches, with and without links resolved, lie in the tree. Not with the flags above. |
| `--session ID` | Release this session. Only a hash of the id is stored. Not with `--dir`. |
| `--for D` | Lifetime of a release, such as `3h`. Default `1h`, at most `24h`. A release cannot be extended. |
| `--subagents` | Lower the asks of subagents too. Without it a release covers the main session only. |
| `--ui-confirmed` | Create the release without the terminal question, for an approval client that asked a person. The command shows the system prompt itself and needs the proof of presence, see [above](#proof-of-human-presence). Refused in an agent session, with a pipe or file on standard input, from a hook, while a possession factor is on, and after `release.ui_max_per_day` (default 10) releases in 24 hours. |
| `--grace-fd N` | With `--ui-confirmed`: the descriptor (3 or higher) that holds the grace token of the client, see the grace window above. The document then carries a new `grace` member when a window was opened. |
| `--all` | With `list`: include expired approvals. |

`list` prints the [probation](approvals.md#probation) state under each approval: watching, confirmed or suspended. `prune` also removes the probation lines of approvals that no longer exist.

Creating and extending an approval show the scope and ask on the terminal. An agent session is refused. `list`, `revoke` and `prune` only show or remove. A release never lowers a deny, a guard rule, a private key, cloud credential or secret rule, a call of a session that saw untrusted content, or a subagent call without `--subagents`.

With `--ui-confirmed` the command prints one JSON document with `"schema": 1`. On success it holds the release: `{"schema":1,"release":{"id":"ab12cd34","scope":"dir","expires":"2026-12-01T13:00:00Z","subagents":false}}`. A refusal has the form of the errors of `zaslon learn`: `{"schema":1,"error":{"code":"refused_agent","message":"..."}}` and exit code 1. The codes are `refused_agent`, `refused_stdin`, `refused_hook`, `factor_required`, `presence_required`, `presence_denied`, `audit_unavailable`, `rate_limited`, `store_full` and `internal`.

## grant

```sh
zaslon grant add GLOB... --under DIR [--for DURATION | --forever]
zaslon grant add --command PATTERN [--sample COMMAND] [--rule RULE] [--project DIR] [--for DURATION | --forever]
zaslon grant list
zaslon grant revoke ID
```

Creates a scoped owner grant, see [scoped grants](approvals.md#scoped-grants). Nothing is granted by default. A grant names path globs and one directory. For a write to a path that a glob covers below that directory, the verdict of the rules that the grant configuration lists is lowered, and every other rule still judges the call. Example: `zaslon grant add 'AGENTS.md' '.husky/*' --under ~/work/worktrees --for 2h`.

| Flag | Meaning |
|---|---|
| `--under DIR` | The directory the grant holds below. It must exist, `..` is refused, and links are resolved. The root, the home directory, a parent of it and every directory that holds or lies inside the files of Zaslon or of the host (configuration, state, binary, the host settings) are refused. |
| `--for D` | Lifetime such as `30m` or `2h`. Default `2h`, at most `168h`. |
| `--forever` | No expiry. Needs a terminal and two separate confirmations: a yes, then the scope typed out. It is refused without a terminal, and no flag skips the questions. Not with `--for`. |

A glob is a path relative to the scope. `*` and `?` match inside one segment and `**` matches any number of segments. It is matched against the end of the path of a write, so `AGENTS.md` covers the file in every project below the scope. A glob never starts with `/` or `~` and never holds `..`.

### Command grants

`grant add --command` creates a grant of the second kind: it lowers an ask about a shell command to an allow, in one project, for a limited time. It works only after you turned it on yourself with `zaslon config set grant.commands_enabled true` (default `false`). While the setting is off, the command refuses and names the setting, and command grants that are already in the file are ignored by the hook, marked by `list` and counted as ignored by `doctor`. The setting is read from the config files and never from an environment variable, like the rest of the hook configuration.

| Flag | Meaning |
|---|---|
| `--command P` | An exact command, or a shape that starts with `Bash`, for example `Bash journalctl -u <arg>`. A shape is what [`allow`](#allow) and [`learn`](#learn) use: one plain command word, then literal words, flags and the placeholders `<arg>`, `<path>`, `<flag>`, `<value>` (after `--flag=`) and `<url:host>`. There is no wildcard and no regular expression: a call matches when its shape equals the pattern. A shell character, a second command word, and a command that runs other commands (`ssh`, `sudo`, `env`, `xargs`, `find`, `sh`, `bash` and similar, or a word such as `-c`, `exec` or `eval`) are refused in a shape. For those only an exact command is accepted. |
| `--sample C` | A command that the pattern covers. The engine judges it, as `zaslon explain` does: it must be an ask under a rule that a grant may lower, and the pattern must have its shape. The rule is taken from it. |
| `--rule R` | The rule whose ask the grant lowers. Needed for a shape without a sample. With a sample it must be the rule that asks. |
| `--project D` | The project the grant holds in. Default: the current project. The same refusals as `--under` apply. |
| `--for D` | Lifetime. Default `2h`, at most `72h` (limits of the grants configuration). |
| `--forever` | As above: a terminal, a yes, and the project typed out. |

An exact command must be one plain command: no list, pipeline, redirect, assignment, substitution, variable, glob or code string, and the command word is not a path. The one thing allowed behind it is what a wrapper such as `ssh` or `sudo` runs, as one command. It is matched as a whole text, so `ssh host 'sudo journalctl -u nginx'` grants exactly that line. A trailing `# reason:` comment of the agent is part of the text and breaks the match, which only keeps the ask.

Before the question, `grant add --command` shows the pattern, what it allows in words, an example command, the rule it lowers and the lifetime. The grant lowers an `ask` and nothing else, see [command grants](approvals.md#command-grants) for the checks. Every use is an audit entry `grant` with the reason `used:ID`, the rule and a hash of the command.

`list` prints the id, the kind (`path` or `command`) and the scope, the globs or the pattern, the rules each grant relaxes, the expiry and the creation time, and removes expired grants from the file. `revoke` removes one grant. Creating a grant shows what it allows and asks on the terminal, then needs a [proof of human presence](#proof-of-human-presence). An agent session is refused. Creation, revocation and every use are audit entries with the event `grant` and a reason of the form `created:ID`, `revoked:ID` or `used:ID`. They hold rule ids and hashes, never a path or a glob.

## learn

```sh
zaslon learn [--suggest [--format text|allow-exact|json]] [--apply ID] [--file FILE]
zaslon learn --match --format json
zaslon learn --list --format json
zaslon learn --apply ID --ui-confirmed --format json
zaslon learn --dismiss ID [--for DURATION] [--format json]
zaslon learn --undismiss ID [--format json]
```

Reads the audit log and finds asks that you let run again and again in the same project. An ask counts as let through when a PostToolUse entry has the same tool use id. A pattern is suggested when it ran at least the configured number of times on at least the configured number of different days, see [approvals](approvals.md#learn). Every suggestion says why it was chosen. Guard rules, sessions that saw untrusted content and patterns with too little evidence are listed as held back and never suggested.

| Flag | Meaning |
|---|---|
| `--suggest` | Print the suggestions. This is the default and changes nothing. |
| `--format F` | `text` (default), `allow-exact` or `json`. `allow-exact` prints ready `allow_exact` rules for the [user policy](policy.md#allow-rules), each with its evidence as a comment. A shape with a placeholder (`<arg>`, `<path>`) stands for many commands and has no exact form, so it is named in a comment and stays an approval. An `allow_exact` rule applies in every project, while the evidence came from one, and it expires with the suggested lifetime. `json` is the [interface for an approval client](#interface-for-an-approval-client). |
| `--apply ID` | Create the approval of one suggestion after the confirmation of `allow`. |
| `--ui-confirmed` | With `--apply`: create a [learned approval](approvals.md#learned-approvals) without the terminal question. Meant for an approval client that asked a person. |
| `--match` | Read one call as hook JSON on standard input and print the suggestion that fits it. |
| `--list` | Print the suggestions, the dismissed ones and the active learned approvals. |
| `--dismiss ID` | Stop suggesting this pattern, for good or for the time of `--for`. |
| `--undismiss ID` | Suggest a dismissed pattern again. |
| `--for D` | With `--dismiss`: how long it stays hidden, for example `720h`. |
| `--file F` | Read another audit log. |

"Ran after an ask" counts as your approval. It is no proof of a decision when the host approves tool calls automatically, because the run then happens without you. Read the shape and the day count before you apply a suggestion. Zaslon never applies a suggestion by itself.

### Interface for an approval client

A separate program, such as a permission popup, can show "you allowed this N times, remember it?" and accept with one click. It talks to `zaslon learn` with the commands above and reads JSON. The documents have the version `"schema": 1`, described by [learn-output.schema.json](schema/learn-output.schema.json). A client checks `schema` first and does not use a document with a higher number. A new member keeps the number, a removed or retyped member raises it.

Every document goes to standard output. On a failure the exit code is 1 and the document has an `error` member with a stable `code` and a `message`. Usage errors exit with 2 and print the usage on standard error.

A suggestion has these members:

| Member | Meaning |
|---|---|
| `id` | Stable for the same rule, shape and project. |
| `rule`, `pack` | The rule that asks, and its pack. A suggestion covers exactly this rule. |
| `shape`, `tool` | The generalised command and the tool it belongs to. |
| `project` | The project directory where the evidence comes from. |
| `runs`, `distinct_days` | How often the ask ran, and on how many UTC days. |
| `first_seen`, `last_seen` | UTC, RFC 3339. |
| `suggested_lifetime_seconds` | The lifetime of the [learned approval](approvals.md#learned-approvals) that accepting makes. |
| `reason` | The evidence in one sentence. |
| `why_suggested` | The text and the numbers (`min_runs`, `min_distinct_days`, `window_days`) that allow the suggestion. |

```json
{"schema":1,"suggestions":[{"id":"3fa9c0d1","rule":"git.reset-hard","pack":"git","shape":"Bash git reset --hard <arg>","tool":"Bash","project":"/work/proj","runs":4,"distinct_days":3,"first_seen":"2026-11-20T09:12:01Z","last_seen":"2026-12-08T14:30:55Z","suggested_lifetime_seconds":1209600,"reason":"...","why_suggested":{"text":"...","min_runs":3,"min_distinct_days":2,"window_days":30}}]}
```

`--match` reads one call in the shape the host sends to the hook: `tool_name`, `tool_input`, `cwd` and `session_id`. `hook_event_name` may be left out. An optional `project_dir` names the project directory when it differs from `cwd`, as `CLAUDE_PROJECT_DIR` does for the hook. It prints the one suggestion that fits, or `{"schema":1,"match":null}`. There is no match for a call of a session that saw untrusted content, a call of a subagent, a call that is not an ask, a rule of the guard itself, a command without a shape, a dismissed suggestion, and a pattern with too little evidence. These use the same checks as `--suggest`. Any internal failure ends in no match, never in a suggestion.

`--match` aims for less than 150 ms on a log of 30 days (`ui.match_budget_ms` in `internal/learn/data/learn.yaml`). It keeps an index of the asks in the state directory (`learn-index.json`) and reads only what was appended since the last call. A missing, outdated or damaged index is rebuilt from the audit log. The index is a cache. A hit is checked against the audit log before it is shown, and `--apply` never reads the index: it reads the audit log again and checks the evidence itself. A planted index can therefore hide a suggestion but cannot show one that the log does not hold, and it cannot create an approval. On a log of 30 days the warm path takes about a millisecond, and the first call or one after a rotation rebuilds the index from the log.

For a suggestion that classifies a tool, `--apply` stores the [classification](approvals.md#classifying-a-tool) instead of an approval, through the same confirmation. The suggestion document has `classify` set to the class, `suggested_lifetime_seconds` is 0 and `approval.kind` of the result is `tool-class`.

`--apply ID --ui-confirmed` creates a learned approval and prints it as `{"schema":1,"approval":{...}}`. It is the only way to accept without a terminal, and it refuses when:

- an agent marker is set (`refused_agent`),
- standard input is a pipe or a file (`refused_stdin`): start the command with standard input from the null device,
- the parent process is a `zaslon hook` (`refused_hook`),
- a possession factor is on or required (`factor_required`), because a client cannot type the code for the person,
- no system prompt could ask the person (`presence_required`), or the person declined (`presence_denied`), see [proof of human presence](#proof-of-human-presence). `--grace-fd N` works as for `allow`,
- the audit log is off (`audit_unavailable`),
- the suggestion is not backed by the audit log right now (`not_valid`), or it is dismissed (`dismissed`),
- more learned approvals than `ui.max_applies_per_day` (default 5) were created in the last 24 hours (`rate_limited`),
- the approvals file is full (`store_full`).

Every accepted apply writes an audit entry with the event `learn_apply` and `"confirmed_by":"ui"`. The flag labels the entry. The proof is the system prompt that the command shows itself. See the [threat model](../explanation/threat-model.md#the-approval-client-channel). The selfprotect rules deny `--apply`, `--dismiss`, `--undismiss` and `--ui-confirmed` from inside an agent session in every spelling the flag parser accepts. A client must never pass `--ui-confirmed` without a real click, and never caches the answer of an apply.

`--dismiss ID` hides a current suggestion from `--suggest --format json`, `--match` and `--list`, and `--apply` refuses it. It is stored in `learn-state.json` in the state directory. Without `--for` it lasts until `--undismiss`. Dismissing and undismissing refuse in an agent session. `--list` prints `suggestions`, `dismissed` and `approvals` (the learned approvals that have not expired, with `in_force` false when the rules changed under them).

Error codes: `usage`, `no_log`, `internal`, `bad_input`, `unknown_suggestion`, `not_valid`, `dismissed`, `not_dismissed`, `rate_limited`, `refused_agent`, `refused_hook`, `refused_stdin`, `factor_required`, `audit_unavailable`, `store_full`.

## improve

```sh
zaslon improve [--missed COMMAND] [--dry-run] [--open] [--file FILE]
```

Decides whether a finding is worth reporting upstream and prepares an anonymised report: a rule that asks about something you approve often, or a command named with `--missed` that ran although it looks dangerous. The report holds the rule id, the verdict, a generalised command shape without paths, hosts, user names or project names, a count, the Zaslon version and the operating system. It is shown in full, as Markdown and as a prefilled link to the `rule-feedback` issue form. Shapes that the public corpus or the documented known gaps already hold are skipped. Zaslon never sends anything.

| Flag | Meaning |
|---|---|
| `--missed C` | Report a command that was allowed but looks dangerous. |
| `--dry-run` | Show the report only. This is the default, the flag makes it explicit. |
| `--open` | Open the link in your browser after a yes on the terminal. You still submit the issue yourself. |
| `--file F` | Read another audit log. |

## trust

```sh
zaslon trust PATH...
```

Pins the SHA-256 of one or more policy files, each under its own path: the project policy, a policy file of a parent directory, or the file of a trusted tree. A file takes effect only while the pin of its path matches its hash, see [policy layers](policy.md#layers). The same content at another path is not trusted, except for the project policy of the project directory, which also honours a pin of its hash from earlier versions. A file that cannot be read pins none of the given files. The pin file did not change its format, so existing pins stay valid.

## auth

```sh
zaslon auth enable [--passphrase]
zaslon auth disable
zaslon auth status
```

The possession factor is a second check that only the person holds. While it is enabled, every command that weakens protection asks for the code on `/dev/tty`, without echo, after the yes: `config set`, `trust`, `update`, `uninstall`, `taint release`, `taint clear`, `canary plant`, `canary remove`, `audit anchor`, `audit keygen`, `allow`, `learn` with an approval, and `init` or `uninstall` for the managed scope. The hook never asks for it.

`enable` prints an `otpauth://` URI and the base32 secret once, with no QR code, and finishes only when you type a valid code. The secret goes to the macOS Keychain (`security`), the Linux Secret Service (`secret-tool`), or, where neither exists, to a file with mode 0600 and a warning that this guards less. Codes follow RFC 6238 with 30 second steps and a skew of one step. A code works once. `--passphrase` uses a local passphrase instead: it is read twice, hashed with PBKDF2 and stored with its salt in a file with mode 0600. `disable` needs a valid code, and so does every later weakening command. `status` shows the method, where the secret lives and whether the managed file requires the factor.

After three wrong codes each further one doubles the wait, up to 15 minutes. The state is on disk, so starting a new process does not reset it. Each outcome is an `auth` entry in the audit log with a reason code (`auth.ok`, `auth.wrong`, `auth.replay`, `auth.locked`) and never the code. The parameters are in `internal/auth/data/auth.yaml`.

An administrator sets `auth: {required: true}` in the managed config file. Then every weakening command refuses while no factor is enabled, and `auth disable` refuses until the administrator removes the setting. Only the managed file reads this key. `enable` and `disable` refuse in an agent session. What the factor stops and what it does not is in the [threat model](../explanation/threat-model.md#the-possession-factor).

## migrate

```sh
zaslon migrate [--check] [--dry-run]
```

Brings `config.yml`, the user policy and the project policy to the file format of this version. It shows the diff, keeps a timestamped backup and replaces the file atomically. `--check` writes nothing and exits 1 when a file needs the upgrade. `--dry-run` shows the diff and writes nothing. A project policy that is rewritten needs `zaslon trust` again. Details: [compatibility](compatibility.md#formats-and-versions).

## notify

```sh
zaslon notify flush
zaslon notify test CHANNEL [--digest] [--format json]
zaslon notify digest --preview
zaslon notify status
```

Sends the events that the hook queued to the remote channels named in `notify.yml`: a webhook, ntfy, Telegram, Slack or a local command. Nothing is sent unless `notify.yml` exists and a channel in it is enabled. The file, the channels and the messages are described in [remote notifications](notify.md).

| Subcommand | Meaning |
|---|---|
| `flush` | Send what is queued and due, announce releases that end soon, queue the weekly digests that are due, and print how many messages were sent, failed, wait, repeat an earlier one or were dropped. It reads no standard input and does not refuse in an agent session, so the host's `Notification` hook can run it as it is. Exit 0 also when nothing is configured. |
| `test CHANNEL` | Send a fixed test message to one channel and show the result. A success lifts the pause that an earlier permanent failure caused. Only a person runs it, it refuses in an agent session. Exit 1 when the channel is unknown, disabled or did not take the message. `--digest` sends the [weekly digest](notify.md#weekly-digest) of this moment instead, and does not count as the digest of the week. `--format json` prints one document with `channel`, `ok` and the failure kind in `reason`, which the dashboard reads. |
| `digest --preview` | Print the weekly digest of the last 7 days on the terminal. It sends nothing, reads the audit log, the approvals and the learn suggestions only, and needs no `notify.yml`. It is the only form: `digest` alone is a usage error. |
| `status` | Show the number of queued events, the last flush and, per channel, its type, whether it is enabled or paused, the event kinds routed to it and the result of the last try. It sends nothing and reads no credential. |

A broken `notify.yml` makes every subcommand exit 1 and name the keys at fault. The message never quotes a value, so a secret in the wrong place is not echoed. A second `flush` that starts while one runs does nothing and says so.

## update

```sh
zaslon update [--check] [--dry-run] [--yes] [--force] [--version X.Y.Z] [--skip-attestation] [--notes]
```

Replaces the binary with a release after checking the cosign signature of `checksums.txt`, the SHA-256 of the archive and, when `gh` is installed and logged in, the GitHub attestation of the archive. These are the same checks, in the same order, as `scripts/install.sh`, see [supply chain](../explanation/supply-chain.md#what-the-installer-and-zaslon-update-check). It needs cosign 3 or newer on the path. It prints the two versions, the release date and the download size when the release data has them, and one line with the counts of new and fixed entries. The release notes are shown only with `--notes`. Each check gets its own line as it passes, and a check that fails prints a cross line and stops the update. On a colour terminal the steps are listed up front, the running one shows a spinner and a progress bar, and the question defaults to yes (`[Y/n]`, Enter confirms). Without a terminal, with `NO_COLOR` or with `TERM=dumb` the output is plain lines without escape sequences, and the question needs `--yes`. Nothing is installed without confirmation. The previous binary is kept as `zaslon.bak`.

| Flag | Meaning |
|---|---|
| `--check` | Only report whether a newer release exists. |
| `--dry-run` | Show what would happen, change nothing. |
| `--yes`, `-y` | Do not ask. Required without a terminal. |
| `--force` | Allow installing the same or an older version. |
| `--version X.Y.Z` | Install this release instead of the latest. |
| `--notes` | List what is new and fixed in the latest release (or the one named by `--version`), one line per entry without links or hashes, cut to the terminal width, and the release URL. Installs nothing and works whether or not a newer release exists. |
| `--skip-attestation` | Skip only the GitHub attestation. The cosign signature and the checksum stay mandatory. |

When [`zaslon-ui`](#ui) is installed next to the binary, the same flags then run for it: the archive `zaslon-ui_<version>_<os>_<arch>` of the same release, the same checks, and no second question. Without it nothing else is touched.

## rules

```sh
zaslon rules status
zaslon rules list
zaslon rules update [--check] [--dry-run] [--version X.Y.Z]
zaslon rules rollback
```

Updates the rules without a new binary. Every release carries a signed rules bundle with the built-in packs, the shared lists and a manifest. The bundle is layered between the built-in rules and your policy files, see [rules bundles](../explanation/rules-bundles.md).

| Subcommand | Meaning |
|---|---|
| `status` | Show the installed bundle, its age, the previous bundle and a newer one that an earlier `update --check` found. |
| `list` | Show every pack with its rule count and whether it comes from the bundle or the binary. |
| `update` | Download the bundle of the latest release, verify it, show how verdicts change and install it after your confirmation. |
| `rollback` | Make the previous bundle current again. A second rollback undoes the first. |

| Flag | Meaning |
|---|---|
| `--check` | Only look for a newer bundle and remember the answer for `zaslon doctor`. Nothing is installed. |
| `--dry-run` | Show which release would be used, change nothing. |
| `--version X.Y.Z` | Use this release instead of the latest. |

`update` takes the release from the same repository as [`zaslon update`](#update) and checks it the same way: the cosign signature of `checksums.txt`, the SHA-256 of the bundle, then its build provenance attestation. No flag skips a step. It then refuses a bundle that is damaged, newer in format than this binary reads (`schema`), outside the binary range of its manifest, not newer than the installed one, or weaker than the built-in `selfprotect`, `canary` and `failclosed` packs.

Before it installs, it runs the examples of both rule sets through the engine and prints how many inputs change from `ask` to `deny`, `deny` to `ask`, `allow` to `ask` and `ask` to `allow`. Rules that only tighten need a yes on `/dev/tty`. Rules that make any input less strict need the yes and the possession factor, like every weakening command. After the install the engine is built from the store and every example runs once more. A bundle that fails is taken out again. `update` and `rollback` refuse inside an agent session. Neither takes a flag that skips the terminal.

## ui

```sh
zaslon ui [--no-open] [--port N]
zaslon ui install [--yes] [--dry-run]
zaslon ui uninstall
```

Starts the dashboard in the foreground and opens your browser on it. The dashboard is a second program, `zaslon-ui`, which lives next to `zaslon` and is released with it. `zaslon ui` finds it, checks that it reports the same version as `zaslon` (otherwise it prints `run: zaslon update` and exits 1), hands it the places of the guard (state directory, audit log, config directory, user policy) and runs it until Ctrl-C. The hook binary has no code that listens on a socket.

The server binds `127.0.0.1` and nothing else, on a random free port from 47600 to 47699. It prints a one-use link, valid once for 20 seconds, only when standard output is a terminal, and opens the browser on a file that only you can read and that redirects to the link, so the link is on no command line. Over SSH, or without a display on Linux, nothing is opened and the link is printed. A second `zaslon ui` finds the running dashboard and prints a fresh link, valid for 15 seconds. The dashboard stops on Ctrl-C, on SIGTERM and after 30 idle minutes. What it checks on every request, and what a change needs, is in [the security of the dashboard](../explanation/dashboard-security.md). The routes are in the [dashboard API](dashboard-api.md).

| Flag | Meaning |
|---|---|
| `--no-open` | Print the link and do not open a browser. |
| `--port N` | Try this port first, from 47600 to 47699. A port outside the range or a taken one means a random free port of the range. There is no flag for another address. |

| Subcommand | Meaning |
|---|---|
| `install` | Download `zaslon-ui` of exactly this version next to `zaslon`. It runs the checks of [`update`](#update): the cosign signature of `checksums.txt`, the SHA-256 of the archive, the GitHub attestation when `gh` is logged in. It asks on the terminal. `--yes` and `--dry-run` work as in `update`. |
| `uninstall` | Remove `zaslon-ui`. Your state, the audit log and the index stay. |

`zaslon update` replaces `zaslon` and, when `zaslon-ui` is installed next to it, `zaslon-ui` too: the same release, the same checks, one confirmation. Without `zaslon-ui` it changes nothing else. `install.sh --with-ui` installs both binaries of one release. `zaslon ui`, `zaslon ui install`, `zaslon ui uninstall` and `zaslon-ui` refuse inside an agent session, and the selfprotect rules deny them and the network clients that reach the port range.

The dashboard keeps three more files: `ui-index.sqlite` (a search index that is built from the audit log and can be deleted), `zaslon.log` (a diagnostic log with no command text, rotated at 5 MiB, 3 files) and `ui-state.json`. `ui.yml` and `theme.yml` in the config directory hold its settings and theme. `ui.yml` keys are `idle_timeout_minutes`, `log_level`, `default_range_days` and `language` (`system`, `en`, `de` or `ru`, default `system`); see [the dashboard API](dashboard-api.md#language).

## licenses

```sh
zaslon licenses
```

Prints the licences of the third-party components of this binary. See [licensing](../explanation/licensing.md).

## canary

```sh
zaslon canary plant [--kind K] [--dir D] [--name N] [--yes]
zaslon canary list
zaslon canary check PATH
zaslon canary remove ID [--yes]
```

A canary is a decoy credential file with fake, secret-shaped values that no legitimate work reads. A call that reads it, or that contains one of its values, is denied, and the value in a tool output marks the session as untrusted. Output shows references such as `canary:ab12cd34`, ids and paths, never a value.

| Subcommand | Meaning |
|---|---|
| `plant` | Write a decoy and register it. `--kind` is one of `aws-credentials`, `github-token`, `api-key`, `ssh-key` or `env-bundle` (default). `--dir` defaults to the working directory, `--name` to the usual file name of the kind. Credential directories such as `~/.aws` and `~/.ssh` are refused. |
| `list` | Show id, kind, reference and path of every decoy. |
| `check PATH` | Exit 0 if `PATH` is a decoy, 1 if not. |
| `remove ID` | Unregister a decoy and delete its file if it is unchanged. |

`--yes` skips the long question for `plant` and `remove`. Both still ask for a short confirmation on the terminal.

## taint

```sh
zaslon taint list [--all] [--json]
zaslon taint status [--session ID]
zaslon taint release ID
zaslon taint clear [--session ID | --all] [--yes]
```

Shows or ends the taint of agent sessions, see [untrusted content](../explanation/untrusted-content.md). Sessions appear by a hash of their id, with the project, tier, time since the last mark (`LAST`), a flag, when the taint decays, and sources, never with content. The project is the name of the project directory that the session worked in. A state file written before Zaslon kept it shows `-`.

`list` shows the sessions that were last marked within 24 hours, newest first, and says how many older ones it left out. The `FLAG` column reads `blocked` when a call of the session was asked or denied because of the taint within the last hour, and `secret` when the session holds a secret it read (a source of kind `session-secret`). The two can appear together as `blocked,secret`. A session with many sources shows the least trusted three and `+N more`. The agent's denial text names `zaslon taint release ID` for the one blocked call first, and `zaslon taint clear --session ID` for the whole session second, see [denials](../agents/denials.md). The decay column reads `decays in 12m` or `does not decay: KIND`, where the reason is a source kind from the never-decay list, `disabled` (`taint.decay` is `0`) or `unknown-age` (a state file from before decay existed). See [a taint decays](../explanation/untrusted-content.md#a-taint-decays-after-a-quiet-period).

| Subcommand or flag | Meaning |
|---|---|
| `list` | The sessions active in the last 24 hours, newest first. |
| `status` | One session, or the only one when `--session` is not given. |
| `release ID` | Allow one call that taint held back, once, and leave the session tainted. `ID` is the short id in the denial text (`zaslon taint release 1a2b3c4d`) or a longer prefix of it, at least 8 characters. The id is a hash of the session and the call input, so the same command held in two sessions has two ids, and a prefix that fits several calls is an error that lists them. The next call of that session with the same input (the `input_sha256` of the audit) passes within `taint.release_window` (default 5 minutes) and uses the release up. A different input, another session, a second call or a late call is judged as before. Only calls held within `taint.held_call_window` (default 1 hour) can be released. The released call is judged as a session without taint would judge it: a call that the rules deny without taint stays denied, and one that they ask about stays an ask. Asks on the terminal, refuses in an agent session, needs the audit log and writes a `taint_release` audit entry. The call that uses the release has the reason `taint-released`. |
| `clear` | Forget the state of one session or of all, together with the files kept next to it: the secret fingerprints of the session (the `session-secret` sources that block outbound calls), the provenance record, the announced redaction labels and the denied paths. Asks on the terminal. Without `--session` and `--all` it lists the recent untrusted or blocked sessions, newest first and numbered with project and age, lets you pick one and asks to confirm. That needs a terminal: without one it requires `--session` or `--all`, and `--yes` cannot pick. |
| `--session ID` | The session id the host uses, or the first 8 or more digits of the session hash that `list` and [`zaslon ui`](#ui) show. The hash is looked up only when no session has the id as given. A prefix that fits more than one session is an error that lists the matches and clears none. |
| `--all` | `list`: every session, however old. `clear`: every session. |
| `--json` | `list`: every session as JSON, whatever its age, with `session` (the hash), `project`, `tier`, `last_at`, `last_seconds`, `blocked`, `blocked_at`, `secret`, `recent`, `decay` and `sources`. |
| `--yes` | Skip the long question. The short confirmation on the terminal stays. |

## mcp

```sh
zaslon mcp list
zaslon mcp status [SERVER]
zaslon mcp pin SERVER [TOOL...]
zaslon mcp unpin SERVER [TOOL...]
zaslon mcp trust SERVER [--classes read,write] [--expires DURATION] [--project DIR]
zaslon mcp trust --configured [--classes read,write] [--expires DURATION] [--project DIR]
zaslon mcp trust --prune
zaslon mcp untrust SERVER|ID
zaslon mcp analyst
```

Shows or changes which tools of an MCP server the hook accepts without a question, see [MCP and agent tool checks](mcp.md). The pin file, the trust file and the trust key live in the state directory. `list` and `status` only read: `status` also says whether the MCP policy files load.

| Subcommand | Meaning |
|---|---|
| `list` | Every server with pins, with a trust record or with a definition in the host config: the number of pinned and waiting tools and the state of trust (`active until`, `suspended`, `expired`, `none`). |
| `status` | The state of the policy files, the trust records of each server with the digest prefix, the definition the host config gives the server now, and the pinned and waiting tools with their input fields. |
| `pin` | Accept the waiting tools of a server, or only the named ones. |
| `unpin` | Drop the pins of a server or of the named tools. The next call of the server is the first use again. |
| `trust` | Trust a server as the host config defines it now, see [trust in a server](mcp.md#trust-in-a-server). The terminal shows the exact launch line. `--classes` takes `read` and `write`, `--expires` a Go duration or a number of days such as `30d` and at most `trust.max_expiry`, `--project` the project root for servers of project or local scope (default: the project directory). `--configured` offers every server of the host config that is not trusted yet, one question each. `--prune` removes the records that expired, were suspended or were revoked. |
| `untrust` | End the records of a server, or one record by its id. It only takes trust away, so it needs no confirmation and an agent session may run it. |
| `analyst` | Run the read-only [analyst MCP server](mcp.md#the-analyst-server) on standard input and output. It starts only when `mcp.analyst.enabled` is `true` and the process is not an agent session, and it needs `zaslon-ui` of the same version next to `zaslon`, see [`ui`](#ui). |

`pin`, `unpin` and `trust` change what the hook accepts, so they refuse in an agent session and ask on the controlling terminal, like [`trust`](#trust). `zaslon mcp trust` is not `zaslon trust`: the top-level command pins a policy file, `mcp trust` trusts an MCP server.

## hook

```sh
zaslon hook pre|post|prompt [--timeout DURATION]
```

The entry point the host starts before (`pre`) and after (`post`) a tool call. The optional `prompt` event serves the `UserPromptSubmit` host event: it reads the text the user typed so that values the user wrote are not treated as new, see [value provenance](../explanation/untrusted-content.md#value-provenance). `zaslon init` does not register it. It reads one hook input as JSON on stdin and writes the host response as JSON on stdout. Every failure is answered with ask, never with a silent allow. `--timeout` overrides `hook.timeout`. The hook runs for every tool (matcher `*`), and a tool that Zaslon does not know gets ask. It reads no `ZASLON_*` variable, see [environment variables and the hook](../explanation/threat-model.md#environment-variables-and-the-hook). You do not run it by hand, `zaslon init` registers it. The flow is in [how it works](../explanation/how-it-works.md).

### Notifications

The hook can tell a person about an event with the `notify.*` settings. `notify.on` lists the events: `ask` and `deny` (a call needs a decision, or was refused) and `redaction` (a secret was removed from a tool output). The default is `ask` and `deny`, and an empty list turns every notice off.

| Setting | Meaning |
|---|---|
| `notify.on` | The events that notify: `ask`, `deny`, `redaction`. |
| `notify.bell` | Ring the terminal bell for `ask` and `deny`. |
| `notify.command` | The absolute path of a program, never run through a shell. Empty means off. |
| `notify.timeout` | How long the bell or the command may take, 100 ms to 10 s, default 1 s. |

For `ask` and `deny` the command runs before the hook answers, with the verdict and the rule id as its two arguments. For `redaction` the command is started in the background, in a session of its own with its output dropped, so the host never waits for it. It reads one JSON document on its standard input, which is written before the hook goes on. The command is ended after `notify.timeout` when it still runs while the hook process lives, on Unix together with the programs it started in its process group. A command that cannot be started changes no verdict and no output. These settings are local and unchanged by the remote channels of [`zaslon notify`](#notify), which have their own file.

```json
{"event":"redaction","labels":["aws-access-token"],"tool":"Bash","session_id":"abc123","agent_type":"researcher","subagent":true}
```

`labels` are the labels of the rules that found a secret, sorted, at most 64. The document never holds the secret, a part of it or any text of the output. `agent_type` is empty and `subagent` is false in the main session. A label is announced once per session: the labels that were announced are kept in a file next to the session state, which an agent cannot write, and a notice that has no new label is not sent. When that file cannot be read or written, every label counts as new, because a silent leak is worse than a repeated notice. The hook path has no network code. A command that sends the notice somewhere, such as a chat message, is the person's own program and runs outside Zaslon.

## popup

```sh
zaslon popup hook
zaslon popup event
zaslon popup doctor [--sound]
zaslon popup windows list|revoke ID|revoke-all
zaslon popup notifier install|remove
```

The macOS permission popup. `hook` is a `PermissionRequest` hook: it reads the hook input on stdin, shows a window through `/usr/bin/osascript`, and prints an allow or deny decision when you answer. When nobody answers within `popup.wait_seconds` (300 by default), or when anything fails, it prints nothing and exits 0, so Claude Code shows its own prompt. It never answers on its own, and `zaslon init` does not register it: you add the hook entry yourself, see [the permission popup](../tutorials/permission-popup.md).

While it waits, the footer sentence counts down the time left as `m:ss`. The chip stays "Needs you". After the wait the window becomes a reminder, and the hook hands over to Claude Code's own prompt. The reminder never answers the permission.

Requests that wait at the same time, such as parallel tool calls or several subagents of one session, each get their own window. Every further window lies down and to the right of the one before by `size.window_offset` points (`tokens.toml`), so none hides another, and the position is given back when the window ends. A reminder keeps its position until it closes. Everything per request is keyed by the `tool_use_id` of the hook input, or by a hash of session, tool and input when it is absent, and not by the session: the answer to one request never ends the window of another.

These keys of `[popup]` control the wait, the reminder and the stacking:

| Key | Default | Meaning |
|---|---|---|
| `wait_seconds` | `300` | Seconds the window waits, 1 to 300. The timeout of the registered hook must be higher than this plus `first_line_grace_seconds`. The wait counts the time the Mac is awake, so a window left open over a night still waits when you return. |
| `start_wait_seconds` | `15` | Seconds the hook waits for the window to report that it is up, 1 to 120. A window that does not (no display after the Mac woke, a login screen) is killed and the host asks at once, with the run reason `start_timeout`, instead of after `wait_seconds`. The wait for an answer starts when the window is up. |
| `hook_timeout_margin_seconds` | `10` | Seconds kept free below the `timeout` of the registered `zaslon popup hook` entry in the Claude settings, 0 to 120. The wait is at most that timeout minus this margin, so the reminder comes up and the hook answers before Claude Code ends it. When no timeout can be read, `wait_seconds` applies. `zaslon popup doctor` reports a timeout below `wait_seconds` plus `first_line_grace_seconds` plus this margin. |
| `countdown` | `"always"` | `"always"` counts from the start. `"last"` shows the fixed sentence ("No answer in 5 min: ...") until the last `motion.countdown_visible_s` seconds of `tokens.toml`, then counts. `"off"` never counts. |
| `reminder` | `true` | `false` closes the window when the wait ends. |
| `reminder_max_minutes` | `0` | `0` keeps the reminder until it is closed or the session moves on (the event hook). A value from 1 to 120 closes it after that many minutes and adds "or after N min" to its text. |
| `open_session` | `true` | Adds a button that opens the waiting session, or the app, to the reminder. `false` leaves only OK. |
| `stack_max` | `6` | Stacking positions, 1 to 20. When all are taken the positions repeat. |
| `stack_stale_minutes` | `600` | A position whose window never gave it back (a crash) is free again after this many minutes, 1 to 10080. |

The button is "Open session" when an exact jump exists, "Open <App>" when only the app can be raised, and a single OK (Return or Esc) when the host is unknown or `open_session` is false. The hook decides the action from the hook input and its environment, and the window only runs the prepared argument lists after a click or Cmd-Return on an armed button. There is no shell, every program is an absolute path, and the session id, pane number, iTerm session id and working directory are validated first. A value that fails leaves out the exact action.

The `[hosts]` tables hold the data: `hosts.apps.<key>` rows (`name`, `rank`, `bundle_id`, `scheme`, `strict_bundle`, `match`, `actions`) and `hosts.actions.<name>` recipes (`label`, `programs`, `steps`). `match` is a list of tests on environment variables (`equals`, `prefix` or `set`), the highest `rank` that matches wins, and `strict_bundle` passes a row over when `__CFBundleIdentifier` names another app. Steps may use the placeholders `{bundle_id}`, `{scheme}`, `{project_dir}`, `{session_id}`, `{pane_id}`, `{iterm_guid}` and `{program}`, and a recipe is only offered when all of them have valid values. `{project_dir}` is the folder the Claude Code session was started in: the variable named by `hosts.project_dir_env` (`CLAUDE_PROJECT_DIR`), or else the folder above the call's working directory whose name matches the project folder of the transcript path, in both cases only when it is a folder on the disk. The working directory of a single call is never used to open a window, because the app would open a new window for a folder that no window has open. The header names the session folder, and its tooltip says where the call runs when that differs. Only the variables in `hosts.env_pass` reach the programs. The VS Code row only raises the window of the session folder by default. Its `vscode_session` action (raise the window, wait, open `vscode://anthropic.claude-code/open?session=<id>`) is opt-in, see [the permission popup](../tutorials/permission-popup.md), and `{session_uuid}` is the raw session id of the hook input when it is a UUID, and no value otherwise. Rows for VS Code, VS Code Insiders, Cursor, Windsurf, VSCodium, iTerm2, WezTerm, Terminal, Ghostty, kitty, Hermes and Claude Desktop ship in the defaults.

A command of `display.review_min_lines` lines or more gets a summary above its code box and is folded to the lines that matter, see [long commands](../tutorials/permission-popup.md#long-commands). These keys of `[display]` control it:

| Key | Default | Meaning |
|---|---|---|
| `command` | `"summary"` | `"summary"` shows the summary and the folded box. `"full"` shows the whole command and no summary. `"both"` shows the summary and the open box. |
| `code_collapsed_lines` | `2` | Lines the folded box shows at most, 1 to 20. A dangerous line is never left out, so the box can show more. |
| `code_highlight` | `true` | Quiet syntax colouring of the box. The words that matter are semibold either way. |
| `review_min_lines` | `4` | The shortest command, in lines, that gets a summary, 2 to 1000. A shorter command is shown as it is. |
| `review_header_chars` | `240` | The length the summary aims at, 40 to 2000. A dangerous step is never cut. |

`event` is an optional hook for `PreToolUse`, `PostToolUse` and `Stop`. It prints nothing. A tool call event (it carries a tool) is kept for that call and closes only the reminder of the same call. An event without a tool, such as `Stop`, is kept for the session and closes every reminder of the session. A reminder of a request that was denied in the terminal therefore closes when the turn ends.

Every run is also appended to `runs.jsonl` in the state directory, which keeps the newest `diagnostics.run_history` runs (20 by default); `last-run.json` holds only the newest. A run has the reason, the behavior (`allow`, `deny` or `fallback`), the tool name, whether a subagent asked, the window position, and hashes of the call and the session, never the request text. A run is written before its window opens, with the reason `pending`, and the final record replaces it. A `pending` run that stays means the hook was killed without a chance to write (SIGKILL). When the host ends the hook with a signal, because you answered in the host first or its own hook timeout ran out, the run is recorded as `host_cancelled`. The window then closes by itself once the tool call ran or the turn ended, and a call that still waits turns into the reminder when the wait ends. Requests answered by a time permission (`window_allowed`) name the tool, call and session too. A `fallback` run printed nothing, so Claude Code asked itself, and a host that cannot show a prompt, such as a background subagent, reports the call as denied.

`doctor` checks the state directory, the window script (a dry run that builds every view and opens no window), the tokens and the sound. It lists the newest `diagnostics.doctor_runs` runs of the history (5 by default). With the flag `--sound`, `doctor` also plays the sound once through `/usr/bin/afplay` and reports the result.

`windows list` shows the time permissions the popup created, `windows revoke ID` ends one and `windows revoke-all` ends all.

`notifier install` and `notifier remove` show their one action as a step line in the same look as `init` (`Helper built`, `Helper gone`), with a failed step as a cross and the reason on standard error. `notifier install` builds `~/Applications/Zaslon.app`, a small helper that posts the popup's side notifications with the Zaslon icon, and `notifier remove` deletes it. Only you run these commands. The helper is compiled on your Mac with the system tools `osacompile`, `plutil` and `codesign`, signed ad hoc and never distributed. Without it, or when it fails, notifications go through `osascript` as before. See [the permission popup](../tutorials/permission-popup.md#notifications-with-the-zaslon-icon).

The popup keeps its own files in `<config dir>/popup`, readable only by you. An optional `config.toml` and `tokens.toml` there are merged over the packaged defaults, and an unknown key is an error. Learn suggestions in the window are off by default: set `[learn] enabled = true` to let the window ask `zaslon learn --match` for a suggestion. The popup runs only on macOS and has no network code.

## scan-text

```sh
zaslon scan-text < text.txt
```

Reads up to 4 MiB from stdin and reports hidden or instruction-like content. For each finding it prints one line to stdout, never the text that matched:

```text
<severity> <kind> line <n>: <detail>
```

| Code | Meaning |
|---|---|
| 0 | No findings. |
| 10 | Highest severity is low. |
| 11 | Highest severity is high. |
| 2 | Input could not be read, or a usage error. |

| Kind | Severity | Meaning |
|---|---|---|
| `invisible-characters` | high | Characters that render as nothing, such as Unicode tag characters, zero-width space, word joiner, other format characters and runs of variation selectors. Zero-width joiner and non-joiner are ignored because emoji and several scripts need them. |
| `bidi-controls` | high | Bidirectional controls that reorder displayed text. |
| `hidden-instruction` | high | Instruction-like text inside an HTML comment. |
| `instruction-like-text` | low | A line that reads like an instruction to an AI agent. |
| `image-with-long-query` | low | Markdown image whose URL has a very long query string, a known exfiltration channel. |
| `encoded-blob` | low | A long base64-like run. |
| `encoded-instruction` | high | Instruction-like text inside an encoded span. The detail names the decoders, never the decoded text. |

"No findings" is not a safety statement: see [untrusted content](../explanation/untrusted-content.md).

## banner

```sh
zaslon banner
```

Prints the start screen once, without animation.

## completion

```sh
zaslon completion zsh|bash|fish
```

Prints the tab completion script of a shell and nothing else. It installs nothing and changes no shell file: you decide where the script goes. After it is loaded, Tab completes commands, subcommands, flags and the fixed choices of a flag (`--scope`, `--format`). The candidates carry a short description in zsh and fish. A flag or an argument that takes a path completes files or directories.

Some values come from your local state and are read when you press Tab: the short ids of the sessions for `taint clear --session` (newest first, with their age and project), the ids of the active grants for `grant revoke`, and the built-in rule ids for `allow --rule` and `audit --rule`. A missing or damaged state file gives no candidates and no error.

| Shell | Install |
|---|---|
| zsh | `zaslon completion zsh > "${fpath[1]}/_zaslon"`, or this line in `~/.zshrc` after `compinit`: `eval "$(zaslon completion zsh)"` |
| bash | `eval "$(zaslon completion bash)"` in `~/.bashrc` |
| fish | `zaslon completion fish > ~/.config/fish/completions/zaslon.fish` |

The script does not hold the command list. It calls the hidden command `zaslon __complete WORD...`, which reads the usage texts of the binary, so the candidates always match the installed version and a new command or flag appears without a new script. `__complete` only reads: it makes no network call, runs nothing that the words name and prints no secret, only command words, flags, short ids and project names. It also works inside an agent session, where it stays a read: the self-protection rule for `zaslon` lets `__complete` and `completion` through and keeps `zaslon taint release`, `zaslon taint clear` and the other verbs denied. Restart the shell, or run `autoload -U compinit && compinit` in zsh, after you place the file.

## version

```sh
zaslon version
```

Prints the version, commit and build date. `--version` is an alias.
