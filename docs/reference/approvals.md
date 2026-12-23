# Approvals

A typed approval lowers one kind of ask to an allow for a limited time. You create it with [`zaslon allow`](cli.md#allow), or let [`zaslon learn`](cli.md#learn) suggest it. A [scoped release](#releasing-a-directory-or-a-session) lowers every ask inside one directory or one session instead.

## What an approval holds

| Field | Meaning |
|---|---|
| Scope | A rule id such as `git.force-push`, or a pack such as `git`. |
| Shape | The generalised command, see below. Never the raw command. |
| Project | A directory, or a git remote that every clone of a repository shares. |
| Expiry | Default one hour, at most 24 hours. Both limits are in `internal/approval/data/approval.yaml`. |

The file is `approvals.json` in the state directory. It holds no secret, because it holds shapes and not commands.

## What an approval never does

- It lowers an ask to an allow and nothing else. A deny stays a deny.
- It never covers the rules of the guard itself (`selfprotect.*`, `selfdisable.*`, `canary.*`, `failclosed.*`), the answers for a broken setup (`zaslon.*`) or the internal answers of the engine.
- It never applies in a session that saw untrusted content. The earlier yes of a person was not given for a call that injected text may have steered.
- It never applies to a call of a subagent. A person gives an approval to the session they talk to, and a subagent works on instructions of its own.
- It never applies to a command that is more than one plain command: wrappers, redirects, assignments, code strings, pipelines and unresolved parts have no shape.

Every use is written to the audit log: the entry has the original rule, the verdict `allow` and the approval id.

## Learned approvals

An approval can also have the kind `learned`. It is created only from a [learn suggestion](cli.md#learn), with `zaslon learn --apply ID --ui-confirmed`, and it holds the id and the evidence of the suggestion.

| Field | Meaning |
|---|---|
| Lifetime | Default 14 days, at most 30 days (`learned_expiry` in `internal/approval/data/approval.yaml`). A typed approval stops at 24 hours. The longer life is allowed because the audit log evidence backs it: the pattern ran again and again on different days. |
| Basis | The release of the binary and the version of the installed rules bundle. A learned approval counts only while both are the ones it was made under. After an update of either, it stays in the file, shows as not in force in `zaslon allow list`, and never lowers an ask. A new suggestion replaces it. This is coarser than a fingerprint of the one rule, and it errs on the side of asking again. |

A learned approval follows every rule of a typed one: it never covers a deny, a guard rule, a session that saw untrusted content or a subagent. `zaslon allow list` shows it, `zaslon allow revoke ID` removes it, and it cannot be extended. A new one for the same pattern needs a new suggestion.

## Releasing a directory or a session

A release answers "stop asking me in this place for a few hours". It lowers every ask inside one directory tree, or inside one session, to an allow, whatever the rule and whatever the command. You create it in your own terminal:

```sh
zaslon allow --dir ~/workspace/scratch --for 3h
zaslon allow --session 6f1c0c3e-0000-4000-8000-000000000000 --for 2h --subagents
```

| Field | Meaning |
|---|---|
| Scope | One directory tree (`--dir`), or one session (`--session`). Never both. |
| Expiry | Default one hour, at most 24 hours (`release.expiry` in `internal/approval/data/approval.yaml`). A release cannot be extended. Create a new one. |
| Subagents | Off by default. `--subagents` lowers the asks of subagents too. |

`zaslon allow list` shows every release with its id, `zaslon allow revoke ID` removes it, and `zaslon allow prune` removes the expired ones. The file is the same `approvals.json` as for typed approvals.

### When a directory release holds

A call is inside a directory release only when all of these are true:

- The working directory of the call is inside the tree, and so is every directory the command changes into.
- Every path the call reads or writes is inside the tree. Zaslon finds these paths with the same path facts the rules use, so a rule and a release never disagree about what a call touches.
- Each of these places is inside in both of its forms: as written, and with symbolic links resolved. A link inside the tree that leads out, and a path outside the tree that leads in, both keep the ask. The release stores the tree in both forms too, so it holds when you name the tree through a link.
- `..` is resolved before the check, so `../outside` is outside.

The strict side wins on every doubt. A path that is only known at run time (`$VAR`, a command substitution, a computed command word or redirect), a command line that does not parse, interpreter code on the command line (`python3 -c`, which can open any file), a relative path without a known working directory and a call over a limit have no known footprint. They keep the ask. Calls without any path, such as a web fetch, are inside when their working directory is.

A session release has no path check. It holds for every call of that session, whatever the paths, except the calls that may reach the guard. You pass the session id to `--session`, and the release stores a hash of it, never the id.

### What a release never lowers

- A deny stays a deny.
- The rules of the guard itself (`selfprotect.*`, `selfdisable.*`, `canary.*`, `failclosed.*`), the answers for a broken setup and the internal answers of the engine, the same as for a typed approval.
- Private keys, cloud credentials and secrets: every rule of the `secrets` pack, and the rules named in `release.never_rules` in `internal/approval/data/approval.yaml`. A test checks that the list covers every rule that carries the `credential_read` capability.
- A call that may reach the guard, whichever scope and also for a typed approval: a command that is the `zaslon` binary in any form (plain, by path, behind `env`, `sudo` or a shell string), a command word that is only known at run time, any interpreter code given on the command line, shell text that spells `zaslon`, text with a computed argument that holds `allow`, `learn`, `trust`, `config`, `taint` or `uninstall`, and any call on which a rule of the `selfprotect` or `selfdisable` packs matched, at any severity. The lists are `guard` in `internal/approval/data/approval.yaml`. A judge that reports no footprint lowers nothing.
- Any call of a session that saw untrusted content, whichever scope.
- A subagent call, unless the release has `--subagents`.

The checks of a typed approval run first. A release applies only to a call that no typed approval lowered.

### Creating a release

An agent cannot create a release. The [selfprotect pack](policy.md) denies `zaslon allow` in an agent session, through shell strings, wrappers, `env`, `sudo`, interpreter code and commands that build the flags at run time, and the command refuses when it sees an agent marker in its environment. The command shows what the release covers and asks on the terminal, and a possession factor, when one is on, comes after the yes.

An approval client, such as a permission popup, passes `--ui-confirmed` after it asked a person. The command then skips the terminal question, prints one JSON document and follows the rules of `zaslon learn --apply --ui-confirmed`: it refuses in an agent session, with a pipe or file on standard input, from a hook, and while a possession factor is on. The flag alone is not trusted: the command shows the system prompt itself, with the action in its text, and the person confirms there once. Without a prompt that can be shown it refuses with `presence_required`. See [proof of human presence](../explanation/human-presence.md). A client creates at most `release.ui_max_per_day` (default 10) releases in any 24 hours, counted from the audit log. The [CLI reference](cli.md#allow) has the document.

### Audit

Each proof of presence is a `presence` entry before the `release_create` entry, see the [CLI reference](cli.md#proof-of-human-presence).

Creating a release writes the entry `release_create`. Its `reason` says the scope and who confirmed it: `release.dir.cli`, `release.session.ui` and so on, with `ui` for an approval client and `cli` for a person at a terminal. Its `approval` is the release id, `preview` holds the expiry, and `project` or `session` names the directory or the hash of the session. A release without that entry does not exist: when the log cannot be written, the command removes the release again and fails. Each call a release lowers writes the usual `pre` entry with the original rule, the verdict `allow` and the release id as `approval`, and its `reason` is `release.dir` or `release.session`. No entry holds a command, a secret or a session id.

The entries use only fields that 0.1.x knows, because the audit log is a hash chain and an older binary encodes every line again to verify it. A new field would make `audit verify` of an older binary call the log broken after a downgrade.

The file stays readable by 0.1.x as long as it holds no release. With a release it has the format version 2, which 0.1.x refuses, see [compatibility](compatibility.md#formats-and-versions).

`zaslon explain` says when an active release would lower the ask it explains, and names the release. A session release matches only when you pass `--session`.

## Scoped grants

A grant lets the agent write a few kinds of repository files that Zaslon asks or denies about otherwise, because they steer later sessions: the config files of tools (`.husky/pre-commit`) and the instruction files of a project (`AGENTS.md`, `CLAUDE.md`). Those rules stay on for everything else. A person creates a grant with [`zaslon grant`](cli.md#grant): globs, one directory and a lifetime.

What a grant lowers is a list in the binary: the rule `persistence.config-file-write`, and `selfprotect.guard-file-write` for the instruction files only. It lowers the verdict of those rules for a write to a path the grant covers, and no other rule. A write is judged in every form of its path (as written and with links resolved), and all of them must lie below the scope, so a link out of the scope is not covered. The following stay as they are, whatever the grant says:

- every secret, credential, network and cloud rule, and every other rule of the guard: the host settings and hooks, the Zaslon configuration, state and binary, the shell start-up files and the git hooks
- a read, and every call of a session that saw untrusted content
- the grants file itself, which the guard protects like the approvals file

A grant expires after at most seven days unless it is `--forever`, which needs two confirmations on a terminal. The grants file is read as a whole: a file that does not parse, has an unknown field or holds a grant that does not match its id counts as no grants, and `zaslon doctor` warns. A grant runs only through `zaslon grant`, which refuses to run in an agent session and is denied by the guard when an agent tries it.

## Command grants

A command grant is the owner's longer-lived version of an approval, behind a switch. `grant.commands_enabled` is `false` by default and only a person sets it (`zaslon config set` refuses in an agent session and asks on the terminal). While it is off, `zaslon grant add --command` refuses, the hook never reads a command grant, and one that is already in the file does nothing.

When it is on, an ask about a shell command passes if an active command grant has the same rule, the same project directory, and a pattern equal to the shape of the call (or, for an exact grant, the same text). The call is checked in this order and any doubt leaves the ask:

- the verdict is `ask`: a deny and an allow are never touched
- no locked rule asks or denies on the call, whichever rule decided
- the rule is one that approvals and releases may lower: not `selfprotect.*`, `selfdisable.*`, `canary.*`, `failclosed.*`, `zaslon.*`, `engine.*`, `policy.*`, and not a secret or credential rule
- the session is not tainted, taint did not escalate the call, no provenance or egress rule decided it, and the call is not from a subagent
- the call is a shell command, and its working directory lies inside the project
- the call cannot reach the guard: the same footprint test as for approvals (commands that name `zaslon`, interpreter code, a command word that is only known at run time). A judge that cannot report a footprint lowers nothing
- an approval or release that already lowered the ask comes first, and the grant is then not used

The checks that run after approvals still apply to a granted call: the denied-path check, the session-secret egress check, provenance and taint release. A grant never changes a rule.

The grants file is shared with path grants. Its format number stays 1: a command grant adds the fields `kind`, `pattern` and `exact`, and a path grant has none of them, so earlier files load unchanged. A binary from before command grants refuses a file that holds one (an unknown field), which counts as no grants at all, path grants included, until the binary is updated or the file is repaired. That is the strict direction.

## Classifying a tool

A tool that `internal/app/tools.yml` does not list asks with the rule `zaslon.unknown-tool`, because the engine has no rule for its input. When you let the same tool run again and again, `zaslon learn` suggests a classification instead of an approval. It never suggests a plain allow. A classification says what kind of calls the tool makes, and from then on the guard judges its calls as a listed tool of that class, by the same rules, so a rule can still ask or deny.

The class comes from the keys of the input of each call, never from a value. The classes and their stand-ins are data in `internal/toolclass/data/toolclass.yaml`.

| Class | Input fields | Judged like |
|---|---|---|
| `cmd` | `command` or `cmd`, a non empty string | `Bash` (the value is analysed as a shell line) |
| `path` | `file_path` or `path`, a non empty string | `Write` (the stricter of the file tools) |
| `url` | `url`, a non empty string | `WebFetch` |
| `none` | no such field | `TodoWrite`, a host tool without input of its own |

Any other field must hold a flag, a number or null, with `description` as the one string that is let through. A string or nested value in another field, a target field that is empty or not a string, or fields of two classes (a tool that sends `command` and `path`) leave the call without a class. Such a call keeps asking, and the ask names the reason.

A suggestion needs the thresholds of every [learn suggestion](cli.md#learn) and holds back in four more cases. The audit entry of an ask of an unlisted tool has the shape `<tool> <class>`, with `other` for input that fits no class, and no value of the input. A tool that was called with more than one shape in the project in the window is held back (`varies`), so a tool that sends `command` only sometimes is not classified. A tool whose input fits no class is held back (`unfit`). A session that saw untrusted content is held back like for any suggestion (`tainted`), and a call of a subagent writes no shape, so it is never evidence.

You accept it as any learned suggestion: `zaslon learn --apply ID` asks on the terminal, and `--apply ID --ui-confirmed` is for an approval client that asked a person, with the same refusals, the same [proof of presence](cli.md#proof-of-human-presence) and the same limit per day. The result is an entry in `tool-classes.json` in the state directory, not an approval and not a change to `tools.yml`. The file is guard state like `approvals.json`: the agent cannot write it. `zaslon allow list` shows the classifications and `zaslon allow revoke ID` removes one. MCP tools keep their own [MCP policy](mcp.md) and are never classified.

A classification applies to a call only when the call still fits it. A call of another class, a mixed or unknown shape, a call in a session that saw untrusted content and a call of a subagent ask again with the rule `zaslon.unknown-tool`, and the reason says why. An accepted classification writes an audit entry with the event `learn_apply`, `"reason":"tool-class"`, the rule `zaslon.unknown-tool` and the shape `<tool> <class>`. The entry has no field that a 0.1.x binary does not know.

The file has the format version 1 (see [compatibility](compatibility.md)). A binary that does not know the file never reads it, so it asks for the tool as before, which is the strict side.

## Probation

Every approval is watched while it is new: a typed approval, a learned one and a release of a directory or a session. The probation lasts the first 7 days or the first 20 lowered calls, whichever ends first, and never longer than the approval lives. Both numbers are `probation.days` and `probation.calls` in the embedded `approval.yaml`. A person notices nothing while all is well.

For each call an approval lowers, the hook writes one line to `probation.jsonl` in the state directory: the approval id, the verdict and rule the policy gave the call without the approval, the shape, the project, its git remote, the host of a URL, the class of the working directory (project, home or outside), the hash of the session id, whether a subagent made the call and of which type, the kind of blast radius the rule reports, and the signals the call raised. The policy has already judged the call by then, so the watch evaluates nothing a second time. The file is separate from the audit log: the audit entry has no new field, so `audit verify` of an older binary stays intact.

Each signal compares the call to what the approval was made from. The first watched call is the baseline for the signals that compare calls.

| Signal | Raised when | Default |
|---|---|---|
| `outside_project` | A typed or learned approval lowered a call of another project than the one it was made for, through a remote scope | hard |
| `new_remote` | The git remote of the project differs from the one of the first watched call | hard |
| `earlier_untrusted` | The session saw untrusted content. A tainted session is never lowered, so this guards the rule against a change of that gate | hard |
| `other_agent` | A release lowers a call of another agent type than the first one | soft |
| `new_host` | A call goes to a URL host that no earlier watched call used | soft |
| `larger_blast` | The call has a blast radius kind that no earlier watched call had | soft |
| `tight_shape` | The shape is at least `tight_shape_percent` (default 90) of `shape.max_shape` long | soft |

The severity and the kinds of approval a signal applies to are data in `approval.yaml`. A session release spans projects on purpose, so it has no project signals.

A hard signal suspends the approval at once. The call that raised it asks, and so does every later call it would have covered. The reason of the ask names the approval and the signal. The approval stays listed as suspended until it expires or you revoke it, and it never lowers an ask again. A soft signal is only recorded.

At the end of the probation the approval counts as confirmed, or as suspended when a hard signal came. `zaslon allow list` prints the state under each approval: watching with the calls used, confirmed, or suspended with the cause.

Failures of the log never block a call and never allow more. A call that cannot be logged is lowered as the approval says and the error is reported on standard error. A hard signal suspends even when the log cannot be written, because the approvals file records the suspension too. A log larger than `probation.max_bytes` is reported and not watched. `zaslon allow prune` removes the lines of approvals that no longer exist.

A file with a suspended approval has the format version 3, which older binaries refuse, see [compatibility](compatibility.md#formats-and-versions). They then treat every approval as absent, which is the strict side. They never read `probation.jsonl`.

## Command shapes

A shape keeps the command name and the first two plain words (usually subcommands), keeps short flags, and replaces everything else with a placeholder: `<arg>`, `<path>`, `<value>` for the value of `--flag=value`, `<flag>` and `<url:host>`, which keeps only the host of a URL. `git push --force origin main` and `git push --force origin topic` have the same shape, `Bash git push --force origin <arg>`. A shape that contains secret-shaped text is not stored.

## Learn

`zaslon learn` reads the audit log. A pre entry that asked and a post entry with the same tool use id mean you let the call run. The pattern is the rule, the shape and the project. It is suggested when both thresholds in `internal/learn/data/learn.yaml` hold: a minimum number of runs and a minimum number of different days within the window. It explains each suggestion and each pattern it held back. A run after an ask is treated as your approval, which it is not when the host approves tool calls automatically. It proposes the exact rule, never the pack, and it never applies anything by itself. `--format allow-exact` prints the same suggestions as `allow_exact` rules for the user policy. The poisoning risk of this design is in the [threat model](../explanation/threat-model.md#approvals-and-learning-can-be-provoked).

## Improve

`zaslon improve` builds an anonymised report for the `rule-feedback` issue form. Shapes already hold no paths or values. The report also replaces URL hosts, script names and every word that contains your user name, your home directory name or a project name, and then runs the secret redactor over the result. Only the report is shown. You send it, or you do not.
