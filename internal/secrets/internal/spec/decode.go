package spec

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"

	"go.yaml.in/yaml/v3"
)

// DecodeYAML decodes exactly one YAML document into T and rejects unknown keys.
func DecodeYAML[T any](data []byte) (T, error) {
	var out T
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&out); err != nil {
		return out, fmt.Errorf("decode yaml: %w", err)
	}
	var extra yaml.Node
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return out, errors.New("decode yaml: more than one document")
	}
	return out, nil
}

// DecodeJSON decodes exactly one JSON value into T and rejects unknown keys.
func DecodeJSON[T any](data []byte) (T, error) {
	var out T
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&out); err != nil {
		return out, fmt.Errorf("decode json: %w", err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return out, errors.New("decode json: trailing data")
	}
	return out, nil
}

// ReadYAML reads and decodes one YAML file of fsys.
func ReadYAML[T any](fsys fs.FS, name string) (T, error) {
	return readWith[T](fsys, name, DecodeYAML[T])
}

// ReadJSON reads and decodes one JSON file of fsys.
func ReadJSON[T any](fsys fs.FS, name string) (T, error) {
	return readWith[T](fsys, name, DecodeJSON[T])
}

func readWith[T any](fsys fs.FS, name string, decode func([]byte) (T, error)) (T, error) {
	data, err := fs.ReadFile(fsys, name)
	if err != nil {
		var zero T
		return zero, fmt.Errorf("read %s: %w", name, err)
	}
	out, err := decode(data)
	if err != nil {
		return out, fmt.Errorf("%s: %w", name, err)
	}
	return out, nil
}
