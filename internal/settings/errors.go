package settings

import (
	"errors"
	"strconv"
)

// duplicateKeyError is found by the text editor, which has no catalogue. The
// exported entry points turn it into a message with Config.describe.
type duplicateKeyError struct {
	key   string
	count int
}

func (e *duplicateKeyError) Error() string { return "duplicate key " + e.key }

// shapeError says that a value the installer must edit has the wrong type.
type shapeError struct {
	where string
	array bool
}

func (e *shapeError) Error() string { return e.where + " has the wrong type" }

// describe turns the editor's typed errors into catalogue text and leaves any
// other error as it is.
func (c *Config) describe(err error) error {
	var dup *duplicateKeyError
	var shape *shapeError
	switch {
	case errors.As(err, &dup):
		return c.errorf("err.duplicate_key", nil, "key", dup.key, "count", strconv.Itoa(dup.count))
	case errors.As(err, &shape) && shape.array:
		return c.errorf("err.node_not_array", nil, "where", shape.where)
	case errors.As(err, &shape):
		return c.errorf("err.node_not_object", nil, "where", shape.where)
	}
	return err
}
