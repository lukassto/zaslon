# Blast radius

An ask that says "recursive delete" makes you guess. An ask that says "would delete 214 files (12 MB) under ./build" lets you decide. The blast radius line adds that count to the reason of an ask or deny, for the human and for the agent.

```text
zaslon: ask [filesystem.rm-recursive-risky] ...
Blast radius: would delete 214 files (12 MB) under ./build
```

## What gets measured

A rule opts in with the `blast` field, see the [policy format](../reference/policy.md). There are four kinds.

| Kind | Rules | Line |
|---|---|---|
| `path_tree` | `rm`, `mv`, `truncate`, `chmod`, `chown` on a path | `would delete 214 files (12 MB) under ./build`, `chmod would touch 1,903 files under ./src` |
| `git_dirty` | `git reset --hard`, `git clean`, discarding checkouts and restores | `would discard 5 modified files`, `git clean would remove 18 untracked files` |
| `git_rewrite` | a force push to a shared branch | `force push would rewrite 4 commits on origin/main` |
| `file_overwrite` | a write to a startup, auth or tool configuration file | `would overwrite ~/.ssh/config (exists, 1.2 KB, modified 3 days ago)` |

The line names the first target path and never a file below it. It never reads file contents, only names, sizes and times.

## When it runs

The measurement runs only when the verdict is ask or deny and the deciding rule has a `blast` kind. An allowed command, and an ask from a rule without a kind, touch no file and start no process. The line is never part of the decision: it is added after the verdict is final.

## Bounds

Every measurement has a hard time budget and caps. The numbers are config keys, listed by `zaslon config list`.

| Key | Default | Bound |
|---|---|---|
| `blast.enabled` | `true` | `false` turns the line off. |
| `blast.budget` | `40ms` | Total time for one measurement, including git. |
| `blast.max_entries` | `10000` | Directory entries visited, or git records counted. A tree beyond it reports `at least N`. |
| `blast.max_depth` | `64` | Directory depth. A deeper tree reports `at least N`. |
| `blast.max_git_bytes` | `1048576` | Output read from git. |
| `blast.git_cap` | `1000` | Commits counted for a force push. |

A simple glob as the last path element (`*`, `./*`, `dir/*`, `.*`, `*.o`, `**`) is resolved by listing the directory names, without opening any file. Like a shell, a pattern that does not start with a dot skips hidden entries, and `**` means `*`. Symlinks are counted and never followed, so a link loop ends. Devices, pipes and sockets are skipped. When anything else goes wrong, such as a permission error, a missing path, a variable or a complex glob in the command, a git failure or the budget running out, the line is left out and the verdict stays as it was.

## Git

Git runs read only with `--no-optional-locks` and the file system monitor switched off, in a process with no terminal prompt, no pager, no hooks and no system or user configuration. Every inherited `GIT_*` variable is dropped, so `GIT_EXTERNAL_DIFF`, `GIT_SSH_COMMAND` and `GIT_ASKPASS` cannot name a program.

A repository can name a program in its own configuration, such as a clean filter that `git status` runs to compare a file. Before Zaslon measures anything it reads `.git/config`, `config.worktree`, `info/attributes` and the `.gitattributes` files from the directory up to the work tree as plain text, bounded in size. When any of them defines a `filter` driver, `diff.external`, `core.fsmonitor`, `core.sshCommand`, `core.askPass`, an `include` or a `filter=` attribute, or cannot be read, the measurement is refused: the line is left out and context facts about the repository are unknown. The same runner serves the context facts.

`git -C DIR`, `--git-dir` and `--work-tree` in the command point the measurement at that repository.

## Where it appears

The hook answer and `zaslon explain` use the same templates from the message catalog, so the wording is the same in both. The hook path has no network code, and the limits come from the config file, not from the environment.
