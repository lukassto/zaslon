package config

import (
	"bytes"
	"errors"
	"fmt"
	"strings"

	"go.yaml.in/yaml/v3"
)

// indent is the YAML indentation of the files Zaslon writes.
const indent = 2

// SetInFile returns data with key set to raw. Comments and the order of the
// rest of the file are kept. A file without a version field is stamped with the
// current one. The value is validated first, and the result is
// parsed again before it is returned, so a file written from it always loads.
func SetInFile(data []byte, key Key, raw string) ([]byte, error) {
	scratch, err := Defaults()
	if err != nil {
		return nil, err
	}
	if err := key.Set(&scratch, raw); err != nil {
		return nil, err
	}
	doc, err := editableDoc(data)
	if err != nil {
		return nil, err
	}
	root, err := rootMapping(&doc)
	if err != nil {
		return nil, err
	}
	parts := strings.Split(key.Name, ".")
	for _, p := range parts[:len(parts)-1] {
		root = child(root, p)
	}
	setChild(root, parts[len(parts)-1], valueNode(key, scratch))

	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(indent)
	if err := enc.Encode(&doc); err != nil {
		return nil, fmt.Errorf("encoding config: %w", err)
	}
	if err := enc.Close(); err != nil {
		return nil, fmt.Errorf("encoding config: %w", err)
	}
	base, _ := Defaults()
	if _, _, err := parseFile(buf.Bytes(), base, "", false); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// editableDoc parses the file for an edit. A person edits it, so the version
// stamp of the current format is written with the value. A file of a newer
// format is refused instead of being guessed at.
func editableDoc(data []byte) (yaml.Node, error) {
	var doc yaml.Node
	if len(bytes.TrimSpace(data)) > 0 {
		if err := yaml.Unmarshal(data, &doc); err != nil {
			return doc, &KeyError{Code: CodeBadFile, Value: err.Error()}
		}
	}
	up, _, err := Format().Upgrade("", &doc)
	if err != nil {
		return doc, err
	}
	return *up, nil
}

// rootMapping returns the top level mapping of doc, creating it for an empty file.
func rootMapping(doc *yaml.Node) (*yaml.Node, error) {
	if doc.Kind == 0 {
		doc.Kind = yaml.DocumentNode
	}
	if len(doc.Content) == 0 {
		doc.Content = []*yaml.Node{{Kind: yaml.MappingNode, Tag: "!!map"}}
	}
	if doc.Content[0].Kind != yaml.MappingNode {
		return nil, errors.New("config file is not a mapping")
	}
	return doc.Content[0], nil
}

// child returns the mapping stored under name, creating it.
func child(m *yaml.Node, name string) *yaml.Node {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == name {
			return m.Content[i+1]
		}
	}
	n := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	m.Content = append(m.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: name}, n)
	return n
}

// setChild replaces or adds name in m. A replaced value keeps its comments.
func setChild(m *yaml.Node, name string, v *yaml.Node) {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == name {
			v.HeadComment, v.LineComment, v.FootComment = m.Content[i+1].HeadComment, m.Content[i+1].LineComment, m.Content[i+1].FootComment
			m.Content[i+1] = v
			return
		}
	}
	m.Content = append(m.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: name}, v)
}

func valueNode(k Key, c Config) *yaml.Node {
	if k.Kind == KindList {
		seq := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		for _, item := range splitList(k.Get(c)) {
			seq.Content = append(seq.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: item})
		}
		return seq
	}
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: yamlTag(k.Kind), Value: k.Get(c)}
}
