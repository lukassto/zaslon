// Package fingerprint keeps keyed fingerprints of the secrets a session has
// seen and finds them again in what the session sends out.
//
// A fingerprint is an HMAC-SHA256 of the value under a random key of that
// session, never the value and never a plain hash. A keyed rolling hash over
// the lengths in use finds candidate windows of a text in one pass per length,
// and the HMAC confirms a candidate. The search also looks at the decoded forms
// of the text (base64, hex, percent encoding, split quotes) through
// internal/decode.
//
// The key has to live beside the fingerprints, because every hook call is a
// separate process. Whoever can read the state file can test guesses against
// it, so the file has the protection of the taint state: mode 0600 in a
// directory that only the user owns.
package fingerprint
