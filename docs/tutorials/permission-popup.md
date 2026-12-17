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
        "hooks": [{ "type": "command", "command": "zaslon popup hook", "timeout": 90 }]
      }
    ]
  }
}
```

Keep the timeout above `popup.wait_seconds`, which is 60 seconds by default. Do not add `onFailure: block`. The hook is built to fail closed: on any error, timeout or Close, it prints nothing and exits 0, and Claude Code shows its own prompt. Blocking on failure would turn a popup problem into a stopped agent.

## Optional: the event hook

A reminder window stays open after the wait, so you notice that Claude is still waiting. To close it as soon as you answer in the terminal, register `zaslon popup event` for `PreToolUse`, `PostToolUse` and `Stop`. It records that the session moved on and prints nothing.

## Answers and keys

| Answer | How |
|---|---|
| Deny | Esc, or Return (see `popup.return_answer`) |
| Allow once | Cmd-Return, or the button |
| Allow a kind of request for 1 hour | Option-1, only for simple commands |
| Allow everything in the project | Click only, no key |

Clicks and keys count only after a short arming delay (600 ms), so a keystroke you were typing elsewhere cannot answer by mistake. A click must start and end on the same button.

After the wait the window turns into a reminder with no answer buttons. It closes when the session continues, after 10 minutes, or on Close, Esc or Return.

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

## Customise

Put a `tokens.toml` (colours and sizes) next to `config.toml`, and set timings and limits in `config.toml`. Unknown keys are errors and `zaslon popup doctor` reports them. The reference is in [the CLI reference](../reference/cli.md#popup).
