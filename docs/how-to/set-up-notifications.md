# Set up notifications

Zaslon can send a short message to your phone or a chat when an agent waits for you. The Notifications tab of the dashboard edits the file `notify.yml`. This page shows the steps. The fields, the channels, what a message holds and the limits are in [remote notifications](../reference/notify.md), and a walk-through without the dashboard is in [get notified on your phone](../tutorials/get-notified-on-your-phone.md).

## Before you start

- Start the dashboard and [allow changes](use-the-dashboard.md#allow-changes). Saving the file needs the system prompt, and the page saves by itself after your last edit.
- Decide on a channel: Telegram, ntfy, Slack, a webhook or a local command. A credential is never typed into the page. You store it in the keychain or in a file, and the page holds only the name of the entry or the path. How to store it is in [credentials](../reference/notify.md#credentials).

## Add a channel

1. Open Settings, then Notifications. The page has two parts, Channels and Rules.
2. Add a channel, pick its type and fill in the fields that the type needs, for example the server and the topic for ntfy. The topic acts like a password on a public server, so the page hides it until you press Show and never repeats it in a confirmation or a message. Add and Remove are locked until you allow changes, and Remove offers Undo for ten seconds.
3. Choose where the credential lives: the keychain or a file, and give the entry name or the path.
4. Switch the channel on. A channel that is off or that no route names receives nothing, and the page folds it into one compact row of the section "Channels that are off" until you open it.
5. Under routes, pick which channel gets which event. The events are listed in [events](../reference/notify.md#events).
6. Set the quiet hours, the rate limit and the dedupe window if you want other values than the defaults. The page shows the allowed ranges.
7. Stop editing. A moment later the page asks you to confirm the change and saves it, then says "Saved". A channel that still lacks a field is not saved, and a line under the intro says what is missing.

The page writes the file in a fixed order and checks it with the parser of `zaslon notify`, so a saved file is one that Zaslon accepts. Comments in the file are not kept. If the file changed on disk since you opened the page, the save is refused so that you do not overwrite it.

## Turn on the weekly digest

Each channel has a "Weekly digest" switch, off by default. Switch it on, pick the day and the hour in the local time of the machine, and save. The channel then gets one message a week with the counts of allowed, asked and denied calls and their change against the week before, the three rules that asked or denied most, the approvals that were created or ended, the open learn suggestions and a line on how to open the dashboard. It holds no command, path or secret, see [weekly digest](../reference/notify.md#weekly-digest).

- "Send digest now" on a saved, enabled channel sends the digest of this moment once. The weekly one still comes on schedule.
- On a terminal, `zaslon notify digest --preview` prints what the digest would say, and nothing is sent.
- The digest follows the quiet hours and the rate limit. To get it during the quiet hours, tick it under the quiet hours.
- It leaves at the first `flush` after its time. Connect `flush` as described below, or no digest arrives.

## Send a test message

Use "Send test" on a saved, enabled channel. The test message holds no event data. A failure names its kind, such as a wrong credential or a refused request, and nothing is sent to a channel that is off.

## Let something send the messages

A message leaves when `zaslon notify flush` runs. Zaslon has no background process, so connect `flush` to the host's notification hook as described in [run flush from the host](../reference/notify.md#run-flush-from-the-host).
