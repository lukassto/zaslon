// Package uilog is the diagnostic log of the dashboard: slog JSON lines in one
// file with size rotation.
//
// It is not the audit log. The audit log is the tamper-evident record of
// decisions, this one is for finding out why the dashboard misbehaved. It
// writes only fields from an allow-list, short values and no free text, so no
// command, path, token or secret can reach it by accident.
package uilog
