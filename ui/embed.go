// Package ui carries the dashboard front end and its API contract for the Go
// side. The files are committed as they ship: plain ES modules and CSS, with
// no build step. Tests, tooling and node_modules are not embedded.
package ui

import "embed"

// Files holds the static files that zaslon-ui serves, and the API contract
// that its handlers and tests read. It is the only list of what is served: a
// folder or entry file that a later page adds joins this line, and the server serves it without another change.
//
//go:embed brand contract css components lib api app pages i18n favicon.svg index.html index.js main.js manifest.js tokens.manifest.json
var Files embed.FS
