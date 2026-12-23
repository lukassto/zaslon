package ctxfacts

// BranchWords are the limits and the words of the branch_unmerged probe, which
// checks that a forced branch delete loses no commit.
type BranchWords struct {
	// Verb is the git verb of the command the probe judges.
	Verb string `yaml:"verb"`
	// DeleteFlags are the options that make the command a delete, one of them
	// must be present.
	DeleteFlags []string `yaml:"delete_flags"`
	// Flags are the only options the command may carry besides the delete
	// ones. Any other option (for example -r or -m) makes the probe unknown.
	Flags []string `yaml:"flags"`
	// MoveFlags are the only options a forced rename or copy may carry, and
	// MoveOps are the ones of them that move or copy, one must be present.
	MoveFlags []string `yaml:"move_flags"`
	MoveOps   []string `yaml:"move_ops"`
	// GlobalFlags are the global git options the probe understands. A command
	// with any other global option that takes a value is not judged.
	GlobalFlags []string `yaml:"global_flags"`
	// NameChars are the punctuation characters a branch name may contain, next
	// to letters and digits. A name with another character (a variable, a
	// glob, a revision suffix) is not judged.
	NameChars string `yaml:"name_chars"`
	// MaxNames limits how many branches one command may name.
	MaxNames int `yaml:"max_names"`
	// MaxOutput is the size from which the output of a probe counts as cut
	// off, so the answer is unknown.
	MaxOutput int `yaml:"max_output"`
	// UnknownMark is the text of the count when the probe could not decide.
	UnknownMark string `yaml:"unknown_mark"`
	// RefPrefix precedes a branch name in a full ref.
	RefPrefix string `yaml:"ref_prefix"`
	// Verify checks that a full ref exists and prints its object name.
	Verify []string `yaml:"verify"`
	// Head prints the ref of the checked out branch, Lookup lists the refs
	// that match the ref after it with their object names, one per line.
	Head   []string `yaml:"head"`
	Lookup []string `yaml:"lookup"`
	// Worktrees lists the worktrees, WorktreeBranch precedes the checked out
	// ref in its output.
	Worktrees      []string `yaml:"worktrees"`
	WorktreeBranch string   `yaml:"worktree_branch"`
	// Count counts the commits of the object that follows it which the refs
	// after Not do not reach. Exclude is the option prefix that leaves a
	// branch out of those refs, and Others are the ref sets that may hold the
	// commits.
	Count   []string `yaml:"count"`
	Not     string   `yaml:"not"`
	Exclude string   `yaml:"exclude"`
	Others  []string `yaml:"others"`
}
