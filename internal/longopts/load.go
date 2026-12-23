package longopts

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"go.yaml.in/yaml/v3"
)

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

// loadIndex reads tools.yml and returns its entries by lower-case tool name.
func loadIndex(fsys fs.FS) (map[string]*toolEntry, error) {
	doc, err := decodeStrict[indexDoc](fsys, indexFile)
	if err != nil {
		return nil, err
	}
	out := map[string]*toolEntry{}
	for i := range doc.Tools {
		e := &doc.Tools[i]
		if err := validateEntry(e); err != nil {
			return nil, fmt.Errorf("%s: entry %d: %w", indexFile, i+1, err)
		}
		for _, n := range e.Names {
			key := strings.ToLower(n)
			if _, dup := out[key]; dup {
				return nil, fmt.Errorf("%s: %q appears twice", indexFile, n)
			}
			out[key] = e
		}
	}
	return out, nil
}

func validateEntry(e *toolEntry) error {
	switch {
	case len(e.Names) == 0:
		return errors.New("names must not be empty")
	case e.Abbreviates == nil:
		return fmt.Errorf("%v: abbreviates must be set", e.Names)
	case strings.TrimSpace(e.Evidence) == "":
		return fmt.Errorf("%v: evidence is required, name how the entry was verified", e.Names)
	case *e.Abbreviates && e.Table == "":
		return fmt.Errorf("%v: a tool that abbreviates needs a table", e.Names)
	case !*e.Abbreviates && e.Table != "":
		return fmt.Errorf("%v: a tool that does not abbreviate has no table", e.Names)
	}
	return nil
}

// loadTable reads and compiles one table file.
func loadTable(fsys fs.FS, name string) (*table, error) {
	doc, err := decodeStrict[tableDoc](fsys, name)
	if err != nil {
		return nil, err
	}
	return compileTable(name, &doc)
}
