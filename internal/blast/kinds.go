package blast

// Kinds a rule may name in its blast field.
const (
	KindPathTree      = "path_tree"
	KindGitDirty      = "git_dirty"
	KindGitRewrite    = "git_rewrite"
	KindFileOverwrite = "file_overwrite"
)

// Valid reports whether k is a known kind.
func Valid(k string) bool {
	switch k {
	case KindPathTree, KindGitDirty, KindGitRewrite, KindFileOverwrite:
		return true
	}
	return false
}
