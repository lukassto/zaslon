# What Zaslon does not stop

The honest list of gaps. It is kept in sync with the `known_gap` entries of the bypass corpus.

Zaslon reduces risk. It is not a security boundary against a determined attacker. If something is not on this list and Zaslon misses it, that is a bug: please file a [bypass report](../../.github/ISSUE_TEMPLATE/bypass.yml).

## Gaps by design

| Gap | Why |
|---|---|
| Programs that an option starts through a table the guard does not list, a sed script read from a file (`sed -f`), and code of an editor scripting language | The guard follows the options of [a fixed table](../reference/policy.md#options-that-run-programs) and the sed scripts given on the command line. Anything else is an ordinary argument. |
| Backdoors that live only in code the agent writes and a human then runs | The guard sees tool calls, not intent. Review what the agent changed. |
| Exfiltration through channels you allowed, for example `git push` to a repository the agent may write to | Allowed means allowed. Scope credentials narrowly. |
| Anything the hooks never see, such as `@file` content inlined by the host and text you paste | No tool call happens, so no hook runs. Redaction in tool output cannot reach it either. |
| Telemetry copies of tool output | A redactor replaces what the agent sees. The host may record the original before the hook runs. As of December 2026 Claude Code documents this for its tracing and analytics. |
| Social engineering of the human who answers the prompt | A clear prompt helps, but a person can still click yes. |
| The first call in a hostile repository, before any taint state exists | Taint starts when untrusted content enters the session, and some content (the repository itself) is there from the start. |
| Encodings beyond the decoders, nesting deeper than two layers, reversed text that is also encoded, ciphers such as ROT13, and spans beyond the decode size caps | The decoders are bounded and only undo common forms, see [redaction](redaction.md#what-is-not-decoded). |
| A secret the agent read, split over several calls or transformed before it is sent | The session fingerprints match exact values and their common encodings, see [session secret fingerprints](session-secret-fingerprints.md#what-it-does-not-stop). |
| A tool description that changes after you trusted an MCP server, and tool names that lie about what they do | The hook sees tool names and inputs, not descriptions or schemas. Pins notice a new tool or a new input field only when it is called, and the read, write or danger class comes from the name. See [MCP and agent tool checks](../reference/mcp.md#what-the-hook-can-see). |
| An MCP server that is added by a shell command Zaslon cannot read, or a config file written through the shell | The install checks look at `claude mcp add` and at edits of known config files, not at every way to write a file. |
| Adaptive attackers who read the public rules | The rules and corpus are public on purpose. The defence is rules over resolved structure and the human prompt, not secrecy. |
| A program that interpreter code starts with `os.execv`, `os.spawn*` or `pty.spawn` | The shell-out rule looks for the usual calls that run a program (`os.system`, `subprocess`, `child_process`, backticks, `system(`). Code is not parsed and string literals are masked before the call patterns run, so a call outside that list is not seen. Keep untrusted code out of heredocs and one-liners, or read it before it runs. |
| A write to a guarded file or directory from code that builds the path inside an interpreter, and a relative path after a `cd` to a directory that is a variable | The guard rules judge the paths that the shell analysis and the tool call show. A computed path is not a literal. The location of such a command is unknown, so a scope applies, but a relative path cannot be resolved. Keep files that grant a relaxation out of directories the agent works in. |
| A `zaslon learn` flag that interpreter code builds from pieces (`'--app'+'ly'`) | The rule that denies `learn --apply` in interpreter code and in a shell string reads the text of the code, so a flag that only exists at run time is not seen. The call still asks, because it starts a program. |
| A `zaslon allow` flag that interpreter code builds from pieces (`'--di'+'r'`) | The rules that deny `allow` with a release or approval flag in interpreter code and in a shell string read the text of the code, so a flag that only exists at run time is not seen. The call still asks, because it starts a program. No approval or release lowers that ask: a call that runs the binary in any form, that runs code from its command line, whose command word is computed, or that matched a rule of the guard keeps its verdict. What remains is a script file that you or the agent wrote earlier: its text is not on the command line, so Zaslon cannot read it. The command itself no longer relies on environment markers: it refuses without a [proof of human presence](human-presence.md) that a script cannot give. |
| A credential read from interpreter code whose path is built at run time (`os.path.join(home, ".aws", "credentials")`) | The guard reads string arguments of file calls, see [which arguments count](../reference/policy.md#which-arguments-count-as-a-credential-read). |
| A person who turns the proof off, a system prompt that something else answers, and a pseudo terminal | An administrator can set `presence: {required: false}` in the managed file. An agent with accessibility permissions can click a system dialog, and one with the account password can type it. Where no strong prompt exists (Windows, Linux without polkit or an agent), a script that opens its own pseudo terminal can type the yes of a command typed on a terminal, which is why the possession factor exists and `zaslon doctor` warns. See [what remains](human-presence.md#what-remains). |
| Tools that do not run through the host's hooks | Some host tool paths bypass hooks. Codex documents hooks as a guardrail, not a complete enforcement boundary. |
| A copy of `zaslon-ui` under another name, and a host for the dashboard port written as a decimal or hex number (`2130706433`, `0x7f000001`) or built by a substitution | The dashboard rules name the program and the usual spellings of `127.0.0.1` in the port range. A renamed copy and the other spellings are not named. The real barrier is the session cookie together with the session key, see [the security of the dashboard](dashboard-security.md). |
| Processes the agent starts that outlive the call | A background process can act after the hook returned. A sandbox contains this better. |
| Other variables in the `env` block of a settings file, such as `HOME`, `XDG_STATE_HOME` or `PATH` | The hook ignores `ZASLON_*` variables, see [environment variables and the hook](threat-model.md#environment-variables-and-the-hook), but it cannot judge every variable. `HOME` and `XDG_STATE_HOME` move where the hook finds its default state. `zaslon doctor` warns when an `env` block sets them. Review the `env` block of a repository before you trust it. |
| A host that fails open | If the host ignores a hook failure, the call proceeds. See [how it works](how-it-works.md#fail-closed-to-the-human). |

What Zaslon does not replace (sandbox, narrow credentials, review, backups) is in [how Zaslon differs](comparison.md#what-zaslon-does-not-replace).

## Verified on

2026-12-01: <https://code.claude.com/docs/en/hooks> (tool output replacement happens after the tool ran; telemetry captures the original output) and the Codex hooks documentation at <https://learn.chatgpt.com/docs/hooks> (hooks are "a useful guardrail, not a complete enforcement boundary"; hosted tools such as web search are not covered).
