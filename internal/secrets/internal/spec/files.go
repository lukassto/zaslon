package spec

// Names of the files in the embedded data directory.
const (
	// FileLimits holds engine limits, scanner parameters and system rule ids.
	FileLimits = "limits.yml"
	// FileNames holds the name and value heuristics.
	FileNames = "names.yml"
	// FileRulesExtra holds the hand-written regex rules.
	FileRulesExtra = "rules_extra.yml"
	// FileRulesGen holds the rules generated from the vendored gitleaks file.
	FileRulesGen = "rules_gen.json"
	// FilePaths holds the credential path catalogue and its parameters.
	FilePaths = "paths.yml"
	// FileCommands holds the secret command table.
	FileCommands = "commands.yml"
)
