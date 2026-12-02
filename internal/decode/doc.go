// Package decode turns encoded spans of a text back into the text they hide,
// so the secret scan and the injection scan can look at what an attacker or an
// accident wrapped in base64, hex, percent encoding, HTML entities, escape
// sequences, UTF-16, shell quoting, reversal or invisible characters.
//
// The package only finds and decodes. It never decides what is a secret: the
// caller receives each decoded variant through [Decoder.Walk] and reports a
// finding only if its own rules match the decoded text. That is what keeps an
// ordinary base64 image from becoming a false positive.
//
// All work is bounded by limits in data/decode.yml (nesting depth, bytes
// examined, number of attempts, bytes handed out). None of them depends on
// time, so the same input always gives the same answer.
package decode
