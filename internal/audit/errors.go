package audit

import (
	_ "embed" // the message catalogue is part of the binary.
	"errors"
	"io/fs"
	"strings"

	"github.com/lukassto/zaslon/internal/taint/text"
)

//go:embed data/messages.yaml
var messagesYAML []byte

// msgs parses the catalogue. It runs only when an error or a report text is
// built, so the normal path never pays for it. A broken catalogue yields ids as texts.
func msgs() text.Catalog {
	c, err := text.Parse(messagesYAML)
	if err != nil {
		return text.Catalog{}
	}
	return c
}

// Error is a sentinel whose text comes from the message catalogue. Compare
// with [errors.Is].
type Error struct{ id string }

func (e *Error) Error() string { return msgs().Format(e.id) }

// Errors returned by the package. Use [errors.Is].
var (
	// ErrCorrupt means the log tail cannot be parsed, so the chain cannot be continued.
	ErrCorrupt = &Error{"err_corrupt"}
	// ErrLockTimeout means the lock next to the log was not free in time.
	ErrLockTimeout = &Error{"err_lock_timeout"}
)

func fail(id string, kv ...string) error { return msgs().Errorf(id, kv...) }

func wrap(id string, cause error) error {
	if cause == nil {
		return nil // the catalogue is parsed only when there is an error to describe
	}
	return msgs().Wrap(id, cause)
}

func corrupt(id string, kv ...string) error {
	return msgs().WrapSentinel(ErrCorrupt, id, kv...)
}

func stringsRepeat(s string, n int) string {
	if n < 0 {
		return ""
	}
	return strings.Repeat(s, n)
}

// isMissing reports whether err means that a file does not exist.
func isMissing(err error) bool { return errors.Is(err, fs.ErrNotExist) }
