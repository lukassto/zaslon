# Format version 0

Files as the code wrote and read them before the formats carried a version.
Nothing here was written by hand to look old, except `config_commented.yml`,
a hand edited file in the style users keep.

Source: the last commit before versioning, 954c982 ("ci: teach typos, shellcheck,
zizmor and gitleaks about deliberate test data ..."), built with `go build ./cmd/zaslon`.

| File | Origin |
|---|---|
| `config.yml` | written by `zaslon config set` (hook.timeout, preset, notify.bell) of that build |
| `config_commented.yml` | hand written, accepted by that build |
| `config.list.txt`, `config_commented.list.txt` | `zaslon config list` of that build for each file |
| `policy.user.yml` | the `userRules` constant of `internal/policy/layers_test.go` at 954c982 |
| `policy.project.yml` | the `projectRules` constant of the same file |
| `state/audit.jsonl` | the audit log that build wrote for the commands of `expected.json` plus a taint post event |
| `state/trust.json` | written by `zaslon trust` of that build, the path was shortened to `/work/project/.zaslon/policy.yml` (the engine pins by content hash, not by path) |
| `state/<hash>.json` | the taint state of session `s1` after a PostToolUse of WebFetch |
| `expected.json` | what that build's `hook pre` answered for each command, on a fresh session and on the tainted session `s1` |

Policy files and the trust store carried `version: 1` and `"v": 1` from their first
commit, so version 0 exists for `config.yml` only.
