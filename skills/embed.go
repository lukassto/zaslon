// Package skills carries the agent skills that ship with Zaslon. The binary
// embeds them so `zaslon init --skill` can install one without a download.
package skills

import "embed"

// FS holds one folder per skill, each with a SKILL.md.
//
//go:embed zaslon-learn/SKILL.md
var FS embed.FS
