package canary

import "errors"

// Error is the error type of the package. It carries a message id and its
// arguments, and renders them through the embedded catalogue. Arguments are
// paths, ids and hash references, never secret values.
type Error struct {
	ID   MsgID
	Args []any
	Err  error
}

// Error renders the catalogue text followed by the cause, if any.
func (e *Error) Error() string {
	text := string(e.ID)
	if c, err := LoadCatalogue(); err == nil {
		text = c.Text(e.ID, e.Args...)
	}
	if e.Err != nil {
		return "canary: " + text + ": " + e.Err.Error()
	}
	return "canary: " + text
}

// Unwrap returns the cause.
func (e *Error) Unwrap() error { return e.Err }

// Is matches another [Error] with the same id, whatever its arguments.
func (e *Error) Is(target error) bool {
	var t *Error
	return errors.As(target, &t) && t.ID == e.ID
}

// Is reports whether err is, or wraps, a canary error with the given id.
func Is(err error, id MsgID) bool {
	var e *Error
	return errors.As(err, &e) && e.ID == id
}

func newErr(id MsgID, cause error, args ...any) error {
	return &Error{ID: id, Args: args, Err: cause}
}
