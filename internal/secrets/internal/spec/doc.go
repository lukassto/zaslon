// Package spec is the schema of the data files that drive package secrets: the
// types they decode into, strict decoders and the validation that rejects a
// malformed file at load time.
//
// It sits below the engines. It knows nothing about scanning, matching or the
// operating system, only how the data is shaped. Decoding is strict (unknown
// keys are errors, a file holds exactly one document), so a typo in a data file
// fails the build or the first use, never silently weakens a rule.
package spec
