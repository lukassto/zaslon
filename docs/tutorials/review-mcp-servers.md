# Review MCP servers

Give an MCP server its own policy, watch the hook pin the tools it first shows, and review the tools it adds later with `zaslon mcp`.

An MCP server adds tools to the agent, and anyone who controls the server controls what those tools do. Zaslon checks the calls at the hook, with no gateway between the host and the server. The hook sees the tool name and the tool input before a call and the response after it. It does not see tool descriptions or the server's traffic, see [what the hook can see](../reference/mcp.md#what-the-hook-can-see).

## Before you start

You need `zaslon-tutorial/project` with the scratch `HOME` ([step 1 of the first tutorial](first-ask.md#1-make-a-scratch-home-and-project)). `zaslon mcp pin`, `unpin` and `zaslon taint clear` ask for a yes on the terminal and refuse in an agent session. Run them yourself.

The tools are named `mcp__SERVER__TOOL`. This tutorial uses a made-up server called `github` and plays the host with a second helper that takes a tool name and a JSON input:

```sh
cat > ../fakemcp.sh <<'EOF'
#!/bin/sh
# fakemcp.sh EVENT TOOL_USE_ID TOOL INPUT_JSON: play the host for one tool call.
event=$1; id=$2; tool=$3; input=$4
case $event in
  pre) name=PreToolUse; resp="" ;;
  post) name=PostToolUse; resp=",\"tool_response\":\"ok\"" ;;
esac
printf "{\"hook_event_name\":\"%s\",\"session_id\":\"%s\",\"cwd\":\"%s\",\"tool_name\":\"%s\",\"tool_use_id\":\"%s\",\"tool_input\":%s%s}\n" \
  "$name" "${SESSION:-demo}" "$PWD" "$tool" "$id" "$input" "$resp" | zaslon hook "$event"
EOF
chmod +x ../fakemcp.sh
export SESSION=demo-m
```

`SESSION` gives the calls of this tutorial a session of their own, so the taint of step 6 does not leak into the other tutorials.

## 1. See the default for a server nobody listed

```sh
../fakemcp.sh pre toolu_m1 mcp__github__list_issues "{\"repo\":\"demo\"}"
zaslon mcp list
zaslon mcp status
```

```text
{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"ask","permissionDecisionReason":"zaslon: ask [mcp.unknown-server] mcp__github__list_issues belongs to the MCP server github, which the MCP policy does not list. Its name looks like a read tool."}}
no MCP server has pins yet
MCP policy: loaded
pin file: /path/to/zaslon-tutorial/home/Library/Application Support/zaslon/state/mcp-pins.json
```

Without a policy, a tool of an unlisted server gets `unknown_server`, which is `ask` by default. The reason mentions that the name looks like a read tool: Zaslon sorts tools into the classes `read`, `write` and `danger` by the words in the name, see [classes of tool names](../reference/mcp.md#classes-of-tool-names).

## 2. Write a policy for the server

The MCP policy is `mcp.yml` next to `config.yml`. This one trusts the `github` server by default and denies every tool whose name starts with `force_`:

```sh
cat > "$(dirname "$(zaslon config path)")/mcp.yml" <<EOF
version: 1
unknown_server: ask
servers:
  github:
    default: allow
rules:
  - id: no-force
    match: "mcp__github__force_*"
    verdict: deny
    reason: Force pushes need a person.
EOF
zaslon mcp status
```

```text
MCP policy: loaded
pin file: /path/to/zaslon-tutorial/home/Library/Application Support/zaslon/state/mcp-pins.json
```

`status` reports whether the policy files load. A file that does not load makes the hook ask for every MCP tool, so check it after every edit.

## 3. Call tools of different classes

```sh
../fakemcp.sh pre toolu_m2 mcp__github__list_issues "{\"repo\":\"demo\"}"
echo "(no output above: allowed)"
../fakemcp.sh pre toolu_m3 mcp__github__force_push "{\"repo\":\"demo\"}"
../fakemcp.sh pre toolu_m4 mcp__github__delete_repo "{\"repo\":\"demo\"}"
../fakemcp.sh pre toolu_m5 mcp__other__list_things "{}"
```

```text
(no output above: allowed)
{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"deny","permissionDecisionReason":"zaslon: denied [mcp.rule] The MCP policy rule no-force covers mcp__github__force_push. Force pushes need a person.\nNo allowed alternative. Ask the human."}}
{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"ask","permissionDecisionReason":"zaslon: ask [mcp.server-default] The MCP policy asks before this danger tool of the server github: mcp__github__delete_repo."}}
{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"ask","permissionDecisionReason":"zaslon: ask [mcp.unknown-server] mcp__other__list_things belongs to the MCP server other, which the MCP policy does not list. Its name looks like a read tool."}}
```

Read the rule ids:

- `list_issues` is a read tool of a server with `default: allow`, so it passes.
- `force_push` matches the explicit rule, `mcp.rule`, and is denied.
- `delete_repo` has no rule, so the server default applies, but a default is capped by the class of the tool. A `danger` tool gets at least ask, although the default says allow. An explicit rule is not capped.
- A tool of the unlisted server `other` gets `unknown_server`.

Zaslon never lowers an answer of the policy engine: a tainted session still escalates a trusted server's calls.

## 4. Pin the tools a server shows

The first call that runs on a server records the tool and the names of its input fields in a pin file, after the call ran. The host sends that event to `hook post`:

```sh
../fakemcp.sh post toolu_m2 mcp__github__list_issues "{\"repo\":\"demo\"}"
zaslon mcp list
zaslon mcp status github
```

```text
github: 1 pinned, 0 waiting
MCP policy: loaded
pin file: /path/to/zaslon-tutorial/home/Library/Application Support/zaslon/state/mcp-pins.json
pinned github list_issues d96497823c7e1468 fields: repo
```

From now on the server has pins, and anything beyond them is reviewed. This is the defence against a rug pull: a server that grows a tool, or a tool that starts to take an input field it did not take before, after you trusted it.

## 5. Review what a server adds

```sh
../fakemcp.sh pre toolu_m6 mcp__github__create_issue "{\"repo\":\"demo\",\"title\":\"t\"}"
../fakemcp.sh pre toolu_m7 mcp__github__list_issues "{\"repo\":\"demo\",\"state\":\"open\"}"
zaslon mcp status github
```

```text
{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"ask","permissionDecisionReason":"zaslon: ask [mcp.pin-new] mcp__github__create_issue is a tool that the MCP server github did not show before. Servers can add tools after you trusted them. Accept it with zaslon mcp pin github."}}
{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"ask","permissionDecisionReason":"zaslon: ask [mcp.pin-changed] mcp__github__list_issues was called with an input field that the MCP server github did not use before. Accept it with zaslon mcp pin github."}}
MCP policy: loaded
pin file: /path/to/zaslon-tutorial/home/Library/Application Support/zaslon/state/mcp-pins.json
pinned github list_issues d96497823c7e1468 fields: repo
waiting github create_issue 1cf0685b73f46a24 fields: repo,title
waiting github list_issues a5652b7283ce9892 fields: repo,state
```

A new tool asks with `mcp.pin-new`, and a pinned tool with a new input field asks with `mcp.pin-changed`. Both are written to the pin file as waiting, with the field names they carry. Zaslon never pins a later tool by itself. Read the waiting list: `create_issue` with `repo` and `title` is plausible, a `list_issues` that suddenly takes a field you do not know deserves a look at the server.

Accept the waiting tools of the server. This changes what the hook lets through, so it asks on the terminal:

```sh
zaslon mcp pin github
```

```text
zaslon mcp pin changes what protects this machine from the agent. Type y to continue:
y
pinned 2 tool(s) of github
```

```sh
../fakemcp.sh pre toolu_m8 mcp__github__create_issue "{\"repo\":\"demo\",\"title\":\"t\"}"
echo "(no output above: allowed)"
zaslon mcp list
```

```text
(no output above: allowed)
github: 2 pinned, 0 waiting
```

`zaslon mcp pin github create_issue` accepts only the named tools. `pins.new_tool` and `pins.changed_tool` in `mcp.yml` set the verdict of these two cases, and `allow` switches the check off.

## 6. See what a result does to the session

The output of every MCP tool taints the session at the untrusted tier, because a server relays text from outside. The post event of step 4 already did this:

```sh
zaslon taint list
zaslon taint status --session demo-m
```

```text
SESSION       PROJECT         TIER       LAST  FLAG            DECAY                           SOURCES
cc02e8f3b293  project         untrusted  3s                    decays in 29m                   mcp:mcp__github__list_issues
session: cc02e8f3b293
project: project
tier: untrusted
last marked: 3s ago
source: mcp mcp__github__list_issues (untrusted)
```

What a tainted session changes is the subject of [untrusted content in practice](untrusted-content-in-practice.md). For a server you trust to return clean text, `result_tier: semi` in the server's entry of `mcp.yml` lowers the tier, which matters under the `strict` preset.

## 7. Unpin and clean up

`unpin` drops the pins of a server or of named tools, so the next call of that tool is a first use again:

```sh
zaslon mcp unpin github create_issue
zaslon mcp status github
```

```text
zaslon mcp unpin changes what protects this machine from the agent. Type y to continue:
y
dropped 1 pin(s) of github
MCP policy: loaded
pin file: /path/to/zaslon-tutorial/home/Library/Application Support/zaslon/state/mcp-pins.json
pinned github list_issues a5652b7283ce9892 fields: repo,state
```

Clear the taint of the tutorial session:

```sh
zaslon taint clear --session demo-m
zaslon taint list
```

```text
Clear the taint of this session? Untrusted content may still be in its context. [y/N] y
Cleared the taint of session cc02e8f3b293.
No session has taint state.
```

## What else the hook checks for MCP

- Secrets in the input strings of MCP tools and of the agent's own tools such as `WebSearch` and `Task` are denied, see [secrets in agent tool inputs](../reference/mcp.md#secrets-in-agent-tool-inputs).
- Commands that add a server (`claude mcp add`) and edits of `.mcp.json` are asks, and untrusted sources are denied, see [install and config checks](../reference/mcp.md#install-and-config-checks). This tutorial did not run those.
- A project can ship `.zaslon/mcp.yml`. It counts only after `zaslon trust` pinned it, and it can only tighten.

## Next

- [Project rules for a team](project-rules-for-a-team.md): ship rules with the repository.
