package canary

import (
	"errors"
	"io/fs"
	"strconv"

	"go.yaml.in/yaml/v3"
)

// Mode is a file mode written as an octal string in YAML, such as "0600".
type Mode fs.FileMode

// UnmarshalYAML parses an octal string.
func (m *Mode) UnmarshalYAML(n *yaml.Node) error {
	v, err := strconv.ParseUint(n.Value, 8, 32)
	if err != nil {
		return errors.New("mode must be an octal string such as \"0600\"")
	}
	*m = Mode(v)
	return nil
}

// Perm returns the mode as an [fs.FileMode].
func (m Mode) Perm() fs.FileMode { return fs.FileMode(m) }

// privateOnly reports whether no bit outside the owner's rwx is set.
func (m Mode) privateOnly() bool { return m&^0o700 == 0 && m != 0 }
