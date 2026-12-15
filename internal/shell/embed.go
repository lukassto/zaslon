package shell

import "embed"

// dataDir is the directory of the data files inside a data file system.
const dataDir = "data"

// dataFS holds the default data: the limits, the wrapper and interpreter
// tables, the follower tables, the Windows shell tables and the catalogue of
// notes. The YAML files are
// the single source of truth for every value the analysis does not derive from
// the shell grammar.
//
//go:embed data/*.yml
var dataFS embed.FS
