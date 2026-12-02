package policy

import "github.com/lukassto/zaslon/internal/slashpath"

// Windows paths are folded into the slash form that every path rule already
// understands, see [slashpath.Fold]. The fold is shared with the call builder,
// so a path the guard resolves and a path a rule matches have the same shape.

// foldWindowsPath returns p in slash form when it is a Windows drive or UNC
// path, and p unchanged otherwise.
func foldWindowsPath(p string) string { return slashpath.Fold(p) }

// isDriveRoot reports a first path segment that is a folded drive letter.
func isDriveRoot(seg string) bool { return slashpath.IsDriveRoot(seg) }
