// Package ui carries the dashboard front end and its API contract for the Go
// side. The files are committed as they ship: plain ES modules and CSS, with
// no build step. Tests, tooling and node_modules are not embedded.
package ui

import "embed"

// Files holds the static files that zaslon-ui serves, and the API contract
// that its handlers and tests read. Add a folder here when a page adds one.
//
//go:embed contract app css components lib index.js manifest.js tokens.manifest.json
var Files embed.FS
