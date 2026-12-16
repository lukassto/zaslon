# Remote notifications

Zaslon can tell you on your phone or in a chat that an agent is waiting for you. The hook queues a small event, and the command `zaslon notify flush` sends it. This page describes the file `notify.yml`, the channels, what a message holds and when it is sent. For a walk-through see [get notified on your phone](../tutorials/get-notified-on-your-phone.md).

The local settings `notify.bell`, `notify.command` and `notify.on` of [config.yml](cli.md#config) are separate and keep their meaning. They run inside the hook and never touch the network. Remote notifications never read them, and turning the bell on starts no network traffic.

## Off by default

Nothing is connected until you create `notify.yml` next to `config.yml` and enable a channel in it. Without the file the hook queues nothing and writes no file. A channel with `enabled: false`, or a channel that no route names, receives nothing.

## How it works

1. The hook adds one small file to the outbox, a directory in the state directory (`notify/outbox`). That is all it does: it reads no `notify.yml`, resolves no credential and opens no connection. The packages on the hook path have no network code, and a test proves it, see [architecture](../explanation/architecture.md#the-network-precisely).
2. `zaslon notify flush` is a separate process. It reads `notify.yml`, applies the routes and the limits, reads the credential of each channel it needs and sends.
3. Something has to run `flush`. Zaslon has no background process. The usual trigger is the host's `Notification` hook, see [run flush from the host](#run-flush-from-the-host), and you can also run it by hand.

A message therefore leaves when a `flush` runs, not at the moment of the event. If nothing triggers a flush, the event waits in the outbox.

## Events

| Kind | Meaning |
|---|---|
| `ask_waiting` | A call got the verdict ask, so a person has to decide. A deny queues nothing. |
| `secret_redacted` | A secret was removed from a tool output. |
| `release_expiring` | A [scoped release](approvals.md) ends within its lead time. `flush` finds it in the approvals file and announces each release once. |

## What a message holds

A message has a title and one line: the rule id, the project name and the time. For example:

```text
Zaslon: ask waiting
rule bash.rm-rf-root, project myapp, 14:32
```

It never holds the command, a path, the text that matched, the labels of a redaction, the session id or the text of the host's own notification. The event has no field for them. The rule id must be a plain lower case identifier of at most 64 characters, and the project name is the base name of the project directory with every character outside ASCII letters, digits, dot, dash and underscore replaced by an underscore, cut to 40 characters. Both come from places that someone else may control, so anything else is dropped. The wording is fixed. A test pushes a command, a secret-shaped value and a sentence through every channel and checks that none of them arrives.

## notify.yml

```yaml
version: 1
channels:
  phone:
    type: ntfy
    enabled: true
    server: https://ntfy.example.org
    topic: zaslon-7f3k
    token: {keychain: phone}
  team:
    type: slack
    enabled: true
    url: {file: ~/.config/zaslon/slack.url}
routes:
  ask_waiting: {to: [phone], min_wait: 1m}
  secret_redacted: {to: [phone, team]}
  release_expiring: {to: [phone], lead: 10m}
quiet_hours: {from: "22:00", to: "07:00", allow: [secret_redacted]}
rate_limit: {max: 10, per: 1h}
dedupe: {window: 10m}
timeout: 5s
```

Unknown keys are errors, so a typo never falls back to a default. A problem is reported by its key path, for example `channels.phone.url: holds a secret inline`, and the value is never quoted. A broken file stops `flush`, `test` and `status` and changes no verdict, because the hook does not read it.

| Key | Meaning |
|---|---|
| `version` | Must be 1. |
| `channels.NAME` | One channel. The name holds letters, digits, dot, dash and underscore. |
| `routes.KIND` | `to` lists the channel names for an event kind. `lead` is how long before its end a release is announced, only for `release_expiring`, default 10 minutes, 1 minute to 24 hours. `min_wait` (the dashboard calls it the delay before sending) holds an `ask_waiting` event in the outbox until it is that old, 0 to 1 hour, default none. The outbox cannot tell whether the ask was answered meanwhile, so the first flush after the wait sends it, and a flush that runs earlier leaves it queued. A kind without a route is dropped at the next flush. |
| `quiet_hours` | `from` and `to` as `HH:MM` on the wall clock of the machine. The span may cross midnight. A kind outside `allow` waits in the outbox until the quiet hours end, or until it is too old. |
| `rate_limit` | At most `max` sends per channel within `per`. Default 10 per hour, `max` 1 to 1000. Events over the limit wait. |
| `dedupe` | The same kind, rule and project inside `window` is sent once. Default 10 minutes. A release announcement is never a repeat. |
| `timeout` | How long one send may take, 500 ms to 30 s, default 5 s. |

## Channels

Every channel has `type` and `enabled`. A setting that does not belong to the type is an error. `url` and `token` are [credential references](#credentials).

| Type | Settings | What is sent |
|---|---|---|
| `webhook` | `url` (required), `token`, `allow_http` | A JSON document with `kind`, `title`, `detail`, `rule`, `project`, `time` (RFC 3339, UTC) and `text`, by POST. The token goes in an `Authorization: Bearer` header. |
| `slack` | `url` (required) | The text of an incoming webhook, with `&`, `<` and `>` escaped. The webhook address is the secret. |
| `ntfy` | `server`, `topic` (required), `token`, `allow_http` | A JSON publish to the server with the topic, a title and a message. The topic travels in the body, not in the address. On a public server the topic works like a password, so choose a long random one or run your own server. |
| `telegram` | `token`, `chat_id` (required) | A `sendMessage` call of the Bot API with plain text and no parse mode. |
| `command` | `command` (required) | A local program, started without a shell. It gets the kind and the rule id as arguments and the whole message as JSON on its standard input. A non-zero exit counts as a failure. |

Addresses must use https. `http` is accepted for `localhost`, `127.0.0.1` and `::1`, and elsewhere only with `allow_http: true` for a `webhook` or `ntfy` channel. The address of a `server` may not hold a user name, a query or a fragment. Certificates are always verified, TLS 1.2 is the minimum, and a redirect is never followed, because it could carry the secret in the address to another host.

## Credentials

`notify.yml` never holds a secret. A credential is a reference, and a plain string where a reference belongs is an error:

| Reference | Meaning |
|---|---|
| `{keychain: NAME}` | The entry NAME of the service `zaslon-notify`, read with `security` on macOS and with `secret-tool` on Linux. |
| `{file: PATH}` | A file with the secret as its only line. The path is absolute or starts with `~/`. The file must not be readable by others (mode 0600), otherwise it is refused. The check is skipped on Windows, where modes carry no meaning. |

Store a secret in the keychain with the tool of the platform. Both ask for the value, so it does not appear in the process list or the shell history:

```sh
# macOS
security add-generic-password -s zaslon-notify -a phone -w
# Linux
secret-tool store --label="zaslon notify phone" service zaslon-notify account phone
```

The secret is read only when a channel sends. `zaslon notify status` reads none. The error texts and the output of every command name the channel and a failure kind, never the address, a header or the body, because Go's own network errors quote the address and the address of a Slack webhook or a Telegram bot is a secret.

## Delivery

- A failed send leaves the event in the outbox. The next `flush` tries only the channels that have not taken it. After 10 failed flushes, or after 24 hours, the event is dropped.
- A failure that repeats until you fix something (a rejected token, a missing chat, an unreadable credential) pauses the channel. A paused channel is skipped, and `zaslon notify status` says so, until `zaslon notify test CHANNEL` succeeds.
- A service that asks to slow down (status 429 with `Retry-After`) is left alone for that long.
- A request that was written but got no answer, such as a timeout, counts as delivered. A second send could duplicate the message.
- Two flushes never run at once. One that finds the lock does nothing, and a lock older than two minutes is taken over.
- The outbox holds at most 200 files of at most 2 KiB. Above that the hook drops the oldest. A file that is not a valid event is removed at the next flush, with its kind, rule id and project name checked again, so a tampered file cannot add text to a message.
- The state of `flush` (the last result of each channel, the pauses, the send times for the rate limit, what was announced) is in `state.json` next to the outbox. A damaged state file is replaced and may let one message repeat.

## Run flush from the host

Claude Code runs a `Notification` hook when it waits for you. Add an entry that runs `zaslon notify flush` for the types `permission_prompt` and `idle_prompt` to your host settings (`~/.claude/settings.json`):

```json
{
  "hooks": {
    "Notification": [
      {
        "matcher": "permission_prompt|idle_prompt",
        "hooks": [{"type": "command", "command": "/usr/local/bin/zaslon notify flush", "timeout": 30}]
      }
    ]
  }
}
```

Use the absolute path of your binary. `zaslon init` does not add this entry. The hook cannot block or decide anything, the host ignores its exit code, and `flush` does not read the text of the notification, which may contain the command. `flush` may run inside an agent session, but `test` refuses there.

## Protection of the files

`notify.yml`, the outbox and the state file are guard files: the policy treats a write by the agent as at least an ask, so an agent cannot silence the notifications, redirect them or queue fake ones. Setting up and testing a channel is yours to do.

## Limits

- The channels send, they never receive. A reply from the phone approves nothing.
- A message is sent when a `flush` runs. Without the `Notification` hook or a manual run it waits.
- A service that stores the message, such as Telegram, Slack or a public ntfy server, sees the rule id, the project name and the time. The message holds nothing else, so there is little to read, but who is asked, where and when is visible to that service.
