// Package learn reads the audit log and finds asks that a person let run again
// and again, so that `zaslon learn` can suggest an approval for them.
//
// It is read-only analysis. It never writes a file and never applies a
// suggestion. A suggestion is evidence for a human, and the evidence can be
// provoked: an agent can repeat a harmless-looking call until it looks routine.
// The thresholds in data/learn.yaml (a minimum count, a minimum number of
// distinct days) and the exclusion of guard rules and tainted sessions limit
// that, and the confirmation of a person on the terminal is the real gate.
package learn
