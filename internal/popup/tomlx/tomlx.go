// Package tomlx loads a packaged TOML file with an optional user file merged
// over it, and rejects keys the target type does not know.
package tomlx

import (
	"bytes"
	"errors"
	"fmt"
	"strings"

	"github.com/BurntSushi/toml"
)

// ErrInvalid is returned for TOML that cannot be read or has unknown keys.
var ErrInvalid = errors.New("invalid toml")

// Merge overlays override on base, table by table. A value that is not a
// table in both replaces the base value.
func Merge(base, override map[string]any) map[string]any {
	out := make(map[string]any, len(base))
	for k, v := range base {
		out[k] = v
	}
	for k, v := range override {
		bt, bok := out[k].(map[string]any)
		ot, ook := v.(map[string]any)
		if bok && ook {
			out[k] = Merge(bt, ot)
			continue
		}
		out[k] = v
	}
	return out
}

// Tables decodes a TOML document into a generic table.
func Tables(raw []byte) (map[string]any, error) {
	var m map[string]any
	if _, err := toml.Decode(string(raw), &m); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	return m, nil
}

// Load merges user (may be empty) over base and decodes the result into out.
// It returns the merged table too, which the window payload is made from.
func Load(base, user []byte, out any) (map[string]any, error) {
	merged, err := Tables(base)
	if err != nil {
		return nil, err
	}
	if len(bytes.TrimSpace(user)) > 0 {
		over, uerr := Tables(user)
		if uerr != nil {
			return nil, uerr
		}
		merged = Merge(merged, over)
	}
	var buf bytes.Buffer
	if err := toml.NewEncoder(&buf).Encode(merged); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	md, err := toml.Decode(buf.String(), out)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	if un := md.Undecoded(); len(un) > 0 {
		names := make([]string, 0, len(un))
		for _, k := range un {
			names = append(names, k.String())
		}
		return nil, fmt.Errorf("%w: unknown keys %s", ErrInvalid, strings.Join(names, ", "))
	}
	return merged, nil
}
