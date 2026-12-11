# Release 0.1.1

Files of a real installation of Zaslon 0.1.1, in a scratch home, as that binary wrote and read them. The folder is named for a release, not for a format version: `v<N>` folders mean format version N, and nothing in this folder changed a format.

Source: the tag `v0.1.1`, built with `go build ./cmd/zaslon`.

| File | Origin |
|---|---|
| `config.yml` | written the way `zaslon config set` writes it (`hook.timeout`, `notify.bell`), with the version stamp |
| `mcp.yml` | a user MCP policy of the 0.1.1 schema: two servers allowed by name, one explicit deny rule |
| `policy.user.yml`, `policy.project.yml` | the files of the `v0` folder, unchanged: policy files carry `version: 1` since their first commit |
| `state/trust.json` | the pin of the project policy, from the `v0` folder (the pin store has not changed) |
| `state/audit.jsonl` | the log that binary wrote for the calls below, 16 entries, hash chained |
| `state/mcp-pins.json` | the pins that binary made: the first tool of the server `docs` after it ran, and a waiting tool |
| `state/<hash>.json` | the taint state of two sessions: `s1` after a PostToolUse of WebFetch, and the session that used the MCP server `docs` |
| `expected.json` | the calls the binary answered, in order, with its verdict (`then`) and the verdict of this build (`now`) |

The project path in the audit entries is a neutral path, because the log was made with the project at a path that is not part of the repository.

`now` differs from `then` for three calls, and each change is a documented change of 0.2.0: an MCP tool of a server that is allowed by name used to carry a credential path, a destructive command and the cloud metadata address through its input fields without a question. See [input fields of MCP tools](../../../../docs/reference/mcp.md#input-fields-of-mcp-tools).
