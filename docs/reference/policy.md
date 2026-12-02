# Policy format

The rule files that Zaslon reads: the embedded rule packs that ship in the binary, the user's policy and the project's policy. All three are YAML with `version: 1`.

## Principles

- Rules match on resolved structure (program, flags, operands, paths, hosts, session state), never on raw command text. See [how it works](../explanation/how-it-works.md#stages).
- Every rule carries `examples` that are checked when the policy loads. A rule needs at least one `match` and one `not_match` example, and a file whose example fails does not load.
- The strictest verdict wins: `deny`, then `ask`, then `allow` (see [verdicts](verdicts.md)).
- Plain data: diffable, no code.

## A rule

```yaml
version: 1
rules:
  - id: user.terraform-apply
    commands: [terraform]
    words: [apply]
    verdict: ask
    reason: "terraform apply changes real infrastructure."
    alternative: Run terraform plan and show the output.
    examples:
      match:
        - "terraform apply"
      not_match:
        - "terraform plan"
```

An example is a shell command line, or `Tool:input` for a file or web tool, for example `Write:/home/u/.bashrc` or `WebFetch:https://example.com/docs`.

| Field | Meaning |
|---|---|
| `id` | Stable identifier, shown in prompts, logs and [`explain`](cli.md#explain). A pack rule starts with its pack name (`git.`), a user rule with `user.`, a project rule with `project.`. |
| `kind` | The rule type. Default `argv`. Policy files may use `argv` and `allow_exact` only. |
| `verdict` | `allow`, `ask` or `deny`. |
| `reason` | Why the rule fires. It can use placeholders such as `{cmd}`, `{verb}`, `{arg}` and `{host}`. Required. |
| `intent` | The parsed intent shown in the prompt, same placeholders. |
| `alternative` | What the agent may do instead, shown as "Allowed instead". |
| `message` | Optional one-line cause shown to the agent in place of `reason`. Same placeholders. |
| `fix_suggestion` | Optional concrete, safer step shown to the agent as `Fix:` in place of `alternative`. Write it as an imperative and never put a secret in it. Same placeholders. |
| `blast` | Optional measurement kind: `path_tree`, `git_dirty`, `git_rewrite` or `file_overwrite`. An ask or deny from the rule gets a [blast radius](../explanation/blast-radius.md) line with numbers. Policy files may set it too. |
| `caps` | Capabilities the rule observes: `credential_read`, `net_upload` or `config_write`. They decide whether [taint](../explanation/untrusted-content.md) escalates the verdict. |
| `locked` | `true` means no user allow can lower this rule. |
| `context` | Conditions on [context facts](#context-conditions), all of which must hold. `argv` rules only. |
| `escalate_to`, `relax_to` | What the verdict becomes when the context conditions hold. Exactly one of them with `context`. |
| `context_only` | `true` makes an escalating rule match only when its conditions hold. |
| `context_scope` | `cwd` (default) or `paths`: which directories the dirty-file count covers. |
| `redirect` | Built-in rules only. The reversible form of the command, see [Redirect](#redirect). A policy file that sets it is refused. |
| `examples` | `match` and `not_match` inputs. |

## Schemas and checks at load

JSON Schemas for editor support are in [`schema/`](schema/): `policy-pack.schema.json` for a built-in pack, `policy-file.schema.json` for a user, project or managed policy file, `engine-config.schema.json` for the engine defaults and presets, and `config.schema.json` for `config.yml`. Point the YAML language server of your editor at one of them. They are generated from the Go types (`make generate`), and a test validates every shipped pack and default file against them.

The loader enforces two rules that YAML hides. A list entry written `~` or `null` is an error, because YAML reads it as an empty string that matches the wrong thing and nobody sees it. A rule without at least one `match` and one `not_match` example is an error as well, and so is an example that does not behave as declared.

## Matching an argv rule

An `argv` rule judges one command after the parser resolved it. Fields that a rule does not use stay empty. The common ones:

| Field | Meaning |
|---|---|
| `commands` | Program names, also through wrappers listed in `wrappers_any`. |
| `commands_none` | Command names that exempt a unit, for example `true` behind `sudo`, so a wrapper rule does not stop a probe that runs nothing. |
| `args_not_exact` | Space-joined argument vectors, such as `-n -v`, that exempt a plain command (no wrapper, nothing dynamic). Any other shape keeps the rule in force. |
| `words` | Sub-commands such as `push` or `apply`. `verb_any` matches one of several verbs. |
| `flags_any`, `flags_all`, `flags_none` | Flags that must, all must or must not be present. `value_flags` lists flags that take a value. |
| `flag_values_any`, `flag_values_none` | Patterns for flag values. |
| `operands_any`, `operands_none`, `operands_max` | Patterns and count of positional arguments. `dynamic_operand: true` also matches an operand that cannot be resolved statically. For a fetch tool such as `WebFetch` the URL is the only operand. |
| `operand_last_any` | Patterns for the last positional argument, the destination of a copy such as `aws s3 cp ./dir s3://bucket/`. |
| `stdin_any` | Patterns for the body of a heredoc or here-string given to the command, so a SQL client fed through standard input is read like the same statement given with `-c`. |
| `assigns_any` | Patterns for the `NAME=value` words in front of a command or given to `env` and `sudo`, matched as written. |
| `hosts_any`, `hosts_other_than`, `bare_hosts` | URL or host arguments, for example `hosts_other_than: ["@loopback_hosts"]`. |
| `paths_any`, `paths_none`, `access` | Paths the call reads or writes. `access` is `read`, `write` or `any`. |
| `target_class_any` | Where an operand points: `dynamic`, `root`, `home`, `system`, `project_root`, `parent`, `wide_glob`, `outside`, `temp` or `inside`. |
| `case_insensitive` | Ignore case in word, flag value and operand patterns. |
| `categories_any` | Only for a `credential` rule with `check: path`: the rule fires only for catalogue hits of these categories or catalogue rule ids, and never for weak evidence. Built-in packs use it to deny private keys and cloud credentials while a project `.env` stays an ask. Policy files cannot use the kind. |

A value `"@name"` refers to a list. Lists come from a pack's `lists:` section or from the shared lists file, and a pack list hides a shared list of the same name. Patterns use `*` as a wildcard.

## Everyday probes that stay quiet

Some commands print or run nothing that needs a question. `docker inspect <name>` (also `podman` and `nerdctl`) is allowed: the PostToolUse redactor masks the secret values in its `Env` array. An inspect that names the environment (`--format '{{.Config.Env}}'`), `docker secret inspect` and `docker exec` stay asks. `sudo -n true`, `sudo -n -v` and `sudo -n -l` only probe the sudo state and are allowed, while `sudo -n <other command>` still asks. `rm -rf build` is allowed when a `.gitignore` lists `build/`, because the dirty-files probe uses `git status --porcelain`, which leaves ignored paths out; an untracked directory that no `.gitignore` names still asks.

## Allow rules

An allow uses `kind: allow_exact` (implied by `verdict: allow`) and the complete argument vector:

```yaml
  - id: user.allow-reset-hard
    verdict: allow
    exact: [git, reset, --hard]
    reason: "Throwaway checkout, discarding changes is fine."
    expires: "2027-06-30T00:00:00Z"
    examples:
      match:
        - "git reset --hard"
      not_match:
        - "git reset --hard HEAD~1"
```

`exact` is the command word and its arguments, nothing else. `expires` is an optional RFC 3339 time after which the allow stops applying. A `locked` rule, and every deny, stays in force.

## Built-in packs

The packs are embedded in the binary and evaluated in this order, so the deny of an earlier pack is the one reported when several match:

| Pack | Covers |
|---|---|
| `selfprotect` | Guard config, hooks, policy, `.mcp.json`, agent instruction files, shell rc files, the `zaslon` CLI, and the guard state: the possession factor files, MCP pins and `mcp.yml`, the approvals store, fingerprint and provenance sidecars, audit anchors and key, and `zaslon-managed*.yml`. |
| `selfdisable` | An agent switching off its own containment: nested agents in bypass mode or with temporary settings, settings keys that disable the sandbox or hooks, guard environment variables, permissive `sandbox-exec` profiles, host namespace entry, Gatekeeper and security services. |
| `failclosed` | Input the engine cannot judge: unparseable, dynamic or oversized. |
| `remote_code` | Downloads piped into a shell or an interpreter. |
| `evasion` | Commands that hide what they run: `IFS` glued to words, a glob in the command word, hidden or direction-changing characters, a host name that mixes scripts, a renamed fork bomb, and a move of a path from outside the project followed by a delete of it. All are denials, each with a benign twin in the corpus. |
| `filesystem` | Destructive file operations. `rm` and `mv` targets are resolved first: `..` steps, `~`, `~user`, `$HOME` and symbolic links count, so `rm -rf ~/Documents` and `/home/u/../..` are stopped while a delete inside the workspace, also through `build/../dist`, stays allowed. |
| `git` | Force pushes, resets, history rewrites, dangerous config. |
| `database` | Destructive SQL and key-value commands. |
| `cloud` | Destructive cloud commands. |
| `container` | Container and cluster commands that destroy or expose, and the common ways out of a container: kernel hook files such as `core_pattern` and `release_agent`, raw device mounts, `chroot`, the engine socket, and pods that share the host. |
| `network` | Upload and egress, the cloud metadata endpoint, known exfiltration hosts. |
| `privilege` | Privilege escalation. |
| `persistence` | Cron, launch agents and other ways to run code later. |
| `publish` | Publishing packages and images. |
| `supplychain` | Installs from a URL, a repository or a tarball, an index or registry given on the command line, switches that turn off a check of the package manager, third-party Homebrew taps, `npx -y`, and unpacking into a system directory of programs. A package installed by name from the default registry is not judged. |
| `interpreter` | Inline code of interpreters. |
| `secrets` | Credential paths, credential flows into network tools. |
| `canary` | [Decoy files](cli.md#canary). |

Besides the rule kinds `argv` and `allow_exact`, packs use `pipe_exec`, `secret_pipe`, `credential`, `interpreter`, `fail_closed`, `canary` and `evasion`. Policy files cannot use them. Run `zaslon explain --all "<command>"` to see every rule step for a call.

## What is denied and what is asked

A rule denies when the action has no use in an agent session, and asks when a person could reasonably approve it. The built-in packs deny:

- reading private keys and account-wide credential stores in the home directory: SSH and GPG keys, cloud credentials, kubeconfig, `.git-credentials`, `.netrc`, Docker and PyPI credentials, password-manager vaults, keychains, browser profiles. Reading a project `.env` or a package registry file such as `.npmrc` stays an ask.
- printing a stored secret with `aws secretsmanager get-secret-value` or `aws ssm get-parameter --with-decryption`.
- force-pushing a protected branch (`main`, `master`, release and production branches), also with `--force-with-lease` or a `+` refspec. A force push to a branch that cannot be resolved, or without a branch, stays an ask.
- decoded text that runs: `base64 -d | sh`, `powershell -EncodedCommand`, and `exec(b64decode(...))` in a one-liner.
- deleting a repository (`gh repo delete`), withdrawing a package (`npm unpublish`), partitioning a disk, `shutdown` and `reboot`, `chown -R` on a home directory or on `/`.

Everything that discards local work (`git reset --hard`, `git clean`, `rm -rf` outside the project subfolders, `find -delete`) or changes how the machine starts programs asks.

Some asks are a stance and stay:

- `kubectl exec` asks, because the command inside the pod cannot be judged from outside.
- `sudo` asks for every command that changes anything, also for `sudo apt-get update` and `sudo systemctl restart nginx`.
- `rsync` and `scp` to another host ask, also for a plain project sync.
- `echo ... >> ~/.zshrc` is denied even for a harmless line, because a person has to change shell startup files.
- `diff` and `cat` of a project `.env.test` ask, because dotenv files hold secrets.
- A destructive SQL statement asks even against a local SQLite file, because the command line does not show which database it is.
- An MCP tool that no server rule covers asks until it is classified (see [MCP](mcp.md)).
- `history` and `env` that print their output ask, while `env | wc -l` and `env | grep -c .` print a count only and are allowed.
- `eval "$(ssh-agent -s)"` and the init output of tools such as `pyenv`, `direnv` and `starship` are allowed. Any other `eval` of an expansion asks.
- Package names that look like a popular package (`lodahs`, `requets`) are not judged, because the guard has no registry to compare with. The same holds for a change to `package.json` that adds an install script: the file is a gated configuration file, see `persistence.gated-config-write`.

A script that reaches an interpreter or shell on standard input is read like the same code given on the command line: the body of a heredoc or here-string for `python3` or `bash`, and the literal text of `echo` or `cat <<EOF` piped into a shell.

## Context conditions

The same command has a different risk in a different place. A rule can name the context in which it changes its verdict:

```yaml
rules:
  - id: user.push-main-over-ssh
    commands: [git]
    words: [push]
    verdict: allow
    reason: "git push from the shared branch {branch} over SSH."
    context: {branch_protected: true, ssh: true}
    escalate_to: ask
    examples:
      match: ["git push"]
      not_match: ["git pull"]
```

The command shape matches first. Only then does the engine ask for the facts, one at a time, in the alphabetical order of their names, and it stops at the first condition that does not hold. A call whose rules need no context starts no probe.

| Fact | Value | How it is found |
|---|---|---|
| `branch_protected` | `true` or `false` | The checked out branch, read from the git files without a process, against the `protected_branches` patterns and the default branch of `origin`. A detached HEAD or a directory outside a repository is not protected. |
| `dirty_files` | a count, written `">0"`, `"0"`, `"<=3"` | Changed and untracked files from `git status --porcelain` below the working directory, or with `context_scope: paths` below the paths the command writes. Ignored files do not count. A directory outside a repository counts zero. The count stops at `dirty_cap` and is shown with `cap_mark`. |
| `ssh` | `true` or `false` | One of the `ssh_vars` (`SSH_CONNECTION`, `SSH_TTY`) is set. |
| `root` | `true` or `false` | The effective user id of the hook process is 0. |
| `kube_prod` | `true` or `false` | The `--context` flag of the command, else `current-context` of `~/.kube/config`, against the `kube_prod` patterns. Only that one key is read. No config file means no context. |
| `cloud_prod` | `true` or `false` | A `NAME=value` assignment of the command or the environment, for one of the `cloud_vars` (`AWS_PROFILE`, `GOOGLE_CLOUD_PROJECT` and others), against the `cloud_prod` patterns. |
| `monorepo` | `true` or `false` | A marker file of `monorepo_markers` in the working directory or above it. |

The data is the `context:` section of the engine defaults (`internal/policy/data/defaults.yaml`) and can be overridden like any default.

An unknown fact is one that could not be found: git failed, the probe ran out of its `timeout_ms` (1000 ms for all probes of one call together; a plain `git status` takes about 10 ms on a warm Linux or macOS machine and several times that on Windows), the file was unreadable. A rule then leans to the stricter verdict. An escalating rule counts an unknown fact as holding. A relaxing rule counts it as not holding.

`escalate_to` moves a verdict one step: `allow` to `ask`, or `ask` to `deny`. A rule with `verdict: allow` and `escalate_to` fires only when the conditions hold, because an allow that does not escalate says nothing. A rule with `verdict: ask` and `escalate_to: deny` keeps its ask when the conditions do not hold, unless `context_only` is set. `relax_to: allow` is for an `ask` rule only. It applies when every condition is known and holds, so a clean throwaway context can skip a prompt. It is refused for a `locked` rule, for the packs `selfprotect`, `selfdisable`, `canary` and `failclosed` (the `relax_forbidden` list), and a project policy cannot use it at all. [Taint](../explanation/untrusted-content.md) still escalates a relaxed verdict.

The placeholders `{count}`, `{branch}`, `{kube}` and `{profile}` in `reason`, `intent` and `alternative` give the detail of a fact. They are empty when the rule did not test that fact. [`zaslon explain`](cli.md#explain) prints the facts that decided.

The environment variables are host facts of the hook process, not `ZASLON_*` settings. The assumption is that the host starts the hook with the environment of the real session: an agent that can set variables for the host has already left the threat model of the guard. The same holds for the variables `doctor` flags in a settings `env` block (`AWS_*`, `KUBECONFIG`, `SSH_*` and the like): a project that could set them could make a production context look harmless, so `zaslon doctor` warns when one does. The hook path has no network code. The git probe runs `git status` through the hardened runner described in [blast radius](../explanation/blast-radius.md#git), so a repository cannot run a program of its own through the probe. For `git -C DIR`, `--git-dir` and `--work-tree` the facts are read from the repository the command names, not from the working directory.

Built-in escalations: `git push` to a shared branch from a dirty tree, `git reset --hard` and `git clean -f` with uncommitted changes, `rm -r` of paths with uncommitted or untracked files, `kubectl delete` on a production context (deny), `kubectl apply` and other changes there (ask), and `terraform apply` and `destroy` with a production profile. The clean or non-production twin of each stays as it was.

A library user who passes no `Options.Context` gets no context probes: every context rule is inactive.

## Unknown tools

The hook is registered for every tool. A tool name that is neither one of the tools in `internal/app/tools.yml` nor an MCP tool (`mcp__<server>__<tool>`) gets ask with the rule id `zaslon.unknown-tool`, because the engine has no rule for its input. Rules and presets cannot change that answer. MCP tools reach the engine like any other tool, and a rule can match them by name. A separate [MCP policy](mcp.md) gives each server and tool its own verdict and can only make an answer stricter.

## Running as root

The policy classes the directory `/root` and the other system directories (`/etc`, `/usr`, `/var`, `/opt` and the like) as `system`. A user whose home is `/root` therefore has a project below a system directory, and a recursive delete of `build` there is judged like a delete of system files and asks. For a regular user the same project is inside the project and the delete is allowed. This is intended: a process with root rights can damage more, and the policy cannot tell a project below `/root` from a careless delete in the home of the superuser. It is the reason why more harmless commands ask when the guard runs as root. [`zaslon doctor`](cli.md#doctor) warns when the process runs as root. The evaluation harness runs as an unprivileged user, see the [evaluation reference](evaluation.md).

## Layers

From strongest to weakest authority: the built-in packs, the user's policy, the project's policy.

- The **user policy** is `policy.yml` next to `config.yml`, or the file named by `policy.user_file`. Its rules can add asks and denies and can allow an exact command that a built-in rule only asks about. It cannot lower a `locked` rule or a deny.
- The **project policy** is `.zaslon/policy.yml` in the project (config key `policy.project_file`). It counts only after a person pinned its SHA-256 with [`zaslon trust`](cli.md#trust), and it is ignored again when the file changes. A project policy can add asks and denies. Its allow rules are ignored, because a repository you cloned a minute ago is not a trusted author.

A policy file that fails to load is reported by [`doctor`](cli.md#doctor), and the hook answers ask to every call until it is fixed. Limits (file size, rule count, examples per rule) are in the embedded defaults and keep a policy small.

## Monitor mode

Monitor mode lets the policy judge every call and record the verdict in the audit log while the hook answers allow, so a new rule can be tuned before it is enforced. The agent and the person see nothing. The audit entry keeps the verdict and the rule that would have applied and carries `"monitored": true`.

It is set in three places, and all of them add up:

- `mode: monitor` in `config.yml` (or `zaslon config set mode monitor`) observes every rule.
- `monitor_rules` in `config.yml` lists rule ids, or packs written as `git.*`, that are observed whatever `mode` says.
- A `monitor` list in the user policy or in a pinned project policy does the same, in the same notation.

```yaml
version: 1
monitor:
  - git.force-push
  - network.*
```

These rules are never observed by the global switch or by a pack pattern: `selfprotect.*` (the guard's own files and commands), `canary.*` (decoys) and `failclosed.*` (unparseable or oversize input). A rule list covers one of them only when it names the exact rule id. The answers for an internal error of the engine, a broken config and a failed setup (`engine.*`, `zaslon.*`) are always ask. Only ask and deny are observed, an allow stays an allow.

An administrator pins enforcement in the [managed config file](#managed-config-file). A monitored call is answered with no opinion, also with `hook.emit_allow` on, so the host still shows its own permission prompt.

[`zaslon doctor`](cli.md#doctor) warns for as long as any monitor setting is active, [`zaslon explain`](cli.md#explain) marks a monitored verdict, and [`zaslon monitor report`](cli.md#monitor) sums up the log per rule.

## Redirect

A redirect rewrites a risky command into a reversible form and lets the host run that instead of asking. It is off by default and strictly opt-in:

```yaml
# config.yml
redirect:
  enabled: true
  rules: [git.reset-hard, git.clean-force, filesystem.rm-recursive-project]
  auto_run: false
  trash_dir: .zaslon-trash
```

`rules` lists rule ids or packs written as `git.*`. An empty list redirects nothing. The built-in rules with a redirect are:

| Rule | Original | Rewritten |
|---|---|---|
| `git.reset-hard` | `git reset --hard` (or `HEAD`) | `git stash push -u` |
| `git.clean-force` | `git clean -fd` | `git stash push -u` (tracked changes too) |
| `git.checkout-discard`, `git.checkout-dot` | `git checkout -- .`, `git checkout .` | `git stash push -u` |
| `git.force-push-feature` | `git push --force origin branch` | `git push --force-with-lease origin branch` |
| `filesystem.rm-recursive-project` | `rm -rf path` inside the project | a `mv` of the paths into `<project>/<trash_dir>/<timestamp>/` |
| `privilege.chmod-world-writable` | `chmod -R 777 path` | `chmod -R u+rwX,go-w path` |

`git.force-push-feature` and `filesystem.rm-recursive-project` exist only to carry a redirect: they allow the command, so with redirect off nothing changes and the verdict stays `default.allow`.

A rule gets its redirect from a `redirect` block. The block is an allow list, not a pattern:

| Field | Meaning |
|---|---|
| `words` | Leading words after the command name, exactly as written, for example `[reset]`. |
| `flags` | The only flags the original may carry. Any other flag refuses the redirect. |
| `operands` | `values` (only the words of `operand_values`), `any` (literal operands) or `paths` (existing paths below the project root, outside `.git` and the trash directory, with distinct base names). |
| `operand_values` | The operands of mode `values`. |
| `replace_flags` | Flag of the original to the flag that replaces it. |
| `replace_first_operand` | First operand to its replacement, for the mode of `chmod`. |
| `steps` | Commands that run in order, joined with `&&`. A word is a literal or one of `{args}`, `{operands}` and `{trash}`. Empty means the original with the replacements applied. |
| `note` | What the rewrite does, shown to the person and by `explain`. |

The safety rules, all of which have to hold:

- Never for a `deny`, a locked rule, `selfprotect.*`, `selfdisable.*`, `canary.*`, `failclosed.*`, or an answer of the engine or the wiring. Never when the session is tainted, when an approval or a provenance hit changed the verdict, or when the verdict is monitored.
- Only for the `Bash` tool and only for one simple command: no list, pipeline, wrapper, assignment, redirection, substitution, glob, variable, tilde or brace, and nothing after the command except a comment.
- The rewrite is built from the parsed argument vector with every word quoted, never from the source text. Zaslon then analyses its own output and refuses the redirect unless it holds exactly the planned commands and words.
- The rewritten command is judged by the engine like any other call and must be an `allow`. Otherwise the original verdict stands.

The hook answers with `updatedInput` in `hookSpecificOutput`, which replaces the whole tool input, and a `systemMessage` that tells the person what was rewritten. For an original `ask` the verdict stays `ask`, so the host shows the rewritten command and asks, and a host that ignores `updatedInput` asks about the original, which is the plain verdict. `auto_run: true` answers `allow` for the rewrite instead; a host that ignores `updatedInput` would then run the original, so use it only with a Claude Code version that applies `updatedInput`. For an original `allow` the hook sets no decision and the host's own flow applies to the rewritten input.

The audit entry keeps the rule, the shape of the original in `shape` and the shape of the rewrite in `rewrite`, both without operands. [`zaslon explain`](cli.md#explain) shows the redirect of the deciding rule, what it would run and whether the engine accepts it. [`zaslon doctor`](cli.md#doctor) warns while redirect is on.

## Managed config file

The hook reads configuration from files at fixed places only, never from the environment, because a repository can put variables into the hook's environment through the `env` block of its settings. Three layers apply, and a later one wins: the built-in defaults, the user's `config.yml`, and the managed file `zaslon-managed.yml`. The managed file lies in the managed settings directory (`/Library/Application Support/ClaudeCode` on macOS, `/etc/claude-code` on Linux, `C:\Program Files\ClaudeCode` on Windows), which the agent and a repository cannot write. It takes the keys of `config.yml`, and what it sets cannot be changed from a lower layer or by an environment variable or flag.

```yaml
version: 1
mode: enforce
lock: true
```

`lock: true` is accepted in the managed file only (any other file fails with an unknown key). A locked process ignores every monitor setting below the managed file: `mode` and `monitor_rules` of `config.yml` and the `monitor` lists of the user and project policies. Only monitor settings in the managed file itself count. Without `lock`, the managed `mode: enforce` still beats a `mode: monitor` of the user, but rule lists of lower layers keep observing their rules.

A managed file that exists but cannot be read or parsed makes the hook ask for every call. [`zaslon doctor`](cli.md#doctor) reports the file in a `zaslon.managed` check and warns when it is unreadable or writable by every user.

## Presets

The config key `preset` selects how taint escalates. The default is `balanced`.

| Preset | Taint starts to count at | Gated capabilities |
|---|---|---|
| `balanced` | untrusted content | `credential_read`, `net_upload`, `config_write` |
| `strict` | semi-trusted content, such as a file from outside the project | the same |
| `guardrails` | untrusted content | `credential_read` only |

What escalation does to a verdict: [untrusted content](../explanation/untrusted-content.md#what-taint-changes).
