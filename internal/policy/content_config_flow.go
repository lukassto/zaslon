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
	// SecretSinks are the commands that print or pass on their arguments, and
	// SecretSinkExempt the texts of a line that make the print harmless (a
	// mask, the environment file of the runner). A secret in the arguments of
	// a sink is exposed in the log.
	SecretSinks      []string `yaml:"secret_sinks"`
	SecretSinkExempt []string `yaml:"secret_sink_exempt"`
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

// LinePattern is a regular expression that judges one line: Name is what a
// finding shows and Class says what it found. Files limits it to some files,
// matched like the formats; no files means every file of the analyser.
type LinePattern struct {
	Name    string   `yaml:"name"`
	Class   string   `yaml:"class"`
	Files   []string `yaml:"files"`
	Pattern string   `yaml:"pattern"`
}

// ScannerWeakeningCfg is the data of the analyser for edits that weaken a
// scanner config without removing an entry.
type ScannerWeakeningCfg struct {
	// Patterns match new lines that allowlist, exclude or skip something, or
	// pin a source to a moving ref.
	Patterns []LinePattern `yaml:"patterns"`
	// Sources finds the repositories a pre-commit tool takes hooks from, one
	// group each. A new source next to a removed one is a swap.
	Sources []ScannerEntry `yaml:"sources"`
}

// DependencyCfg is the data of the analyser for dependencies of a manifest
// that come from a URL or a repository.
type DependencyCfg struct {
	// Sections are the manifest keys that map package names to versions.
	Sections []string `yaml:"sections"`
	// Sources are patterns for a version that is no registry version.
	Sources []string `yaml:"sources"`
	// IgnoreKeys are keys of a fragment that hold a URL but are no dependency.
	IgnoreKeys []string `yaml:"ignore_keys"`
}

// ComposeCfg is the data of the container compose analyser.
type ComposeCfg struct {
	// Patterns match new lines that give a service host access.
	Patterns []LinePattern `yaml:"patterns"`
	// Mounts are patterns for a bind mount source, written source:target.
	Mounts []string `yaml:"mounts"`
}

// MakefileCfg is the data of the Makefile analyser.
type MakefileCfg struct {
	// Placeholder replaces a make variable or automatic variable in a recipe
	// line before the shell engine reads it: the shell does not know its value.
	Placeholder string `yaml:"variable_placeholder"`
	// Prefixes are the characters that may start a recipe line before the command.
	Prefixes string `yaml:"recipe_prefixes"`
}
