// Package assets holds the files the permission popup ships with: the window
// script, the look (tokens), the wording, the behaviour defaults, the mark and
// the sound.
//
// Everything is embedded, so the popup binary needs no data directory next to
// it and the agent cannot swap the window script by editing a package folder.
package assets

import _ "embed" // the files below are compiled into the binary

// DialogJS is the JXA window script, run by /usr/bin/osascript.
//
//go:embed dialog.js
var DialogJS []byte

// TokensTOML is the look: palette, roles, type scale, spacing, timings, mark.
//
//go:embed tokens.toml
var TokensTOML []byte

// MessagesTOML is the catalog of every user-facing string of the popup.
//
//go:embed messages.toml
var MessagesTOML []byte

// ConfigTOML holds the behaviour defaults: waits, windows, shapes, ranks.
//
//go:embed config.toml
var ConfigTOML []byte

// MarkSVG is the Zaslon mark; a test and doctor compare it with the tokens.
//
//go:embed zaslon-mark.svg
var MarkSVG []byte

// KlarWAV is the default sound, generated for this project.
//
//go:embed sounds/klar.wav
var KlarWAV []byte

// SoundDefault is the name under which KlarWAV is configured in tokens.toml.
const SoundDefault = "sounds/klar.wav"
