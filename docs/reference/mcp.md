# MCP and agent tool checks

Zaslon checks the calls of MCP servers and of the agent's own tools at the hook, with no gateway between the host and the server. This page is the reference for the policy file, the pins, the install checks and the limits. The flow of a call is in [how it works](../explanation/how-it-works.md).

## What the hook can see

A hook gets the tool name and the tool input before a call, and the tool name, input and response after it. It does not get the tool descriptions or schemas that a server sends to the host, and it does not see the server's start command or its traffic. Every check below works on those two things. What follows from that:

- A server that changes the text of a tool description (a rug pull in the description) is not noticed. A server that adds a tool, or starts to take an input field it did not take before, is noticed when the agent calls it.
- The class of a tool (read, write, danger) comes from its name. A server picks the name, so the class is a default and not a promise.
- A server that is started by a command Zaslon never saw, or a config file written by a shell command, is outside the install checks, see [what Zaslon does not stop](../explanation/what-we-do-not-stop.md).

## Policy files

The MCP policy is `mcp.yml` next to `config.yml`. Three layers apply, a later one wins where it sets a value:

1. The user file `mcp.yml`.
2. The project file `.zaslon/mcp.yml`, next to the project policy. It counts only after a person pinned it with [`zaslon trust`](cli.md#trust), and it can only tighten: allow rules, lenient defaults and `result_tier` in it are ignored.
3. The managed file `zaslon-managed-mcp.yml` in the managed settings directory, see [managed config file](policy.md#managed-config-file).

A file that does not load (unknown key, bad value, larger than 64 KiB) makes the hook ask for every MCP tool and for every install check, with the rule id `mcp.config-invalid`. [`zaslon mcp status`](cli.md#mcp) shows the error.

```yaml
version: 1
# What a tool of a server that is not listed gets. allow, ask or deny.
unknown_server: ask
servers:
  github:
    # The verdict for its tools when no rule matches. Default: unknown_server.
    default: allow
    # The trust tier of what its tools return: untrusted (default) or semi.
    result_tier: semi
rules:
  # Whole tool names, "*" is any run of characters. The strictest match wins.
  - id: no-force
    match: "mcp__github__force_*"
    verdict: deny
    reason: Force pushes need a person.
pins:
  new_tool: ask
  changed_tool: ask
trust:
  enabled: true
  default_expiry: 720h
  max_expiry: 4320h
  max_config_bytes: 8388608
```

The `trust:` keys belong to [trust in a server](#trust-in-a-server): `enabled` switches the use of records off with `false`, `default_expiry` and `max_expiry` are the time `zaslon mcp trust` grants by default and at most, and `max_config_bytes` is the largest host config file that is read for an identity. They are read from `mcp.yml` only, never from `config.yml`. The project file can switch trust off and shorten the times, and nothing else. An older binary rejects a file with a `trust:` block as `mcp.config-invalid` and asks for every MCP tool, which is the strict direction.

### How a tool gets its verdict

1. Every rule whose `match` fits the tool name `mcp__server__tool` counts, and the strictest verdict wins, whatever the order. This answer has the rule id `mcp.rule`.
2. Without a matching rule, the `default` of the listed server applies (rule id `mcp.server-default`), or `unknown_server` for a server that is not listed (rule id `mcp.unknown-server`).
3. A default is capped by the class of the tool: a `read` or `write` tool can get allow, a `danger` tool or a tool of unknown class gets at least ask. An explicit rule is not capped.
4. An active [trust record](#trust-in-a-server) whose identity matches the server lifts an ask that came from step 2 for the classes the record grants. It lifts nothing that a rule decided, and it never lifts a deny.

Zaslon never lowers an answer of the policy engine. A trusted server stays allowed only when the engine has no objection, for example a tainted session still escalates as usual.

### Classes of tool names

The name is split at underscores, dashes, dots and case changes. The first word decides when it is listed, otherwise the strictest class of any word does. The lists are data in `internal/mcp/data/catalog.yml`:

| Class | Example words | Default floor |
|---|---|---|
| `read` | get, list, read, search, fetch, describe, navigate, screenshot | allow |
| `write` | create, update, upload, commit, comment | allow |
| `danger` | delete, send, exec, run, deploy, publish, pay | ask |

## Pins against rug pulls

The first call that runs on a server records the tool and the names of its input fields in `mcp-pins.json` in the state directory, after the call ran (PostToolUse). From then on the server has pins, and:

- A tool name that is not pinned asks with `mcp.pin-new`.
- A pinned tool called with an input field that is not pinned asks with `mcp.pin-changed`. A call with fewer fields matches.

An ask of this kind is written to the pin file as waiting. A person accepts it with `zaslon mcp pin`. Zaslon never pins a later tool by itself, except for a server that a person trusted (see below): a server that grows a tool after you trusted it is the case to catch. `pins.new_tool` and `pins.changed_tool` set the verdict (`allow` switches the check off for that case). A damaged pin file asks with `mcp.pin-unavailable` and is never overwritten.

Every change of the pin file holds a lock (`mcp-pins.json.lock`, the same lock mechanism as the taint state) for its whole read, modify and write, so two hook processes that run at once do not lose a record.

## Trust in a server

A person can trust a server once instead of allowing it by name. The record binds the trust to the launch identity of the server (see [launch identity](#launch-identity-of-servers)), so a repository that ships a `.mcp.json` which defines a server of the same name with another command does not inherit it.

```sh
zaslon mcp trust github --classes read,write --expires 30d
zaslon mcp trust --configured
zaslon mcp untrust github
```

`zaslon mcp trust` shows the full launch line on the terminal and asks, and it refuses in an agent session, like `pin`. It is not [`zaslon trust`](cli.md#trust), which pins a project policy file. A server can only be trusted when a host config file defines it. A server that the host takes from a plugin or a connector has no definition to bind to and keeps asking with `mcp.unknown-server`.

The records are in `mcp-trust.json` in the state directory (schema 1, written under the lock of the pin file). A record holds the server name, the scope, the file and the keyed digest of the definition, a launch line for display (never an environment value), the granted classes (`read`, `write`; `danger` and unknown tools are never granted), the times of the grant and the end, who made it (`tty`) and its state (`active`, `suspended`, `expired`, `revoked`). A record of project or local scope is bound to the project root. The key of the digests is `mcp-trust.key` next to it, and `mcp-identity-cache.json` keeps the identity of recently read config files so that a call does not parse them again. All three are guard state: the agent cannot write them.

For a call to a tool of a trusted server the hook compares the record with the definition the host config gives the server now:

| Rule id | Verdict | When |
|---|---|---|
| none | allow | An active, unexpired record matches the digest and scope, and it grants the class of the tool. |
| `mcp.trust` | ask | The record matches but does not grant the class of a read or write tool. |
| `mcp.trust-identity-changed` | ask | The definition differs from the record, or a file of the project now defines a server of that name. A changed definition of the same scope also suspends the record, once, and a suspended record stays suspended even if the old definition returns. A definition that a project file shadows asks in that project and leaves the record alone. |
| `mcp.trust-expired` | ask | The record ran out. |
| `mcp.trust-identity-unavailable` | ask | The definition cannot be read: the config file is missing, malformed, over `trust.max_config_bytes`, the entry is invalid, the name is ambiguous or the key is missing. |

A tool that an explicit `mcp.yml` rule matches keeps the answer of the rule. The checks of [input fields](#input-fields-of-mcp-tools) and of the engine run as before, so a trusted server still cannot read a credential file or run a destructive statement.

Under an active record the hook pins a new tool, or a new input field of a pinned tool, of a granted class without a question. It writes one audit entry for each (`mcp.trust.pin-learned`). New tools of the danger and unknown classes still ask with `mcp.pin-new` and `mcp.pin-changed`.

The digest covers the transport, command, arguments, URL, header names, the headers helper and the environment, as written. A rotated literal token in an argument or in the environment changes the digest and suspends the trust. A `${VAR}` reference does not change it. The digest is keyed, so reading `mcp-trust.json` does not let anyone test guesses of a token.

### Audit

Every change of a record writes an entry with `event` set to `mcp-trust`, never `pre`, so `learn` and `audit stats` do not count it as an ask. The `rule` field is the action (`mcp.trust.grant`, `.extend`, `.revoke`, `.suspend`, `.expire`, `.pin-learned`), `reason` says who made the change (`tty`, `hook`), `tool` is the server name and `preview` holds `id=`, `scope=` and the first 8 characters of the digest. No launch argument and no environment value is written.

### Defaults and expiry

`zaslon mcp trust` grants `read,write` for `trust.default_expiry` (30 days) and refuses more than `trust.max_expiry` (180 days). Trusting a server again with the same definition extends the record. `zaslon mcp untrust` ends records by server name or id, and `zaslon mcp trust --prune` removes records that expired, were suspended or were revoked. [`zaslon doctor`](cli.md#doctor) checks the trust file (`zaslon.mcp-trust`).

## Secrets in agent tool inputs

The input strings of MCP tools, WebSearch, Task, Agent, Skill and NotebookEdit are searched with the same catalogue as [redaction](../explanation/redaction.md). A hit is denied with the rule id `secrets.agent-tool-egress`. The answer names the catalogue rule ids and counts, never the text. These tools, and `Skill`, are also part of the [session secret fingerprints](../explanation/session-secret-fingerprints.md): a value that the session read earlier is denied with `secrets.session-secret-egress` even when it is encoded.

## Input fields of MCP tools

A server default says whether a tool may run at all. The input says what it would do, so the string fields of every MCP call are also judged as if the agent had made the same call with a built-in tool. The table of field names is data in `internal/mcp/data/fields.yml`, compared in lower case without separators (`file_path`, `filePath` and `file-path` are one name).

| Kind | Field names | Judged as |
|---|---|---|
| `path` | path, filepath, filename, file, directory, dir, source, destination | A Read for a `read` tool, a Write for any other class, by the path rules (credentials, persistence, self-protection, canaries). A path that the rules let pass and that lies outside the project asks with `mcp.path-outside-project`, see below. |
| `command` | command, cmd, script, shellcommand | A Bash call, with the full shell analysis. |
| `sql` | sql, query, statement, only when a word of the tool name is in `sql_tools` | A Bash call `psql -c '<sql>'`, so the SQL and database rules see it. A `query` field of a search tool is text. |
| `url` | url, uri, href, endpoint | A WebFetch call. The URL is checked as it is written: it is not decoded layer by layer. |
| text | every other string | The secret catalogue, which includes `NAME=value`, `NAME: value` and JSON pairs whose name denotes a credential, see [secrets in agent tool inputs](#secrets-in-agent-tool-inputs). |

The host asks before its own file tools touch a file outside the project, but it does not look at the input of an MCP tool. So a `path` field that points outside the project directory and the working directory asks with `mcp.path-outside-project`, also for a trusted server and under an `allow` rule. A relative path counts from the working directory of the call, so `../../.aws/credentials` leaves the project. The scratchpad directory of the session counts as inside. A server whose files live outside the project, such as a notes folder in the home directory, asks for each such call.

Objects and lists are walked and a string takes the name of the nearest object key. The strictest answer wins. A hit keeps the rule id of the check that fired and its reason says which field it was. A server default never lifts such a verdict, and an `allow` rule of `mcp.yml` does not either. Input with more than `limits.max_leaves` strings (256) or deeper than `limits.max_depth` (32) asks with `mcp.input-too-large`. `max_leaves` is the limit of this walk only; `max_keys` of the pin data stays the number of input field names kept per pinned tool.

## Install and config checks

| Rule id | Verdict | When |
|---|---|---|
| `mcp.server-install` | ask | `claude mcp add`, `add-json`, `add-from-claude-desktop` in a Bash or PowerShell command. |
| `mcp.config-edit` | ask | Write, Edit or MultiEdit of `.mcp.json`, `mcp.json` or `claude_desktop_config.json`, or of a `settings.json` or `settings.local.json` whose new text mentions MCP servers. |
| `mcp.untrusted-source` | deny | A path in a temporary directory, an `http`, `ws` or `ftp` URL, or a raw IP address in such a command or edit. Loopback addresses are fine. |
| `mcp.untrusted-source` | ask | A package runner (`npx`, `bunx`, `pnpm`, `yarn`, `uvx`, `pipx`, `docker`, `podman`, `deno`) or an `mcp add` command after `--` that names a URL or an image on a host that is no known registry. |

Zaslon cannot tell whether a package was seen before, so a launcher with a plain package name is not flagged. The engine already protects some config files of the host (`selfprotect.*`), and its deny stays.

## Launch identity of servers

The identity of a server is the definition the host starts it from, read from the host config files: the user and local entries of the per-user file, the `.mcp.json` of a project and the managed file. It covers the transport, command and arguments or URL, header names, the headers helper and the environment, as written, with `${VAR}` references left unexpanded. The digest is an HMAC-SHA256 under a random key of the state directory over that text, so a stored digest cannot be used to test guesses of a token in an argument, a URL or an environment value. A rotated literal token changes the digest; a `${VAR}` reference does not. A definition that cannot be read has no identity and fails closed for its own name only. A file over the size cap has no identity at all.

The per-user file is `~/.claude.json`. When the host process has `CLAUDE_CONFIG_DIR` set, Claude Code keeps its configuration there instead, `.claude.json` included, so the hook reads `$CLAUDE_CONFIG_DIR/.claude.json`. The documentation asks for an absolute path. A relative value gives no identity for any server, and trusted servers then ask with `mcp.trust-identity-unavailable`. The hook takes the variable from its own environment, which is the environment of the host. A project or local settings file cannot set it for the host, so a repository cannot point the hook to another file.

When one name is defined in several scopes, local beats project and project beats user. A managed file makes it the only scope. Tool names are split at the first double underscore, so a server name that contains `__` cannot be told from a shorter server name: such a name makes the shorter one ambiguous and neither has an identity.

## Results of MCP tools

The output of every MCP tool taints the session at the untrusted tier, because a server relays text from outside. `result_tier: semi` in the user or managed file lowers that to semi-trusted for one server, which matters under the `strict` preset. The output is also searched for hidden text and secrets as described in [untrusted content](../explanation/untrusted-content.md). A hit of an injection detector is a signal, not a proof.

## The analyst server

`zaslon mcp analyst` runs a read-only MCP server over standard input and output for an analyst who wants to ask an MCP client questions about the guard's own audit data and rules. It is a different thing from the checks above: those guard the MCP servers an agent uses, this is a server Zaslon offers. It adds no query engine and no rule engine. It uses the audit index views and the limits of the dashboard [Query page](dashboard-api.md), the verdicts of [`zaslon explain --json`](cli.md#explain) and the rule drafting of the dashboard, and it runs inside `zaslon-ui`, which `zaslon mcp analyst` starts with the places of the guard. It opens no port.

It is off. It starts only when `mcp.analyst.enabled` is `true` in `config.yml` (a person sets it with `zaslon config set mcp.analyst.enabled true`), and otherwise it exits with a message that says so. It also refuses inside an agent session, with the same environment markers as [`zaslon ui`](cli.md#ui), so register it with a client that does not run under a guarded agent. The policy denies an agent to start it or to register it with a host (`selfprotect.mcp-analyst-start`, `selfprotect.mcp-analyst-register`), and `zaslon-ui` itself is denied by `selfprotect.zaslon-ui-binary`.

The server speaks newline-delimited JSON-RPC 2.0 and the MCP protocol versions 2025-06-18, 2025-03-26 and 2024-11-05, and it answers with the version the client asks for when it knows it. Batches are refused. A message longer than 1 MiB is refused and the next one is read. The tools:

| Tool | Arguments | Result |
|---|---|---|
| `query` | `sql`, optional `limit` | The rows of one SELECT over the audit views. The statement rules, the row cap and the time limit are those of the dashboard Query page. The tool description lists the views and their columns. A write, a second statement or any other verb is refused. |
| `explain` | `command`, or `tool` with `input`, optional `cwd` and `taint` | `verdict`, `rule`, `reason` and `message`, as in `zaslon explain --json`, under the current rules. |
| `draft_rule` | `text` (the YAML of the draft), optional `try` (up to 10 commands) | The same `text`, `saved: false`, a `validation` (`ok`, `errors` with line numbers, `rules`) and, when the draft validates, the verdict of each `try` command under the draft and under the current rules. The draft is judged in a private temporary directory that is removed afterwards. Nothing is written to a policy file. Unavailable on Windows, see [locations and ZASLON_HOME](cli.md#locations-and-zaslon_home). |

The model writes the draft; the tool checks it and shows what it would change. A person applies a draft in the dashboard or by editing the policy file. A result larger than 512 KiB is replaced by an error that asks for fewer rows. An error of the guard keeps its message, any other error is reduced to a fixed sentence, so a path or an internal detail does not reach the client.
