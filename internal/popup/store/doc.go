// Package store is the popup's small private state in its state directory
// (mode 0700, files 0600): the time permissions, the per-session event times
// of the reminder, last-run.json and the sound state. Writes are atomic.
package store
