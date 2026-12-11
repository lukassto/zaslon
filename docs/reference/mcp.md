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
```

### How a tool gets its verdict

1. Every rule whose `match` fits the tool name `mcp__server__tool` counts, and the strictest verdict wins, whatever the order. This answer has the rule id `mcp.rule`.
2. Without a matching rule, the `default` of the listed server applies (rule id `mcp.server-default`), or `unknown_server` for a server that is not listed (rule id `mcp.unknown-server`).
3. A default is capped by the class of the tool: a `read` or `write` tool can get allow, a `danger` tool or a tool of unknown class gets at least ask. An explicit rule is not capped.

Zaslon never lowers an answer of the policy engine. A trusted server stays allowed only when the engine has no objection, for example a tainted session still escalates as usual.

### Classes of tool names

The name is split at underscores, dashes, dots and case changes. The first word decides when it is listed, otherwise the strictest class of any word does. The lists are data in `internal/mcp/data/catalog.yml`:

| Class | Example words | Default floor |
|---|---|---|
| `read` | get, list, read, search, fetch, describe | allow |
| `write` | create, update, upload, commit, comment | allow |
| `danger` | delete, send, exec, run, deploy, publish, pay | ask |

## Pins against rug pulls

The first call that runs on a server records the tool and the names of its input fields in `mcp-pins.json` in the state directory, after the call ran (PostToolUse). From then on the server has pins, and:

- A tool name that is not pinned asks with `mcp.pin-new`.
- A pinned tool called with an input field that is not pinned asks with `mcp.pin-changed`. A call with fewer fields matches.

An ask of this kind is written to the pin file as waiting. A person accepts it with `zaslon mcp pin`. Zaslon never pins a later tool by itself: a server that grows a tool after you trusted it is the case to catch. `pins.new_tool` and `pins.changed_tool` set the verdict (`allow` switches the check off for that case). A damaged pin file asks with `mcp.pin-unavailable` and is never overwritten.

Every change of the pin file holds a lock (`mcp-pins.json.lock`, the same lock mechanism as the taint state) for its whole read, modify and write, so two hook processes that run at once do not lose a record.

## Secrets in agent tool inputs

The input strings of MCP tools, WebSearch, Task, Agent, Skill and NotebookEdit are searched with the same catalogue as [redaction](../explanation/redaction.md). A hit is denied with the rule id `secrets.agent-tool-egress`. The answer names the catalogue rule ids and counts, never the text. These tools, and `Skill`, are also part of the [session secret fingerprints](../explanation/session-secret-fingerprints.md): a value that the session read earlier is denied with `secrets.session-secret-egress` even when it is encoded.

## Input fields of MCP tools

A server default says whether a tool may run at all. The input says what it would do, so the string fields of every MCP call are also judged as if the agent had made the same call with a built-in tool. The table of field names is data in `internal/mcp/data/fields.yml`, compared in lower case without separators (`file_path`, `filePath` and `file-path` are one name).

| Kind | Field names | Judged as |
|---|---|---|
| `path` | path, filepath, filename, file, directory, dir, source, destination | A Read for a `read` tool, a Write for any other class, by the path rules (credentials, persistence, self-protection, canaries). |
| `command` | command, cmd, script, shellcommand | A Bash call, with the full shell analysis. |
| `sql` | sql, query, statement, only when a word of the tool name is in `sql_tools` | A Bash call `psql -c '<sql>'`, so the SQL and database rules see it. A `query` field of a search tool is text. |
| `url` | url, uri, href, endpoint | A WebFetch call. The URL is checked as it is written: it is not decoded layer by layer. |
| text | every other string | The secret catalogue, which includes `NAME=value`, `NAME: value` and JSON pairs whose name denotes a credential, see [secrets in agent tool inputs](#secrets-in-agent-tool-inputs). |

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

When one name is defined in several scopes, local beats project and project beats user. A managed file makes it the only scope. Tool names are split at the first double underscore, so a server name that contains `__` cannot be told from a shorter server name: such a name makes the shorter one ambiguous and neither has an identity.

## Results of MCP tools

The output of every MCP tool taints the session at the untrusted tier, because a server relays text from outside. `result_tier: semi` in the user or managed file lowers that to semi-trusted for one server, which matters under the `strict` preset. The output is also searched for hidden text and secrets as described in [untrusted content](../explanation/untrusted-content.md). A hit of an injection detector is a signal, not a proof.
