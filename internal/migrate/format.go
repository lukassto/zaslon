package migrate

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strconv"

	"go.yaml.in/yaml/v3"
)

// indent is the YAML indentation of re-encoded documents, the same as the
// files Zaslon writes itself.
const indent = 2

// Step upgrades a document from version From to From+1. Apply gets the
// top-level mapping of a private copy and changes it in place. It must be a
// pure function of its input: no file access, no clock, no environment. The
// engine sets the version field afterwards, so a step never touches it.
type Step struct {
	From  int
	Apply func(root *yaml.Node) error
}

// Format describes one versioned YAML format.
type Format struct {
	// Name is how messages and errors call the format, for example "config".
	Name string
	// Key is the top-level field that holds the version.
	Key string
	// Oldest is the oldest version that is still read. A document without the
	// field has version 0.
	Oldest int
	// Current is the version this build reads and writes.
	Current int
	// Steps must cover every version from Oldest to Current-1 exactly once.
	Steps []Step
}

// Report says what an upgrade did.
type Report struct {
	From, To int
}

// Changed reports whether the document was upgraded.
func (r Report) Changed() bool { return r.From != r.To }

// Validate checks that the steps form a complete chain from Oldest to Current.
// Every owner of a format runs it in a test, so raising Current without
// adding the step fails the build of the tests, not a user's file.
func (f Format) Validate() error {
	switch {
	case f.Name == "" || f.Key == "":
		return errors.New("migrate: format needs a name and a key")
	case f.Oldest < 0 || f.Current < f.Oldest:
		return fmt.Errorf("migrate: format %s has versions %d..%d", f.Name, f.Oldest, f.Current)
	case len(f.Steps) != f.Current-f.Oldest:
		return fmt.Errorf("migrate: format %s needs %d steps from %d to %d, has %d",
			f.Name, f.Current-f.Oldest, f.Oldest, f.Current, len(f.Steps))
	}
	for i, s := range f.Steps {
		if s.From != f.Oldest+i || s.Apply == nil {
			return fmt.Errorf("migrate: format %s step %d is not the step from version %d", f.Name, i, f.Oldest+i)
		}
	}
	return nil
}

// Version returns the version of a document: 0 when the field is absent.
func (f Format) Version(file string, doc *yaml.Node) (int, error) {
	root, err := f.rootOf(file, doc)
	if err != nil {
		return 0, err
	}
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value != f.Key {
			continue
		}
		v := root.Content[i+1]
		var n int
		if v.Kind != yaml.ScalarNode || v.ShortTag() != "!!int" || v.Decode(&n) != nil || n < 0 {
			return 0, &VersionError{Format: f.Name, File: file, Detail: "the " + f.Key + " field is not a whole number"}
		}
		return n, nil
	}
	return 0, nil
}

// rootOf returns the top-level mapping, an empty one for an empty document.
func (f Format) rootOf(file string, doc *yaml.Node) (*yaml.Node, error) {
	if doc == nil || doc.Kind == 0 || (doc.Kind == yaml.DocumentNode && len(doc.Content) == 0) {
		return &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}, nil
	}
	root := doc
	if doc.Kind == yaml.DocumentNode {
		root = doc.Content[0]
	}
	if root.Kind != yaml.MappingNode {
		return nil, &VersionError{Format: f.Name, File: file, Detail: "the document is not a mapping"}
	}
	return root, nil
}

// Upgrade returns a copy of doc at version Current. The input is never
// changed. A document that is already current is returned as an unchanged
// copy. file is only used in errors.
func (f Format) Upgrade(file string, doc *yaml.Node) (*yaml.Node, Report, error) {
	if err := f.Validate(); err != nil {
		return nil, Report{}, err
	}
	have, err := f.Version(file, doc)
	if err != nil {
		return nil, Report{}, err
	}
	switch {
	case have > f.Current:
		return nil, Report{}, &NewerError{Format: f.Name, File: file, Found: have, Known: f.Current}
	case have < f.Oldest:
		return nil, Report{}, &VersionError{
			Format: f.Name, File: file,
			Detail: fmt.Sprintf("version %d is older than the oldest version %d this build reads", have, f.Oldest),
		}
	}
	out := cloneNode(doc)
	if have == f.Current {
		return out, Report{From: have, To: have}, nil
	}
	root := f.ensureRoot(out)
	for _, s := range f.Steps[have-f.Oldest:] {
		if err := s.Apply(root); err != nil {
			return nil, Report{}, fmt.Errorf("migrate %s from version %d: %w", f.Name, s.From, err)
		}
		setVersion(root, f.Key, s.From+1)
	}
	return out, Report{From: have, To: f.Current}, nil
}

// ensureRoot gives an empty document its mapping and returns the mapping.
func (f Format) ensureRoot(doc *yaml.Node) *yaml.Node {
	if doc.Kind == 0 {
		doc.Kind = yaml.DocumentNode
	}
	if doc.Kind == yaml.MappingNode {
		return doc
	}
	if len(doc.Content) == 0 {
		doc.Content = []*yaml.Node{{Kind: yaml.MappingNode, Tag: "!!map"}}
	}
	return doc.Content[0]
}

// UpgradeBytes decodes data, upgrades it and encodes it again. A document that
// needs no upgrade comes back as the very same bytes, so reading a current file
// never reformats it.
func (f Format) UpgradeBytes(file string, data []byte) ([]byte, Report, error) {
	var doc yaml.Node
	marked, ok := markBlankLines(data)
	if err := yaml.Unmarshal(marked, &doc); err != nil {
		return nil, Report{}, &VersionError{Format: f.Name, File: file, Detail: err.Error()}
	}
	out, rep, err := f.Upgrade(file, &doc)
	if err != nil || !rep.Changed() {
		return data, rep, err
	}
	enc, err := Encode(out)
	if ok && err == nil {
		enc = restoreBlankLines(enc)
	}
	return enc, rep, err
}

// Encode renders a document with the indentation Zaslon writes.
func Encode(doc *yaml.Node) ([]byte, error) {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(indent)
	if err := enc.Encode(doc); err != nil {
		return nil, fmt.Errorf("migrate: encode: %w", err)
	}
	if err := enc.Close(); err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("migrate: encode: %w", err)
	}
	return buf.Bytes(), nil
}

// setVersion sets the version field, adding it as the first key of the
// mapping when it is missing.
func setVersion(root *yaml.Node, key string, v int) {
	val := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: strconv.Itoa(v)}
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value == key {
			val.LineComment = root.Content[i+1].LineComment
			root.Content[i+1] = val
			return
		}
	}
	k := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}
	// A comment above the first key is almost always the header of the file, so
	// it stays at the top instead of ending up between the version and the key.
	if len(root.Content) > 0 {
		k.HeadComment, root.Content[0].HeadComment = root.Content[0].HeadComment, ""
	}
	root.Content = append([]*yaml.Node{k, val}, root.Content...)
}

// cloneNode copies a node tree. Aliases keep pointing at their anchor's copy.
func cloneNode(n *yaml.Node) *yaml.Node {
	if n == nil {
		return &yaml.Node{}
	}
	copies := map[*yaml.Node]*yaml.Node{}
	var walk func(*yaml.Node) *yaml.Node
	walk = func(src *yaml.Node) *yaml.Node {
		if src == nil {
			return nil
		}
		if c, ok := copies[src]; ok {
			return c
		}
		c := *src
		copies[src] = &c
		c.Content = nil
		for _, ch := range src.Content {
			c.Content = append(c.Content, walk(ch))
		}
		c.Alias = walk(src.Alias)
		return &c
	}
	return walk(n)
}
