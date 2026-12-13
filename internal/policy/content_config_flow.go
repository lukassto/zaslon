package policy

// The data of the build script, workflow and scanner config analysers.

// NamedPattern is a regular expression with the name a finding shows.
type NamedPattern struct {
	Name    string `yaml:"name"`
	Pattern string `yaml:"pattern"`
}

// BuildScriptCfg is the data of the build script analyser: the ways to start a
// process or fetch code in the languages of the files it reads.
type BuildScriptCfg struct {
	Primitives []NamedPattern `yaml:"primitives"`
}

// WorkflowCfg is the data of the workflow analyser.
type WorkflowCfg struct {
	// ScriptKeys are the keys whose value is a shell script.
	ScriptKeys []string `yaml:"script_keys"`
	// Trigger is the event that runs with the secrets of the base repository on
	// code of a fork. HeadRefs are the texts that name that code in a checkout,
	// and Secrets is the text of a secret in a step.
	Trigger  string   `yaml:"trigger"`
	HeadRefs []string `yaml:"head_refs"`
	Secrets  string   `yaml:"secrets"`
	// Placeholder replaces a ${{ }} expression in a script before the shell
	// engine reads it: the expression is no shell syntax.
	Placeholder string `yaml:"expression_placeholder"`
}

// ScannerCfg is the data of the scanner config analyser.
type ScannerCfg struct {
	Entries []ScannerEntry `yaml:"entries"`
	// Exemptions find the exceptions of a check (an allowlist, an ignore
	// line): one that the new text adds makes the check skip findings.
	Exemptions []ScannerEntry `yaml:"exemptions"`
}

// ScannerEntry says how to find the entries (hooks, rules) of the files of one
// tool: Pattern has one group, the name of an entry.
type ScannerEntry struct {
	Files   []string `yaml:"files"`
	Pattern string   `yaml:"pattern"`
}
