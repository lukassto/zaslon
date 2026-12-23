# Compatibility

What stays the same between versions, what may change before 1.0, how a change is announced, and how to go back.

## What is stable

These change only in a major version, or before 1.0 after the announcement described below.

- Command names and their exit codes, see the [CLI reference](cli.md).
- Config keys, their meaning and their environment variable names.
- The policy file format version, and the field names of version 1.
- Rule ids. User and project policy refer to them, so renaming one is a breaking change.
- The verdict words `allow`, `ask`, `deny` and `defer`.
- The audit log: a line written by any version keeps verifying.

## What may change before 1.0

- The wording of messages and reasons.
- The set of built-in rules and which command they match. A rule can start to ask where it allowed before. Removing a rule id is a breaking change.
- Flags that no page of this documentation lists.

## How a change is announced

- Every breaking change appears in the changelog under its release, with the commit type `!`.
- A change to a file format ships with a migration step. Older files keep working without any action, see below.
- A config key, flag or rule id that goes away stays for at least one minor release first. `zaslon doctor` warns while a deprecated name is in use.

## Formats and versions

Files carry their own format version, separate from the version of the binary: a binary release can leave a format at the same version for a long time.

| File | Version field | Current |
|---|---|---|
| `config.yml` | `version` | 1 |
| Policy files (user and project) | `version` | 1 |
| Trust store (`trust.json`) | `v` | 1 |
| Approvals (`approvals.json`) | `v` | 3, written only while an approval is suspended, else 2 while the file holds a scoped release, else 1 |
| Probation log (`probation.jsonl`), per line | `v` | 1 |
| Tool classes (`tool-classes.json`) | `v` | 1 |
| Audit log (`audit.jsonl`), per line | `v` | 1 |
| Rules bundle (`manifest.json`) | `schema` | 1 |
| Remote notifications (`notify.yml`, `notify/state.json`) | `version` | 1 |

- `approvals.json` stays at version 1 as long as it holds no [scoped release](approvals.md#releasing-a-directory-or-a-session), so it is the same file as before. The first release makes it version 2, and revoking or pruning the last one writes version 1 again. A 0.1.x binary refuses a version 2 file the way a newer format is refused, so it never reads a release as a broader approval. Every approval of that file counts as absent for it until the binary is updated or the release is revoked.
- A [suspended approval](approvals.md#probation) makes `approvals.json` version 3 until it is revoked or pruned. A 0.1.x or earlier 0.2.0 binary refuses that file the same way, so it never honours an approval the probation suspended. `probation.jsonl` is a separate file that no older binary reads, and it is not part of the audit hash chain.
- `tool-classes.json` exists from 0.2.0 on. A 0.1.x binary never reads it, so a tool that was classified asks again for it, which is the strict side. The audit entries of an ask of an unlisted tool carry a `shape` (`<tool> <class>`), a field 0.1.x already has.
- The MCP trust file `mcp-trust.json` has its own version (`version`, currently 1) and exists from 0.2.0 on, like the key `mcp-trust.key` and the cache `mcp-identity-cache.json`. A 0.1.x binary does not read them. The `trust:` block of `mcp.yml` is a key that 0.1.x does not know: it rejects the whole file with `mcp.config-invalid` and asks for every MCP tool, so going back never reads a trust setting more weakly. Remove the block, or the file, before you go back. The audit entries of trust changes (`event` `mcp-trust`) use the line format of version 1 and are accepted by 0.1.x.
- The files of [remote notifications](notify.md) are new in 0.3.0. A binary without them ignores `notify.yml`, the outbox and the state file, queues nothing and sends nothing, so a downgrade turns the notifications off and never reads them more weakly. Outbox files carry no version: a reader decodes them strictly and removes one it does not understand.
- A file without a version field in `config.yml` is version 0, the shape before versioning. Policy files, the trust store and the audit log have been at version 1 from the start.
- A binary reads every older version through a chain of small steps, in memory. The hook never writes a user file.
- A file with a newer version than the binary knows is refused. The hook answers ask and names the file, its version and the version the binary reads. Commands print the same message and fail.
- `zaslon migrate` writes the upgrade to disk: it shows a diff, keeps a timestamped backup next to the file and replaces the file atomically. `--check` writes nothing and exits 1 when a file needs the upgrade, `--dry-run` only shows the diff. Only a person can run it, and it asks on the terminal.
- The audit log is never rewritten, because every line is part of a hash chain. A new line format needs a reader for the old one.

## The dashboard

The dashboard is optional and separate. An installation without `zaslon-ui` behaves as before: no flag, exit code, file format or hook answer changed, and the archives of `zaslon` keep their names, so `install.sh` and `zaslon update` of earlier versions work as they did. `zaslon-ui` and `zaslon` must report the same version, otherwise `zaslon ui` refuses and asks for `zaslon update`. The audit entry has no new field. The files the dashboard adds (`ui-index.sqlite`, `ui-instance.json`, `ui-state.json`, `zaslon.log`, `ui.yml`, `theme.yml`, `policy-history/`) are read by no hook. The index is a cache that is rebuilt from the audit log whenever it does not continue it. After a downgrade the hook ignores all of them, and no guard decision depends on any of them. `zaslon explain --json` is the one new flag of an existing command, and it only adds output. `zaslon mcp analyst` is a new subcommand and `mcp.analyst.enabled` a new config key that defaults to `false`: a 0.2.x install that never sets it behaves as before. A 0.2.x binary rejects a `config.yml` that has the key as an unknown key, which is the strict direction, so remove the `mcp:` block before going back.

## Proof of human presence

Existing approvals and releases stay valid, and no flag or exit code changes. What changes is what a command needs before it creates one:

- `--ui-confirmed` no longer works on its own. An older popup that passes it now gets the system prompt of the command (Touch ID or the account password on macOS, polkit on Linux). Where no prompt can be shown, the command exits with 1 and the code `presence_required`. The flag keeps its meaning as the audit label `confirmed_by: ui`.
- A command typed on a terminal no longer accepts the plain yes on a machine that can show a strong prompt (always on macOS, with `pkcheck` on Linux). It asks for Touch ID, the password or the possession factor as well. A headless macOS session therefore refuses until the managed file sets `presence: {terminal_strength: weak}`.
- The managed config file accepts a `presence` section. A user config file that holds one is refused, like any unknown key.
- The audit log gets `presence` entries. They use only fields of the 0.1.x layout, so an older binary still verifies the chain.
- `--grace-fd` and the `grace` member of the client documents are new and optional. `presence-grace.json` joins the guard state files.

## Roll back

`zaslon update` keeps the previous binary next to the new one as `zaslon.bak`. When the new binary's doctor reports a failure the old one did not have, the update puts the old binary back by itself.

Command grants add the config key `grant.commands_enabled` (default `false`) and the fields `kind`, `pattern` and `exact` to a grant, see [command grants](approvals.md#command-grants). The format number stays 1 and older files load. A binary from before them rejects a `config.yml` with the key as an unknown key, and counts a grants file with a command grant as no grants, which is the strict direction. Remove the `grant:` block and the command grants before going back.

Formats move forward only. To go back to an older binary after `zaslon migrate`, restore the file from the backup `migrate` wrote (`config.yml.bak-<timestamp>`) and put the old binary back. An older binary refuses a file of a newer format, so the two must match.
