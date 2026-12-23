package longopts

import "embed"

// dataDir is the directory of the data files inside a data file system.
const dataDir = "data"

// indexFile is the name of the file that says which tools abbreviate.
const indexFile = "tools.yml"

// dataFS holds the default data files.
//
//go:embed data/*.yml data/git/*.yml
var dataFS embed.FS
