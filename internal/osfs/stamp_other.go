//go:build !unix

package osfs

import "io/fs"

// statExtra has nothing to add where the system exposes no inode: the token
// then rests on size and modification time.
func statExtra(fs.FileInfo) string { return "-" }
