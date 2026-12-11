package osfs

// FactFileInfo is what [ReadFactFile] learned about the file it opened.
type FactFileInfo struct {
	// Regular is true for a plain file. A device, a pipe or a directory is not.
	Regular bool
	// Size is the size in bytes.
	Size int64
	// Perm holds the permission bits.
	Perm uint32
	// Owner is the numeric id of the owning user, or -1 when the platform has none.
	Owner int
	// ParentDefect says why a directory above the file cannot be trusted (a
	// link, another owner, writable by group or others), or is empty.
	ParentDefect string
}
