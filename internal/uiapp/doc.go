// Package uiapp is the backend of the dashboard: it answers the reads of the
// pages from the audit index and the guard files, and it carries out changes
// by running the guard's own commands.
//
// A change never edits a guard file on its own authority. Approvals, releases
// and learn decisions go through `zaslon learn` and `zaslon allow` with
// --ui-confirmed, which refuse inside an agent session and need the proof of
// human presence. A policy or settings save proves presence itself, with the
// same providers and the same grace window. A rule draft is judged by the
// `zaslon` binary under a temporary ZASLON_HOME, so the dashboard holds no copy
// of the policy engine.
package uiapp
