// Package view reads audit entries for people and for SIEM tools: filters,
// counts and exports. It only reads. Entries hold rule ids and hashes, never
// content, so every output is redacted by construction.
package view
