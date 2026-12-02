// Package rulestore keeps the installed rules bundle in the state directory:
// the current archive, the previous one for rollback and a small state file.
//
// It reads and writes files only. Downloading and verifying a release belongs
// to internal/update, the hook path never fetches anything and reads the store
// through [Store.Load] alone. A bundle that is damaged, does not match its
// recorded hash or does not fit the running binary is reported as an error
// and the caller falls back to the built-in rules.
package rulestore
