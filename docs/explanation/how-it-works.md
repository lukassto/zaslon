# How it works

The flow of a tool call and why every failure ends at the human.

## The idea

A few agent actions are hard to undo or leak something: deleting a database, force-pushing, reading `~/.aws/credentials`, piping a download into a shell. Zaslon is the point where those actions pause and a human answers. It is a hook, the program a host starts before and after each tool call.

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="../../assets/how-it-works-dark.svg">
    <img src="../../assets/how-it-works-light.svg" alt="Flow of one tool call: the agent asks the host to run a tool, the host calls the Zaslon hook, which parses the input and applies policy and session taint to reach a verdict. Allow runs the tool, ask lets you decide, deny blocks it and tells the agent why. Tool output passes the redactor before it returns to the agent. Every error ends at ask." width="880">
  </picture>
</p>

## Flow of one call

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="../../assets/flow-sequence-dark.svg">
  <img src="../../assets/flow-sequence-light.svg" alt="Sequence of one tool call between agent, host, Zaslon and you. The agent wants to run a tool. The host sends Zaslon a PreToolUse event with tool name and input. Zaslon parses the input and evaluates rules and session state. If the verdict is allow, Zaslon answers allow. If it is ask, Zaslon answers ask with a reason, the host shows a prompt and you answer yes or no. If it is deny, Zaslon answers deny with a reason. The host runs the tool if permitted and sends a PostToolUse event with the output. Zaslon returns the output with secrets masked, and the host gives the tool result to the agent.">
</picture>

The names follow Claude Code's hook events. Other hosts differ, see [verdicts](../reference/verdicts.md).

## Stages

1. **Adapter.** Reads the host's JSON event, normalises it to one internal request and writes the host's response format. The adapter for Claude Code is the only one.
2. **Parser.** Shell commands are parsed into a syntax tree with `mvdan.cc/sh`, so pipes, subshells, `bash -c`, command substitution and redirections are structure, not a string to pattern-match. Anything the parser cannot resolve, such as a command assembled from a variable, becomes "ask".
3. **Policy.** Rules look at the resolved structure plus the session state and produce a verdict. The strictest matching verdict wins. See the [policy format](../reference/policy.md). Whether a rule denies or asks follows one question: has the action any use in an agent session, see [what is denied and what is asked](../reference/policy.md#what-is-denied-and-what-is-asked). Running as root makes the policy stricter, see [running as root](../reference/policy.md#running-as-root).
4. **Prompt.** For "ask", the host shows the parsed intent, the rule id, the agent type when a subagent asks, the agent's `# reason:` comment labelled as claimed by the agent and unverified (or the note that none was given), and the exact command.
5. **Redactor.** After the tool ran, secrets in the output are replaced by typed placeholders such as `[REDACTED:AWS access key]` before the agent sees them. A secret that was encoded to hide it is found too, see [decoding before the scan](redaction.md). Hidden and bidirectional characters in the output are replaced by visible escapes such as `[U+202E]`.
6. **Session state.** Content from the web, MCP servers and issues taints the session and tightens the policy. See [untrusted content](untrusted-content.md).

## Quick reject

Before a command is parsed, a scan of its bytes decides whether any rule can match it. The scan allocates nothing. It lets a line skip the analysis only when every byte is in a small alphabet (lower-case letters, digits, space, `-`, `_`, `=`, `,`, `:` and the separators `|`, `&`, `;`), every command word is on a short list of harmless words (`pwd`, `date`, `sleep` and a few more), and no word is a command, wrapper, pipeline source or sink that any loaded rule names, built-in or from a policy file. Everything else goes to the full analysis: any `$`, backtick, quote, `<<`, `<(`, slash, dot, upper-case letter or new line, and every word such as `eval` or `source`, because none of them is in the alphabet or on the list. A line whose operators bash would reject, such as a leading, doubled or dangling `&`, `;`, `&&`, `||` or `|`, goes to the full analysis too, where the parser marks it unparseable and the line is asked about. A rule that selects lines by flags or words alone, with no command, switches the scan off. The settings are the `quick_reject` block of `internal/policy/data/defaults.yaml`. A test checks that the first match example of every built-in rule passes the scan, so no rule can become unreachable, and another that the development corpora give the same verdicts with the scan on and off.

## Decision model

The verdicts (allow, ask, deny, defer) are defined in [verdicts](../reference/verdicts.md). Two rules shape them:

- **Ask is the default for risky and unclear.** A guard that blocks too often gets switched off, and a blocked agent tends to rewrite the command until it passes. A guard that cannot parse its input has only two bad options left, a silent allow that looks like protection or a block that may be wrong. So the prompt shows the parsed intent, the rule and the agent's reason marked as unverified, and a person decides. Hard deny is kept for a small set of rules and for policy a person sets.
- **Secrets ask, the guard's own files deny.** A project `.env` is sometimes read for a good reason, so reading it asks. Private keys and cloud credentials are denied, see [policy](../reference/policy.md). Writing to the guard's own files (hook entries, policy, settings, agent instruction files) is denied without a prompt, because an agent that can edit them can switch the guard off, and a prompt for that could be clicked through by habit.
- **Allow never widens what the host already restricts.** In Claude Code, a hook's allow does not override the user's own deny and ask rules (as of December 2026).

If you are an agent running under Zaslon, see [Zaslon for coding agents](../agents/README.md).

## Fail closed to the human

A guard that fails open is worse than no guard, because it looks like protection.

- Every internal error, panic, timeout, oversized input or unparseable input returns "ask" (or the strictest verdict the host honours), never allow.
- The hook catches its own failures and still answers. In Claude Code a hook that crashes or exits with a code other than 0 or 2 is a non-blocking error and the tool call proceeds. Exit code 2 blocks. Setting `onFailure` to `block` on the hook (Claude Code 2.1.295 or later) makes failures block too, and `zaslon init` sets it.
- A config file that cannot be loaded makes every pre call ask. A post call still redacts tool output, with the built-in defaults only and nothing from the broken file.
- A host that cannot ask gets deny for what would have been ask, see [verdicts](../reference/verdicts.md#mapping-to-hosts).

Zaslon is deterministic (no model decides), local (no network code in the hot path) and fast to start, hence a single static Go binary. The host starts one hook process per tool call, so start-up time is part of every call. Go's `regexp` package matches in linear time, which suits a redactor that scans untrusted output, and `mvdan.cc/sh` gives a mature shell parser.

## Verified on

2026-12-01, Claude Code hooks reference: <https://code.claude.com/docs/en/hooks>. Checked: exit codes 0, 2 and others; `onFailure` (`continue`, `block`, 2.1.295 or later); PreToolUse `permissionDecision` values and precedence `deny > defer > ask > allow`; "deny and ask rules are still evaluated regardless of what the hook returns". Hook behaviour changes between releases, so recheck before relying on details.

## Same command, different session

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="../../assets/taint-escalation-dark.svg">
    <img src="../../assets/taint-escalation-light.svg" alt="Same command, different session. In a clean session the command `cat .env` is ask. After the agent read a web page, the session is tainted and the same command is deny. A web fetch taints the session. Text from outside can steer the agent, so while a session is tainted, risky calls get one step stricter, and only a human action clears the taint." width="880">
  </picture>
</p>

In a clean session `cat .env` is ask. After the agent has read a web page, the session is tainted and the same command is deny, and so is uploading a file to a new host. A web fetch taints the session. Text from outside can steer the agent, so while a session is tainted, risky calls get one step stricter, and only a human action clears the taint, nothing the agent says. Why taint exists and how it is cleared: [untrusted content](untrusted-content.md). The credential and upload rules: [policy](../reference/policy.md).

## Where failures end

Watch where every failure path ends. Inside the hook they all converge on ask, and the lower lanes show why the host setting still matters when the hook process itself dies. The diagram starts when the page loads and repeats, and with reduced motion in your system settings it shows the finished picture. Details: [fail closed to the human](#fail-closed-to-the-human) and [verdicts](../reference/verdicts.md#mapping-to-hosts).

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="../../assets/fail-closed-dark.svg">
    <img src="../../assets/fail-closed-light.svg" alt="Failure paths of one hook call. A crash or panic, a timeout, unparseable input, oversized input and a command the parser cannot resolve all end at ask, where a human decides. If the hook process itself dies, the host decides: by default the tool call proceeds, which is fail open. With onFailure set to block in Claude Code 2.1.295 or later, the call is blocked, and `zaslon init` sets it." width="880">
  </picture>
</p>
