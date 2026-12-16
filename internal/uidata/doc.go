// Package uidata is the disposable search index of the dashboard.
//
// The audit log stays the only source of truth. This package copies its
// entries into a SQLite file (pure Go driver, FTS5 for text search), follows
// the log by position and chain hash, and rebuilds the whole file whenever the
// log no longer continues the saved position. The hook never reads the index
// and no decision depends on it. Deleting the file is always safe.
//
// Reads for the pages go through typed methods. The Query page gets a second,
// read-only connection with a row limit and a time limit.
package uidata
