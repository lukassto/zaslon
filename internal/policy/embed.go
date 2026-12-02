package policy

import "embed"

// dataFiles holds the defaults, the shared lists and the rule packs. They are
// data so that every list and every sentence has one reviewable home. The
// engine itself runs on the Go tables generated from them, see [Tables].
//
//go:embed data/*.yaml packs/*.yaml
var dataFiles embed.FS

//go:generate go run -tags zaslon_bootstrap ../../scripts/genbuiltin
