package main

import (
	"errors"
	"io"
	"os"
	"strings"
)

// maxGraceToken bounds what is read from the descriptor of a client.
const maxGraceToken = 256

// readGraceToken reads the grace token that an approval client passes through
// an inherited descriptor. A descriptor is not visible to other processes the
// way an argument or an environment variable is, and a token that is never
// written to disk or to the audit log lives only in the memory of the client
// and of this process. Descriptors 0 to 2 are refused: they are the streams of
// the process and may be a file or a terminal.
func readGraceToken(fd int) (string, error) {
	if fd < 3 {
		return "", errors.New("the grace descriptor must be 3 or higher")
	}
	f := os.NewFile(uintptr(fd), "grace-token")
	if f == nil {
		return "", errors.New("the grace descriptor is not open")
	}
	defer func() { _ = f.Close() }()
	raw, err := io.ReadAll(io.LimitReader(f, maxGraceToken))
	if err != nil {
		return "", err //nolint:wrapcheck // the caller treats any failure as no token
	}
	return strings.TrimSpace(string(raw)), nil
}
