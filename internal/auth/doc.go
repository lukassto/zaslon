// Package auth is the possession factor for weakening commands: a one-time
// code (TOTP, RFC 6238) or a local passphrase that only the person holds. It
// is checked by the CLI next to the terminal confirmation, never by the hook.
//
// The factor stops an agent that drives the terminal (a pty it spawns, tmux
// send-keys, expect) from answering the confirmation, because the agent does
// not know the code. It does not stop an attacker who can read the OS keychain
// or the state files, or who has root.
package auth
