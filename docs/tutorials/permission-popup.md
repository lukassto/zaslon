# The permission popup

On macOS, Zaslon can show a window when Claude Code asks for permission. You see what the agent wants to run, the reason it gave, and a few checks. You answer with a click or a key. This page sets it up.

## What you need

- macOS with `/usr/bin/osascript`. The popup does not run elsewhere.
- The `zaslon` binary on your path.

Check the popup without opening a window:

```sh
zaslon popup doctor
```

The check builds every view of the window in a dry run and reports problems with the state directory, the tokens and the script. Add `--sound` to play the sound once:

```sh
zaslon popup doctor --sound
```

## Register the hook yourself

Zaslon does not edit your Claude settings for the popup. Add a `PermissionRequest` entry to your Claude Code settings:

```json
{
  "hooks": {
    "PermissionRequest": [
      {
        "matcher": "*",
        "hooks": [{ "type": "command", "command": "zaslon popup hook", "timeout": 330 }]
      }
    ]
  }
}
```

The hook first waits at most `popup.start_wait_seconds` (15 by default) for the window to come up. If it does not, for example because the display was asleep, the hook gives up at once and Claude Code shows its own prompt. Time the Mac spends asleep does not count towards the wait.

The reminder is the same window, drawn when the wait ends, and it does not depend on the hook: the hook answers and ends, and the window stays until you close it, the tool call ran or the turn ended.

Keep the timeout above `popup.wait_seconds` plus `popup.first_line_grace_seconds` plus `popup.hook_timeout_margin_seconds`. They are 300, 5 and 10 seconds by default, so 330 leaves a margin and the hook is never cut off while the window still waits. Zaslon reads the timeout of this entry from your Claude settings. If it is shorter, the window waits only the timeout minus the margin (80 s for a timeout of 90), so the reminder still comes up before Claude Code ends the hook and shows its own prompt. `zaslon popup doctor` reports a timeout that is too short for `wait_seconds`, and the fix is a larger `timeout` here or a lower `popup.wait_seconds`. `zaslon init` does not write this entry, so the value is yours to keep in step. Do not add `onFailure: block`. The hook is built to fail closed: on any error, timeout or Close, it prints nothing and exits 0, and Claude Code shows its own prompt. Blocking on failure would turn a popup problem into a stopped agent.

## Optional: the event hook

A reminder window stays open after the wait, so you notice that Claude is still waiting. By default it has no time limit (`popup.reminder_max_minutes = 0`), so without the event hook it stays until you close it. To close it as soon as you answer in the terminal, register `zaslon popup event` for `PreToolUse`, `PostToolUse` and `Stop`. It prints nothing. The end of a tool call closes the reminder of that call only, and `Stop` closes every reminder of the session, so a parallel request that still waits keeps its window.

## Answers and keys

| Answer | How |
|---|---|
| Deny | Esc |
| Allow once | Cmd-Return, or the button |
| Allow a kind of request for 1 hour | Option-1, only for simple commands |
| Allow everything in the project | Click only, no key |

The project is the git root of the session's working directory. Allowing everything in a project also covers the folders and repositories inside it, such as a nested repository or a worktree, so they do not ask again. Your home folder and the root of the file system never cover the projects below them.

Return answers nothing by default, so a Return typed as "fine" or meant for another window cannot deny or allow. `popup.return_answer` makes it deny (`"deny"`) or allow once (`"once"`).

Clicks and keys count only after a short arming delay (700 ms), so a keystroke you were typing elsewhere cannot answer by mistake. During it Allow once is muted and a thin Orchid line draws once around its outline, then the button fills in; an early click or key only makes the button pulse. A click must start and end on the same button.

While the window waits, the footer counts down the time left as minutes and seconds, for example "No answer in 4:59: Claude Code also asks in VS Code." The chip stays "Needs you". Set `popup.countdown` to `"last"` to show the fixed sentence ("No answer in 5 min: ...") until the last seconds, or to `"off"` to never count.

After the wait the window turns into a reminder with no answer buttons, and the hook hands over to Claude Code's own prompt. The reminder never answers the request. It closes when the session continues, on Close, or on Esc. Set `popup.reminder = false` to close the window when the wait ends instead. Set `popup.reminder_max_minutes` above 0 to close the reminder by itself after that many minutes.

## Long commands

A command of four lines or more is shown as a review. The code box starts with one line that says what the command does, for example "python3 inline script (7 lines) · may write ~/.claude/settings.json", and the steps that deserve attention are in semibold. It is built from the same shell analysis as the summary in the host's own dialog, so the two never describe a command differently. Under it the box shows only the lines that matter, and a comment line such as `# 7 more lines` stands where lines are left out. What matters is a step that deletes, rewrites history, writes a sensitive path, uploads, pipes into a shell or switches a check off (`SKIP=prettier`, `--no-verify`, `--force`), and in an inline script the lines that write a file or start another program.

"Show all (N lines)" under the box opens every line of the command, exactly as written, and "Show less" folds it again. The link works at any time, also during the arming delay, because it only changes what is shown. Short commands are shown as they are, without a summary.

The summary only helps you read. If the command cannot be read as a whole, if the text was cut in the middle for its length, or if anything fails, the window shows the plain box with the whole command and no summary. The header is built from the command with its secrets replaced. Set `display.command = "full"` to turn the summary off, or `"both"` to open the box from the start, see [the CLI reference](../reference/cli.md#popup).

## Several requests at once

When parallel tool calls or subagents ask at the same time, every request gets its own window, and each further window lies a little down and to the right of the one before, so you see all of them. Answer each one. A window that nobody answers turns into a reminder after the wait, and the host then asks itself. A background subagent cannot show a prompt, so Claude Code reports that call as denied.

To find out later why a call was denied, run `zaslon popup doctor`. It lists the newest runs with their reason and behavior. `fallback` means the popup gave no answer.

## Open the waiting session

With `popup.open_session = true` (the default) the reminder has a second button, Cmd-Return, next to Close. The hook decides what it does from the hook input and its own environment, and the window only runs what the hook prepared, after a click or key that counts (the arming delay applies). The programs run without a shell, from absolute paths, and every value they receive is checked first: session ids allow only letters, digits and hyphens, pane numbers only digits, and the working directory must be an absolute path without control characters. A value that fails the check removes the exact action, and the reminder falls back to opening only the app or to OK.

| Host | Button | What it does |
|---|---|---|
| VS Code | Open VS Code | Raises the window that has the session's folder open. That window is the session's own, so its Claude Code panel is right there. The extension's link to a session is off by default: VS Code gives a link to the window it knows as active, which a raised window only becomes a moment later, so the link can reach another window and open a stray new session there. To get it anyway, put `vscode_session` first in `hosts.apps.vscode.actions`; it waits one second after raising the window. VS Code then asks once whether the extension may open the link; choose "Do not ask again for this extension" to end the question. |
| iTerm2 | Open session | Selects the session with the unique id of `ITERM_SESSION_ID`. |
| WezTerm | Open session | Activates the pane with `wezterm cli`, when wezterm is at a configured absolute path, then brings the app forward. Otherwise Open WezTerm. |
| Cursor, Windsurf, VS Code Insiders, VSCodium | Open Cursor and so on | Raises the project window. The URI scheme of their extension is not confirmed, so there is no exact session. |
| Terminal, Ghostty, kitty, Hermes, Claude Desktop | Open Terminal and so on | Brings the app forward. |
| Unknown host, or `open_session = false` | OK | Closes the reminder. Return and Esc both work. |

The hosts are rows in the `[hosts]` tables of `config.toml`: how each one is recognised from environment variables such as `TERM_PROGRAM`, `CLAUDE_CODE_ENTRYPOINT` and `__CFBundleIdentifier`, its name for the title, and the actions to offer. A new app or a changed action needs no code, see [the CLI reference](../reference/cli.md#popup).

## Time permissions

A 1 hour or project permission lets the popup answer matching requests without a window. List and end them:

```sh
zaslon popup windows list
zaslon popup windows revoke ID
zaslon popup windows revoke-all
```

## Learn suggestions

The window can offer a suggestion from `zaslon learn` for requests you allowed before. It is off by default. To turn it on, create `config.toml` in the popup state directory (`<config dir>/popup`):

```toml
[learn]
enabled = true
```

Applying a suggestion in the window runs `zaslon learn --apply` with the confirmation you gave in the window. Subagent requests never get a suggestion.

## Notifications with the Zaslon icon

When you allow a window or a whole project, the popup can post a short banner. By default that banner comes from `osascript`, so macOS shows the Script Editor icon. To show the Zaslon icon instead, build the helper once:

```sh
zaslon popup notifier install
```

This compiles `~/Applications/Zaslon.app` on your Mac and signs it ad hoc. It needs no Apple Developer account, and nothing leaves your machine. The helper starts for one notification and quits again. It is no background service and no login item. The first banner can ask once for permission, answer it in System Settings, Notifications, Zaslon. `zaslon popup doctor` shows whether the helper is installed. If it is missing or a launch fails, the popup falls back to `osascript`, so you never lose a banner. `zaslon popup notifier remove` deletes it. The selfprotect rules stop an agent from writing the app or running these two commands, so only you change it. Run `install` again after a Zaslon update that changes the icon.

## Customise

Put a `tokens.toml` (colours and sizes) next to `config.toml`, and set timings and limits in `config.toml`. Unknown keys are errors and `zaslon popup doctor` reports them. The reference is in [the CLI reference](../reference/cli.md#popup).
