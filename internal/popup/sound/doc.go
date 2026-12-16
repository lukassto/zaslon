// Package sound chooses the popup sound (rotation, quiet mode), plays it with
// afplay and reports what happened. The hook plays it, not the window script,
// so the sound does not depend on the script's run loop.
package sound
