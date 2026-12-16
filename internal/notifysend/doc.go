// Package notifysend is the only network code of the notifications. It
// implements [notify.Transport] with net/http and nothing else: the channels,
// the routes and the secrets live in internal/notify, which has no network
// import. Like internal/update, this package is outside the hook path, and the
// architecture test keeps the hook from reaching it.
//
// The transport sends exactly the request it is given. It speaks TLS 1.2 or
// newer, refuses plain http except for a name on this machine or when the
// request allows it, never follows a redirect (a redirect could carry the
// secret in the address to another host), does not read the answer and never
// returns an error that holds the address, a header or the body. The address
// of a Slack webhook or a Telegram bot is a secret, and Go's own errors quote it.
package notifysend
