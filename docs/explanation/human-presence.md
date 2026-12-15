# Proof of human presence

A command that creates an approval or weakens the guard must come from a person. For a long time Zaslon decided that from an environment variable such as `CLAUDECODE`, and from the flag `--ui-confirmed` of an approval client. Any process of the same user can clear a variable or pass a flag. An agent can write a script file that contains `env -u CLAUDECODE zaslon allow --dir ~ --for 24h --ui-confirmed` and run it. The hook sees the command that starts the script, not the script, so it cannot stop it.

## What the proof is

The command now asks for something a script cannot produce. The providers are data in `internal/presence/data/presence.yaml` and are tried in order:

| Provider | System | Strength | How it works |
|---|---|---|---|
| `localauth` | macOS | strong | A LocalAuthentication sheet with `LAPolicyDeviceOwnerAuthentication`: Touch ID, or the account password where Touch ID is missing. |
| `polkit` | Linux | strong | `pkcheck --allow-user-interaction` for one polkit action, answered by the authentication agent of the login session. |
| `terminal` | all | weak | The yes on `/dev/tty` that the command asked a moment ago. It needs a controlling terminal. It counts only where no strong provider exists. |

The possession factor, when enabled, counts as a strong proof for a command typed on a terminal. A script can open a pseudo terminal and type the yes, so the plain yes is not a proof on a machine that can show a strong prompt: on macOS the terminal command always needs Touch ID or the password, and on Linux it needs polkit when `pkcheck` is installed. The exception is polkit without a running authentication agent, where nobody can be asked and the yes counts. `zaslon doctor` warns when only the yes is left, and says to enable the possession factor or install polkit with an agent. A provider that cannot work (no screen, no agent, no tool) falls through to the next. A person who declines or lets the prompt time out ends the check, so a second provider never asks again. When none can answer, the command refuses and changes nothing. An approval client, which has no terminal, accepts strong providers only.

## Why a script cannot answer

On macOS the sheet is shown by the login session and answered with the finger or the password. The command reads the result from the output of its own child process, which the agent cannot write to. The text names the action, for example `Zaslon: release /work/proj for 4h`.

A process without a controlling terminal cannot open `/dev/tty`. This was checked on the Bash tool of Claude Code: the shell has no terminal (`ps` shows `??`), and opening `/dev/tty` fails with `Device not configured`. So `zaslon allow` typed in an agent call has nowhere to ask, with or without the markers.

The macOS provider needs no cgo and no helper app. It starts `/usr/bin/osascript -l JavaScript` with an empty environment and calls `LAContext` through the Objective-C bridge. Checked on a Mac: the bridge loads from a process without a window (`canEvaluatePolicy` answers), and JavaScript functions work as the reply block of an asynchronous call, so the script waits in the run loop for the reply and ends it after `timeout`. What could not be checked without a person is the sheet itself: Touch ID and the password entry need a click or a finger, and the tests use a fake for that reason.

On Linux the polkit dialog shows the wording of the polkit action and not the text of ours, because polkit takes messages only from installed action files. The audit log keeps the action. Windows has the terminal provider only.

## The grace window

Asking for Touch ID on every approval is tiresome, so a strong proof stays good for 5 minutes (at most 15). It is bound to who gave it:

- On a terminal, to the controlling terminal, its session, the user and the boot, like `tty_tickets` of sudo. The Bash tool of an agent has none of them.
- For an approval client, to a token that the client keeps in memory and passes through an inherited descriptor (`--grace-fd`). The record on disk holds the hash only.

A window never grows by use, a weak proof never opens one, and the managed file can shorten or disable it. The record file is guard state, like `auth.json`.

## Configuration

`presence.required` is true. The managed config file alone can change the section (`required`, `grace`, `terminal_strength`, `ui_strength`), because a user file can be rewritten by a script. A user file that holds the section does not load, and a config that does not load leaves the strict defaults.

## What remains

- An administrator who sets `presence: {required: false}` has switched the proof off. That is the intent.
- An agent with accessibility or screen-control permissions can click a system sheet. It still needs the finger or the password for the sheet to accept.
- Where no strong provider exists (Windows, Linux without polkit or without an agent), a script that opens a pseudo terminal can type the yes of a terminal command. The possession factor stops it. An approval client never accepts the yes. On macOS a headless session, such as a login over ssh, cannot show the sheet, so terminal commands refuse there until an administrator sets `terminal_strength: weak`.
- The grace record is a file of the same user. A script that forges one needs a terminal binding it controls, so it gains nothing beyond what a pseudo terminal already gives, but where the proof is strong a forged record is a way past the prompt. Keep the possession factor on where that matters.
- A user who approves a prompt without reading the action approves what the agent provoked.
- Linux needs a running authentication agent and polkit. Without them the terminal provider is all that is left.

See also [the approval client channel](threat-model.md#the-approval-client-channel) and [what Zaslon does not stop](what-we-do-not-stop.md).
