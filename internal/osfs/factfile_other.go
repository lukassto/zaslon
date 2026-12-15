//go:build !unix

package osfs

import "errors"

// ReadFactFile is not available here: without user ids and a way to refuse a
// link the guard cannot tell a file of the person from a file of an agent, so
// every fact file counts as unreadable.
func ReadFactFile(string, int64) ([]byte, FactFileInfo, error) {
	return nil, FactFileInfo{}, errors.New("fact files are not supported on this platform")
}
