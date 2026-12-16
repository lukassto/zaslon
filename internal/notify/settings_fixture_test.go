package notify

// twoChannels sends asks to a phone (ntfy) and secrets to a team chat (slack).
const twoChannels = `
version: 1
channels:
  phone:
    type: ntfy
    enabled: true
    server: https://ntfy.example.org
    topic: zaslon-test
    token: {file: /home/p/ntfy.token}
  team:
    type: slack
    enabled: true
    url: {keychain: slack-hook}
routes:
  ask_waiting: {to: [phone]}
  secret_redacted: {to: [phone, team]}
  release_expiring: {to: [phone], lead: 10m}
`

// oneChannel is a single webhook.
const oneChannel = `
version: 1
channels:
  hook:
    type: webhook
    enabled: true
    url: {file: /home/p/hook.url}
routes:
  ask_waiting: {to: [hook]}
  secret_redacted: {to: [hook]}
`
