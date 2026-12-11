// Package presence proves that a person is at the machine before a command
// creates an approval or weakens the guard.
//
// Whether the caller is a person used to be read from environment variables
// and flags, which any process of the same user can set or clear, for example
// from a script file that the hook never sees. A proof has to come from
// something such a process cannot produce: a system prompt that the login
// session shows and only the account owner answers (Touch ID or the account
// password through LocalAuthentication, polkit), a code the person holds
// (the possession factor, handled by the CLI), or an answer on the controlling
// terminal. The providers are tried in the order of data/presence.yaml. A
// provider that cannot work falls through to the next one, a person who says
// no ends the check, and a check that no provider can answer fails: the
// strict side is a refusal, never an allow.
package presence
