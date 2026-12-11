// Package notify carries events from the hook to a person's phone or chat.
//
// The hook only appends an [Event] to a small outbox directory ([Outbox.Add]).
// It never reads notify.yml, never resolves a credential and never opens a
// connection: this package has no network import, and the architecture test
// keeps it that way because it is on the hook path. A separate process,
// `zaslon notify flush`, reads the outbox, applies the routes of notify.yml
// ([Settings]) and sends through [Channel] values. The bytes leave the machine
// through a [Transport] that the composition root injects (internal/notifysend
// holds the only implementation that touches the network).
//
// # What a message can say
//
// An [Event] has no free text. Its kind comes from a closed set, its rule id
// and project name pass a character filter, and the message is rendered from
// fixed templates. Nothing the agent or a tool wrote can reach a message: not
// the command, not a path, not the text of a match, not the host's own
// notification text.
//
// # Credentials
//
// notify.yml never holds a secret. A credential is a reference, either a
// keychain entry or a file with mode 0600 ([CredRef]), and an inline value is
// a configuration error. A secret is resolved only when a channel sends, and
// no error text of this package contains one.
package notify
