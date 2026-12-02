// Package settings installs and removes the Zaslon hook in Claude Code
// settings files and inspects what the host will actually run.
//
// Settings files are strict JSON that users edit by hand, so the installer
// edits text in place instead of decoding and re-encoding the document:
// every byte outside the inserted or removed entries, including key order,
// indentation and unrelated content, stays as it was.
//
// Facts about the host that this package relies on (checked against
// https://code.claude.com/docs/en/settings and /hooks on 2026-12-01):
//
//   - User settings are ~/.claude/settings.json (or CLAUDE_CONFIG_DIR),
//     project settings .claude/settings.json and project-local settings
//     .claude/settings.local.json. Managed settings are
//     managed-settings.json plus managed-settings.d/*.json in a system
//     directory, and also MDM profiles and server-managed settings, which a
//     file reader cannot see.
//   - Hook lists from all scopes are added together, they do not replace each
//     other. disableAllHooks cannot disable managed hooks. allowManagedHooksOnly
//     in managed settings blocks hooks of every other scope.
//   - onFailure "block" needs Claude Code 2.1.295 or later.
package settings
