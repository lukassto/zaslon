// Package provenance remembers where values came from.
//
// The taint store marks a whole session. This package goes one step further
// and follows single values: after untrusted output entered the session
// ([Tracker.Record]), the URLs, hosts, addresses, e-mail addresses, package
// names, shell command lines and start-up file paths found in it are kept as
// keyed fingerprints. Before a later call runs ([Tracker.Check]), the values
// in its arguments are looked up. A value that was copied from untrusted
// output and is new to the user's own context (not typed in the prompt, not
// in the project's lockfiles, not a well-known host) is a [Hit]. The app
// layer turns hits into a stricter verdict.
//
// # What is stored
//
// Only a fingerprint: the first bytes of an HMAC-SHA-256 over the kind and the
// value, keyed with a random per-session key. The file holds no value text, so
// reading it reveals nothing about the page that was fetched, and a value
// cannot be guessed from it without the key. It is written with mode 0600 next
// to the taint state, capped (the oldest entry is evicted first) and replaced
// atomically under the store lock.
//
// # What it does not do
//
// It finds values that are copied verbatim. A value that the agent builds
// ("evil" + ".example"), spells differently (a punycode host, a shortened
// link) or that arrives in another session is not found. It is a second net
// under the session wide taint, not a replacement for it.
//
// # User context
//
// Values the user typed are learned from the UserPromptSubmit hook event
// ([Tracker.LearnPrompt]). Without that hook registered the guard does not see
// the prompt, so a URL the user typed and that a page repeats counts as new.
// The words of the prompt are kept as well, keyed the same way and bounded. A
// package or command that untrusted output showed is not new when the user
// typed all of its significant words, see [Store.NoteTokens].
// The host of the call that fetched an output is never remembered from it,
// because the agent already talked to that host.
package provenance
