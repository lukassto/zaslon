package taint

import (
	_ "embed" // the message catalogue is part of the binary.

	"github.com/lukassto/zaslon/internal/taint/text"
)

//go:embed data/messages.yaml
var messagesYAML []byte

// msgs parses the catalogue. It runs only when an error is built, so the
// normal path never pays for it. A broken catalogue yields ids as texts.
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
	// ErrCorrupt means a state file exists but cannot be trusted.
	ErrCorrupt = &Error{"err_corrupt"}
	// ErrUnsafeDir means the state directory is a symlink, not ours or world writable.
	ErrUnsafeDir = &Error{"err_unsafe_dir"}
	// ErrLockTimeout means the lock on the state directory was not free in time.
	ErrLockTimeout = &Error{"err_lock_timeout"}
	// ErrNoSession means a release named a session that has no state.
	ErrNoSession = &Error{"no_session_state"}
	// ErrAmbiguousSession means a release prefix fits more than one session.
	ErrAmbiguousSession = &Error{"ambiguous_session"}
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
