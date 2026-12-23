# Untrusted content

Why outside text is data, how taint and trust tiers work, why detectors are only signals, and how this repository scans its own issues.

## The problem

An agent reads text from places anyone can write to: issues, pull requests, web pages, package READMEs, MCP tool descriptions, logs. A language model does not reliably separate data it reads from instructions it should follow, so that text can steer it. This is prompt injection. The dangerous combination is described in the [threat model](threat-model.md#why-this-matters-the-lethal-trifecta).

## The idea: taint, not recognition

Published evaluations of injection detectors show them losing to adaptive attacks, so Zaslon does not rely on spotting injections. Instead:

1. **Mark the session.** After content from an untrusted source enters the session (a web fetch, an MCP result, an issue body), the session is tainted. The state lives outside the model, in a file the hook reads, because each hook call is a separate process.
2. **Raise the bar for capabilities.** While tainted, actions that could do damage with stolen or misdirected authority need a human: reading secrets, sending data to a new host, writing to the guard's configuration or to files that run later.
3. **Let the human clear it.** Only a human action ends the taint, not anything the agent says.

The guard does not need to know whether a text is an attack, only that it came from outside.

## Trust tiers

| Tier | Examples | Treatment |
|---|---|---|
| Trusted | Your prompt, your policy files | Defines what is allowed. |
| Semi-trusted | A file read from outside the project | Data, but lower suspicion. Never changes policy. Taints the session only under the `strict` preset. |
| Untrusted | Web pages, issues, comments, MCP output (semi-trusted for a server that the [MCP policy](../reference/mcp.md#results-of-mcp-tools) lists with `result_tier: semi`), network fetches in Bash, a decoy credential value in a tool output | Taints the session. |

A session keeps the highest tier it ever reached until the taint decays or a person clears it, with [`zaslon taint clear`](../reference/cli.md#taint).

### Reading the session's own files

Most sessions are marked semi-trusted by one thing only: reading a file outside the project, often the agent's own scratch file in the system temp folder. By default every such read marks the session, because the guard treats every call as a potential threat and never loosens on its own.

`taint.own_written_files` (default `false`, a loosening that only a person sets with `zaslon config set`) removes that mark for one case. A read of a file outside the project adds no `file` source when all of these hold:

- The same session wrote the whole file with the `Write` tool. The hook after the call records the resolved path and the SHA-256 of the content in a small per-session file (`*.written.json`, at most 200 files of at most 4 MiB), and only when the file on disk holds exactly the content the call carried.
- The session was below the untrusted tier at the time of that write.
- The file is a regular file, not a link, and its resolved path is the recorded one.
- Its content still has the recorded hash, so no other process or session has changed it since.

Everything else marks the session as before: a file that another session wrote, a changed file, a file written with `Edit`, a shell redirect or another program, a file over the size limit, and a damaged or missing record. The record is guard state: the agent cannot write it, and `zaslon taint clear` and the state cleanup remove it with the session.

Why this adds no trust: content that came from the network already marked the session through the network source before the write, so a session that wrote such content is untrusted at the time, nothing is recorded, and the read marks it as before. What remains is text the agent wrote itself while at most semi-trusted, and reading it back brings nothing in that the session did not already hold. One limit stays: a taint that decayed after a quiet period does not come back through a file that the session wrote before the decay with content from an untrusted source, because the decay already accepted that the session is clean. `zaslon doctor` shows a warning line while the setting is on.

### A taint decays after a quiet period

In a long session almost every session meets untrusted content at some point, and the stricter rules would then apply for good. So the taint drops after `taint.decay` (default `30m`, `0` keeps it for the whole session, otherwise `5m` to `24h`) without a new untrusted source. Every new source, also one that was seen before, starts the period again. After the drop the session is clean: the normal bar applies, and the next untrusted source taints it again. The drop is written to the audit log as an event `taint_decay` with the reason `quiet-period` and the tier the session had. `zaslon taint list` shows when each session decays.

Some taint never decays, until a person clears it: a source of the kinds listed under `decay.never_kinds` in `internal/taint/data/taint.yaml` (`session-secret`, a secret that left or tried to leave the session; `canary`, a decoy credential in an output; `hidden-text`, text hidden from the person), and a state file written before decay existed, because it has no time of its last mark. The record of denied paths is separate and keeps its own window.

The drop lowers the bar, not the evidence. [Value provenance](#value-provenance) keeps its fingerprints and still raises an allow to ask for a value from the earlier untrusted output, but no longer turns an ask into a deny. The time of the last mark is stored with a tolerance of one minute.

Subagents share the session id of their parent, so decay applies per session: a subagent that reads untrusted content taints, and refreshes, the whole session. Taint per agent is not tracked.

### Your own servers

A fetch from your own servers is not foreign content. `taint.trusted_hosts` lists them: host names (`git.example.org`), wildcards for every subdomain (`*.example.org`, which does not include `example.org` itself), IP addresses or CIDR networks (`10.0.0.0/24`). A Bash network command whose URL arguments all point at trusted hosts, and a `WebFetch` of a trusted host, do not taint the session, so their output is not recorded for value provenance either. A command that also names another host, or names no host at all (`gh api`), taints as before.

Only a person sets the list, with `zaslon config set taint.trusted_hosts "10.0.0.0/24,*.example.org"` or in the Trusted hosts tab of Approvals in the dashboard, which writes the same config key after a typed confirmation and the proof of presence. `zaslon config` refuses inside an agent session and the agent cannot write the config file or the files beside it: the notes (`trusted-hosts.json`) and the record of when each host was last used (`trusted-hosts-used.json`) are guard state. A pattern that would trust too much is refused: `*`, a wildcard over a single label such as `*.dev`, an IPv4 network wider than /8 or an IPv6 network wider than /16. If one pattern does not parse, the hook warns and trusts no host at all.

A fetch from a trusted host does not taint the session, but the secret egress guard still applies to it: trusting a host does not mean a secret may be sent there. The dashboard shows when each entry was last used, so you can remove a host that nothing uses any more.

## What taint changes

While a session is tainted, a rule that observes a gated capability gets one step stricter: allow becomes ask, ask becomes deny. The gated capabilities are `credential_read`, `net_upload` and `config_write`. So `cat .env` is ask in a clean session and deny in a tainted one, and so is uploading a file to a new host. The preset sets from which tier on this applies, see [presets](../reference/policy.md#presets). If the state file cannot be read, the session counts as untrusted. Check a call with `zaslon explain --taint untrusted`.

## Find and lift a blocked session

A denial that taint caused names two commands, narrow one first. `zaslon taint release ID` lets exactly that one call through once: the next call of the session with the same input, within `taint.release_window`, is judged as a clean session would judge it, and the session stays tainted. Use it when you checked the call and want it, and keep the protection for everything else.

The broad option clears the whole session. The agent does not know its own session id, so the denial names the command for it: `zaslon taint clear --session ID`, with the full id from the hook input. The owner copies it into a terminal outside the agent. The agent cannot run either command: the `selfprotect` rules `zaslon-taint-release` and `zaslon-taint-clear` deny them, whatever the id.

Without the message, `zaslon taint list` shows the sessions that were active in the last 24 hours, newest first, with the project and a `blocked` or `secret` flag, see [the command](../reference/cli.md#taint). `zaslon taint clear` without `--session` lists the recent untrusted or blocked sessions and lets the owner pick one. Clearing a session also removes the secret fingerprints that blocked its outbound calls.

## A denial is no hint to use another tool

A denied command that would have changed files is no reason for the agent to make the same changes with the editor tools. When a call is denied, Zaslon remembers the paths it would have read or written: the literal paths of a shell command (relative ones resolved against the working directory of the call, redirects and heredocs included, links in both forms) and the path of a denied `Read`, `Edit`, `Write`, `MultiEdit` or `NotebookEdit` call. For `taint.denied_path_window` after the denial (default `30m`), a `Read`, `Edit`, `Write`, `MultiEdit` or `NotebookEdit` call on one of those paths in the same session gets ask with the rule id `zaslon.denied-path-followup`. The message says that a denied call touched the path and that the person decides. Paths are compared without regard to case. A command on the same path goes through the normal rules, because it was denied the first time.

The ask comes after approvals and releases, so neither lowers it. The record is a per-session file next to the taint state, holds the newest 200 paths with the time of each denial, and is removed with the session by `zaslon taint clear` and `zaslon taint prune`. A missing file means nothing was denied. A file that cannot be read or parsed gives ask with the rule id `zaslon.denied-path-record-unavailable` for every one of those file tool calls in that session, and a new denial does not overwrite it. A path that only exists at run time (`rm $TARGET`, a command substitution) cannot be remembered, see [what Zaslon does not stop](what-we-do-not-stop.md). The record is guard state that the `selfprotect` pack protects.

Every denial of a shell command also tells the agent that the same change with another tool is no way around it, see [denials](../agents/denials.md).

## Value provenance

The taint tier is coarse: it says the session read something untrusted, not which values came from there. Value provenance follows single values.

After untrusted output (a web page, a search result, network output of a shell command, an MCP result, a file from outside the project), Zaslon extracts the values an injection would want the agent to use: URLs, host names, IP addresses, e-mail addresses, package names after an install command, command lines, and start-up file paths such as `.bashrc` or a LaunchAgents plist. It stores only keyed fingerprints of them (HMAC with a random per-session key, mode 0600), capped at 512 per session with the oldest evicted first. The file holds no value text.

Before a later call runs, the values in its arguments are looked up: a shell command that talks to the network or installs something, a `WebFetch` URL, the input of an MCP tool, the path of a write. A value that was copied from untrusted output and is new to you is raised for that call, in a tainted session:

- allow becomes ask for a URL, host, IP address, package, command line or start-up path,
- ask becomes deny for any kind, an e-mail address included.

The message names the type and the origin, for example "this URL came from the output of WebFetch (untrusted source 2, id 3fa9c1de)", never the value. The audit entry carries the reason `provenance` and a preview of `kind:tool#source:id`. `zaslon explain --session ID` shows the same for a stored session.

A value is not new when:

- it is a well-known host (github.com, pypi.org, registry.npmjs.org and the others in `internal/taint/provenance/data/provenance.yaml`),
- it appears in the project's manifests or lockfiles (`package-lock.json`, `go.sum`, `uv.lock` and the others in that file),
- it is the host of the call that fetched the output,
- you wrote it in a prompt, see below,
- it is short or generic: the thresholds for host, URL, package and command length are in the same file.

Content you copy into a file (the `content` of a `Write`) is not scanned, and neither is a shell command without a network or install verb, so mentioning a link in a commit message does not trigger it.

A heredoc body follows the same idea. It is left out of the scan unless the line that opens it runs it (an interpreter, a shell or `ssh`) and the body itself calls the network or starts a process (`urllib`, `requests`, `subprocess`, `curl` and the like). So `python3 - <<'PY'` that patches a notes file, `cat > run.sh <<'EOF'` and `git commit -F - <<EOF` are not looked at, while `bash <<'EOF'` with a `curl` line is. A marker inside quotes, or a heredoc with no end line, is not treated as one, so it cannot hide the lines after it. Writing a start-up path from such code is not caught here; the `selfprotect` pack guards those files.

### Research sessions

A session that searches the web and then fetches what the search returned would ask for every page, because the URLs of a search result are values from untrusted output. A `WebFetch` passes without a question when its URL is exactly a URL that the session's own `WebSearch` returned, once per origin (scheme and host). The second fetch of the same origin, a URL with anything appended, any other host and any other tool (a `curl` of the same URL) go through the normal check. A link that only appeared inside a fetched page is not a search result: it keeps asking, because that is how an injected page sends the agent to a host of its choosing, and a URL that was first seen in a page keeps that origin even if a later search lists it. The other values of the same call are still checked, and the stance never lowers a deny or an ask that another rule raised. It acts only on the provenance step, and a tainted session still gets the stricter step for risky calls.

`provenance.research_fetch` (default `true`) switches it off. The tools, sources and the count per origin are in `internal/taint/provenance/data/provenance.yaml`.

### Your own prompt

The host offers the `UserPromptSubmit` event. Register `zaslon hook prompt` for it in your Claude Code settings and Zaslon learns the values you type:

```json
{"hooks": {"UserPromptSubmit": [{"hooks": [{"type": "command", "command": "zaslon hook prompt"}]}]}}
```

`zaslon init` does not add it. Without it the guard cannot see your prompt, so a URL you typed that a page then repeats counts as new and costs one extra confirmation. A failure of this hook never blocks anything.

The guard also keeps the words of your prompt, as keyed fingerprints and never as text, up to `max_user_tokens` per session. A package name or a command that a page showed is not new when you typed every word of it: a pnpm version with its checksum, a package, a branch name. A command counts only when each of its words of six or more characters was typed, apart from flags and the generic words of `tokens.generic_words`. A word that is missing leaves the command a hit, and so does an unreadable record. Only the host event reaches this record, so running `zaslon hook prompt` from the agent session is denied by `selfprotect.zaslon-cli`. The limits are in `internal/taint/provenance/data/provenance.yaml`.

Subagents share these values. The state is keyed by the session id, and the hook input of a subagent call carries the session id of its parent (next to its own `agent_id`), so a URL you typed is known to every subagent of that session. The gap is the other direction: the prompt that the main agent writes for a subagent is not yours, so a URL that only the main agent put there counts as new when a page repeats it.

### Limits

Only values copied verbatim are found. A host assembled from parts, a shortened link, a different spelling or a value the agent knows from its training is not. Provenance applies only while the session is tainted, so `zaslon taint clear` also ends it. The record of a session is not pruned by `zaslon taint prune`.

## Hidden characters

Zero-width, tag, bidirectional and variation-selector characters can carry text that no reviewer sees. Zaslon treats them as a signal of untrusted content in two places:

- In tool output, each such character is replaced by a visible escape such as `[U+202E]`, the session is marked untrusted (source `hidden-text`) and the agent gets a warning. Where the host does not accept a replacement for a tool, the mark and the warning remain.
- In tool input, the session is marked before the policy runs, so the stricter tier applies to that very call.

A single variation selector after an emoji is normal and ignored. A run of two or more counts as hidden. The ranges are data in `internal/untrusted/data/patterns.yaml`.

## Detectors are signals

`zaslon scan-text` looks for things that are rarely accidental: invisible characters, bidirectional controls, instruction-like text (including inside HTML comments), markdown images with very long query strings and long base64-like blobs. It also decodes spans (base64, hex, percent encoding, HTML entities, escapes, UTF-16) and reports an instruction found inside one. It reports the kind, the line and code points, never the text, so a report cannot carry the payload further. Two rules for its use:

- No findings does not mean safe. A rephrased instruction passes.
- Findings are for a human to look at, not an automatic verdict.

Kinds and exit codes: [CLI](../reference/cli.md#scan-text).

## How this repository uses it

This repository scans new issues, comments and pull request text with `zaslon scan-text`. The scanner is always built from the default branch, so a pull request cannot change the scanner that checks it. Text reaches the scan only through environment variables, never a shell command line. A high severity finding, or a scanner error, labels the thread `needs-human-review`, and for a high severity finding the workflow also comments once, generically and without quoting the text. Low severity findings appear only in the run summary, because prose about security rules often reads like an instruction. The run summary lists kinds and lines. Do not let an agent act on a labelled thread before a human has read it.

The workflow is `.github/workflows/triage-scan.yml`.

## What this does not cover

- Instructions rephrased so that no pattern matches.
- Content the hooks never see, see [what Zaslon does not stop](what-we-do-not-stop.md).
- Text in languages or encodings the scanner does not know.
