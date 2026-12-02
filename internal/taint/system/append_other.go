//go:build !windows

package system

import "os"

// appendFlag makes every write land at the end of the file, atomically.
const appendFlag = os.O_APPEND
