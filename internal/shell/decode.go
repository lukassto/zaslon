package shell

import (
	"bytes"
	"fmt"
	"io/fs"
	"path"

	"go.yaml.in/yaml/v3"
)

// decodeStrict reads one data file and decodes it into T. Unknown keys are an
// error, so a typo in a table cannot silently drop an entry.
func decodeStrict[T any](fsys fs.FS, name string) (T, error) {
	var out T
	raw, err := fs.ReadFile(fsys, path.Join(dataDir, name))
	if err != nil {
		return out, fmt.Errorf("read %s: %w", name, err)
	}
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	dec.KnownFields(true)
	if err := dec.Decode(&out); err != nil {
		return out, fmt.Errorf("decode %s: %w", name, err)
	}
	return out, nil
}
