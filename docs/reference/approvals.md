# Approvals

A typed approval lowers one kind of ask to an allow for a limited time. You create it with [`zaslon allow`](cli.md#allow), or let [`zaslon learn`](cli.md#learn) suggest it.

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

## Command shapes

A shape keeps the command name and the first two plain words (usually subcommands), keeps short flags, and replaces everything else with a placeholder: `<arg>`, `<path>`, `<value>` for the value of `--flag=value`, `<flag>` and `<url:host>`, which keeps only the host of a URL. `git push --force origin main` and `git push --force origin topic` have the same shape, `Bash git push --force origin <arg>`. A shape that contains secret-shaped text is not stored.

## Learn

`zaslon learn` reads the audit log. A pre entry that asked and a post entry with the same tool use id mean you let the call run. The pattern is the rule, the shape and the project. It is suggested when both thresholds in `internal/learn/data/learn.yaml` hold: a minimum number of runs and a minimum number of different days within the window. It explains each suggestion and each pattern it held back. A run after an ask is treated as your approval, which it is not when the host approves tool calls automatically. It proposes the exact rule, never the pack, and it never applies anything by itself. `--format allow-exact` prints the same suggestions as `allow_exact` rules for the user policy. The poisoning risk of this design is in the [threat model](../explanation/threat-model.md#approvals-and-learning-can-be-provoked).

## Improve

`zaslon improve` builds an anonymised report for the `rule-feedback` issue form. Shapes already hold no paths or values. The report also replaces URL hosts, script names and every word that contains your user name, your home directory name or a project name, and then runs the secret redactor over the result. Only the report is shown. You send it, or you do not.
