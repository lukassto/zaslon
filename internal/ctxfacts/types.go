package ctxfacts

import "context"

// Fact names, as written in the context: map of a rule.
const (
	FactBranchProtected = "branch_protected"
	FactDirtyFiles      = "dirty_files"
	// FactBranchUnmerged is the number of commits that a branch delete would
	// make unreachable. It is unknown unless every named branch was checked.
	FactBranchUnmerged = "branch_unmerged"
	// FactBranchOverwrite is the number of commits that a forced rename or
	// copy would make unreachable by overwriting its target branch.
	FactBranchOverwrite = "branch_overwrite"
	FactSSH             = "ssh"
	FactRoot            = "root"
	FactKubeProd        = "kube_prod"
	FactCloudProd       = "cloud_prod"
	FactMonorepo        = "monorepo"
	// FactSubagent holds when the call comes from a subagent. The host tells
	// the hook, so the fact is always known, see Request.Subagent.
	FactSubagent = "subagent"
)

// Kind is the type of a fact value.
type Kind int

// Fact kinds.
const (
	KindBool Kind = iota
	KindNumber
)

// KindOf returns the kind of a fact, and false for a name that is no fact.
func KindOf(fact string) (Kind, bool) {
	switch fact {
	case FactBranchProtected, FactSSH, FactRoot, FactKubeProd, FactCloudProd, FactMonorepo, FactSubagent:
		return KindBool, true
	case FactDirtyFiles, FactBranchUnmerged, FactBranchOverwrite:
		return KindNumber, true
	default:
		return KindBool, false
	}
}

// Request says what a probe looks at.
type Request struct {
	// Dir is the working directory of the call.
	Dir string
	// Home is the home directory, where the kube config lives.
	Home string
	// Paths are the absolute paths a delete would touch. Empty means Dir.
	Paths []string
	// Args are the arguments of the command, for a --context override.
	Args []string
	// Assigns are the NAME=value prefix assignments of the command.
	Assigns []string
	// GitDir and WorkTree are the repository a git command names with
	// --git-dir and --work-tree. Empty means the repository found above Dir.
	GitDir, WorkTree string
	// Subagent says the host reported a subagent for the call, AgentType is the
	// type it named, already sanitised. A main session has neither.
	Subagent  bool
	AgentType string
	// Project is the project directory of the call, for a file fact whose path
	// starts with {project}.
	Project string
}

// Value is the answer of one probe.
type Value struct {
	// Known is false when the probe failed or ran out of time.
	Known bool
	Bool  bool
	Num   int
	// Text is the detail for people: the branch, the context name, the count.
	Text string
}

// Provider runs probes. The context carries the time limit. A probe that cannot
// answer returns the zero Value.
type Provider interface {
	Probe(ctx context.Context, fact string, req Request, s Settings) Value
}

// Settings are the data behind the probes, loaded from the policy defaults.
type Settings struct {
	// TimeoutMS is the total time one call may spend in probes.
	TimeoutMS int `yaml:"timeout_ms"`
	// ProtectedBranches are glob patterns, the default branch of the repo is added.
	ProtectedBranches []string `yaml:"protected_branches"`
	// DirtyCap stops counting changed files at this number.
	DirtyCap int `yaml:"dirty_cap"`
	// CapMark follows a count that reached the cap.
	CapMark string `yaml:"cap_mark"`
	// MaxPaths limits how many delete targets are counted.
	MaxPaths int `yaml:"max_paths"`
	// SSHVars name the variables that exist in an SSH session.
	SSHVars []string `yaml:"ssh_vars"`
	// KubeConfig is the kube config path below the home directory.
	KubeConfig string `yaml:"kube_config"`
	// KubeKey is the key of the current context in that file.
	KubeKey string `yaml:"kube_key"`
	// KubeFlag is the flag that overrides the current context.
	KubeFlag string `yaml:"kube_flag"`
	// KubeProd are glob patterns for production context names.
	KubeProd []string `yaml:"kube_prod"`
	// CloudVars name the variables that select a cloud profile or project.
	CloudVars []string `yaml:"cloud_vars"`
	// CloudProd are glob patterns for production profile and project names.
	CloudProd []string `yaml:"cloud_prod"`
	// MonorepoMarkers are file names that mark a monorepo root.
	MonorepoMarkers []string `yaml:"monorepo_markers"`
	// RelaxForbidden are rule id prefixes that relax_to may never lower.
	RelaxForbidden []string `yaml:"relax_forbidden"`
	// Git holds the words of the git probes.
	Git GitWords `yaml:"git"`
	// Branch holds the limits and words of the branch delete probe.
	Branch BranchWords `yaml:"branch"`
	// FileFacts declare facts that are read from JSON files, see [FileFact].
	FileFacts []FileFact `yaml:"file_facts"`
	// MaxFileFacts bounds how many facts are declared.
	MaxFileFacts int `yaml:"max_file_facts"`
	// FileFactMaxBytes is the largest size of a file behind a file fact.
	FileFactMaxBytes int `yaml:"file_fact_max_bytes"`
}

// GitWords are the names the git probes use.
type GitWords struct {
	// Bin is the git program.
	Bin string `yaml:"bin"`
	// Dir is the repository marker, usually .git.
	Dir string `yaml:"dir"`
	// Head is the file below the git dir that names the checked out branch.
	Head string `yaml:"head"`
	// HeadPrefix precedes a branch ref in that file.
	HeadPrefix string `yaml:"head_prefix"`
	// OriginPrefix precedes the remote branch in the origin head file.
	OriginPrefix string `yaml:"origin_prefix"`
	// OriginHead is the file of the remote default branch, below the common dir.
	OriginHead string `yaml:"origin_head"`
	// GitDirPrefix precedes the target in a .git file of a worktree.
	GitDirPrefix string `yaml:"gitdir_prefix"`
	// CommonDir is the file that points a worktree at the main git dir.
	CommonDir string `yaml:"commondir"`
	// Status are the arguments of the change count, the pathspecs follow.
	Status []string `yaml:"status"`
	// ValueFlags are the global options of git that take a value.
	ValueFlags []string `yaml:"value_flags"`
	// DirFlag, GitDirFlag and WorkTreeFlag are the global options that move
	// the repository a command acts on.
	DirFlag      string `yaml:"dir_flag"`
	GitDirFlag   string `yaml:"git_dir_flag"`
	WorkTreeFlag string `yaml:"work_tree_flag"`
}
