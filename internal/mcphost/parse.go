package mcphost

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"slices"
)

// FileKind names the format of a host config file.
type FileKind int

// File kinds.
const (
	// FileUser is the per-user file: servers at the top (user scope) and under
	// projects.<path> (local scope).
	FileUser FileKind = iota
	// FileProject is the .mcp.json of a repository.
	FileProject
	// FileManaged is the managed-mcp.json of an administrator.
	FileManaged
)

// Parse extracts the server definitions of one host config file. Only the
// mcpServers tables are read, with a token stream, so the rest of a large
// per-user file costs a scan and no allocation per value.
//
// For FileUser, project selects the local definitions: only the entry whose
// path equals project is read, and an empty project reads every entry (for
// listings). The other kinds ignore it.
//
// The result is in file order. When a name occurs twice in one table the last
// one wins, as in the host's JSON parser. A definition that cannot be read is
// returned as Invalid and does not fail the others. A file that is too large,
// is not an object of the expected shape or holds too many servers is an error
// and has no identities at all.
func Parse(kind FileKind, data []byte, project string, lim Limits) ([]Definition, error) {
	if len(data) > lim.MaxConfigBytes {
		return nil, ErrTooLarge
	}
	p := &parser{dec: json.NewDecoder(bytes.NewReader(data)), kind: kind, project: project, lim: lim}
	if err := p.object(p.top); err != nil {
		return nil, err
	}
	if _, err := p.dec.Token(); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("%w: data after the top level object", ErrMalformed)
	}
	if len(p.user)+len(p.local) > lim.MaxServers {
		return nil, ErrTooMany
	}
	return append(p.user, p.local...), nil
}

type parser struct {
	dec     *json.Decoder
	kind    FileKind
	project string
	lim     Limits
	user    []Definition
	local   []Definition
}

// object calls field for every key of the next object, with the decoder
// positioned at the value. field must consume exactly that value.
func (p *parser) object(field func(key string) error) error {
	if err := p.expect('{'); err != nil {
		return err
	}
	for p.dec.More() {
		tok, err := p.dec.Token()
		key, ok := tok.(string)
		if err != nil || !ok {
			return fmt.Errorf("%w: bad key", ErrMalformed)
		}
		if err := field(key); err != nil {
			return err
		}
	}
	return p.expect('}')
}

func (p *parser) expect(want json.Delim) error {
	tok, err := p.dec.Token()
	if d, ok := tok.(json.Delim); err != nil || !ok || d != want {
		return fmt.Errorf("%w: expected %q", ErrMalformed, want)
	}
	return nil
}

func (p *parser) top(key string) error {
	switch {
	case key == "mcpServers":
		scope := ScopeUser
		switch p.kind {
		case FileProject:
			scope = ScopeProject
		case FileManaged:
			scope = ScopeManaged
		case FileUser:
		}
		defs, err := p.servers(scope, "")
		p.user = defs
		return err
	case key == "projects" && p.kind == FileUser:
		return p.projects()
	}
	return p.skip()
}

func (p *parser) projects() error {
	p.local = nil // a repeated key replaces the first, as in the host's parser
	return p.object(func(path string) error {
		if p.project != "" && filepath.Clean(path) != filepath.Clean(p.project) {
			return p.skip()
		}
		return p.object(func(key string) error {
			if key != "mcpServers" {
				return p.skip()
			}
			defs, err := p.servers(ScopeLocal, path)
			p.local = append(p.local, defs...)
			return err
		})
	})
}

// servers reads one mcpServers table. A null table is an empty one.
func (p *parser) servers(scope Scope, project string) ([]Definition, error) {
	tok, err := p.dec.Token()
	if err != nil {
		return nil, fmt.Errorf("%w: bad mcpServers", ErrMalformed)
	}
	if tok == nil {
		return nil, nil
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		return nil, fmt.Errorf("%w: mcpServers is not an object", ErrMalformed)
	}
	var defs []Definition
	for p.dec.More() {
		name, raw, err := p.entry()
		if err != nil {
			return nil, err
		}
		def := parseServer(scope, project, name, raw, p.lim)
		if i := slices.IndexFunc(defs, func(d Definition) bool { return d.Name == name }); i >= 0 {
			defs[i] = def
		} else {
			defs = append(defs, def)
		}
		if len(defs) > p.lim.MaxServers {
			return nil, ErrTooMany
		}
	}
	return defs, p.expect('}')
}

// entry reads one name and the raw value behind it.
func (p *parser) entry() (string, json.RawMessage, error) {
	tok, err := p.dec.Token()
	name, ok := tok.(string)
	if err != nil || !ok {
		return "", nil, fmt.Errorf("%w: bad server name", ErrMalformed)
	}
	var raw json.RawMessage
	if err := p.dec.Decode(&raw); err != nil {
		return "", nil, fmt.Errorf("%w: bad server entry", ErrMalformed)
	}
	return name, raw, nil
}

// skip consumes one value of any kind without keeping it.
func (p *parser) skip() error {
	depth := 0
	for {
		tok, err := p.dec.Token()
		if err != nil {
			return fmt.Errorf("%w: truncated value", ErrMalformed)
		}
		if d, ok := tok.(json.Delim); ok {
			if d == '{' || d == '[' {
				depth++
			} else {
				depth--
			}
		}
		if depth == 0 {
			return nil
		}
	}
}
