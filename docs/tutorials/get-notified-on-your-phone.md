# Get notified on your phone

Zaslon asks you before a risky call runs. If you are away from the screen, the agent waits. In this tutorial you send a message to your phone when that happens, with Telegram or with ntfy. Nothing is sent until you create the file and enable a channel. The full reference is [remote notifications](../reference/notify.md).

You need the `zaslon` binary with the hooks installed (see [getting started](getting-started.md)) and a phone with Telegram or the ntfy app.

## What gets sent

A message says that an ask is waiting, which rule asked, which project and when. It never holds the command or any text from the session.

```text
Zaslon: ask waiting
rule bash.rm-rf-root, project myapp, 14:32
```

## Option 1: Telegram

1. In Telegram, open the chat with `@BotFather`, send `/newbot` and follow the questions. BotFather answers with a token.
2. Open a chat with your new bot and send it any message, for example `/start`.
3. Find your chat id. Open `https://api.telegram.org/bot<TOKEN>/getUpdates` in a browser, with your token in place of `<TOKEN>`. The answer contains `"chat":{"id":123456789,...}`. The number is your chat id. Keep the token out of screenshots and chats: whoever has it controls the bot.
4. Store the token in the keychain. The tool asks for the value:

   ```sh
   # macOS
   security add-generic-password -s zaslon-notify -a telegram -w
   # Linux
   secret-tool store --label="zaslon notify telegram" service zaslon-notify account telegram
   ```

5. Create `notify.yml` in the folder of your `config.yml` (run `zaslon config` to see where it is):

   ```yaml
   version: 1
   channels:
     phone:
       type: telegram
       enabled: true
       token: {keychain: telegram}
       chat_id: "123456789"
   routes:
     ask_waiting: {to: [phone]}
   ```

## Option 2: ntfy

1. Install the ntfy app on your phone. Choose a server: your own, or the public `https://ntfy.sh`. On a public server the topic name is the only secret, so pick a long random one, for example the output of `openssl rand -hex 12` after `zaslon-`.
2. In the app, subscribe to that topic.
3. Create `notify.yml` in the folder of your `config.yml`:

   ```yaml
   version: 1
   channels:
     phone:
       type: ntfy
       enabled: true
       server: https://ntfy.sh
       topic: zaslon-0123456789abcdef01234567
   routes:
     ask_waiting: {to: [phone]}
   ```

   A server with access control needs a token. Store it in the keychain as above and add `token: {keychain: ntfy}` to the channel.

## Check it

Send the fixed test message:

```sh
zaslon notify test phone
```

The phone shows "Zaslon: test message". The command prints what went wrong when it did not, for example that the credential is wrong. Then look at the whole picture:

```sh
zaslon notify status
```

## Let the host trigger it

Zaslon has no background process, so a message leaves when `zaslon notify flush` runs. Claude Code runs a `Notification` hook when it waits for you. Add this entry to `~/.claude/settings.json`, with the absolute path of your binary:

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

Now an ask that waits for you reaches your phone when the prompt appears. You can also run `zaslon notify flush` yourself at any time.

## Try it

Ask Claude Code to run a command that Zaslon asks about, such as `git push --force`. Leave the prompt open. A message arrives on your phone. If it does not, run `zaslon notify status`: it shows how many events are queued and whether the channel is paused.

## Quiet hours and other settings

Add `quiet_hours`, `rate_limit` or a second route to `notify.yml`. The reference lists every key. A secret never belongs in the file itself: a plain value where a credential belongs is an error.
