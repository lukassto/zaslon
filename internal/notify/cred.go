package notify

import "go.yaml.in/yaml/v3"

// CredRef points at a secret without containing it: a keychain entry or a file
// with mode 0600. A plain string where a reference belongs is a configuration
// error ([CredRef.Inline]), and its text is dropped while the file is decoded,
// so it can reach neither an error message nor a log.
type CredRef struct {
	// Keychain is the entry name below the zaslon-notify service.
	Keychain string
	// File is an absolute path, or one that starts with ~/.
	File string
	// Inline is set when the document held a plain value.
	Inline bool
	// Malformed is set for any other shape.
	Malformed bool
}

// IsSet reports whether the document had the key at all.
func (r CredRef) IsSet() bool { return r.Keychain != "" || r.File != "" || r.Inline || r.Malformed }

// UnmarshalYAML reads {keychain: NAME} or {file: PATH}.
func (r *CredRef) UnmarshalYAML(n *yaml.Node) error {
	*r = CredRef{}
	switch n.Kind {
	case yaml.ScalarNode:
		r.Inline = n.Value != "" || n.Tag != "!!null"
	case yaml.MappingNode:
		var m map[string]string
		if err := n.Decode(&m); err != nil || len(m) != 1 {
			r.Malformed = true
			return nil
		}
		r.Keychain, r.File = m["keychain"], m["file"]
		r.Malformed = r.Keychain == "" && r.File == ""
	case yaml.DocumentNode, yaml.SequenceNode, yaml.AliasNode:
		r.Malformed = true
	}
	return nil
}
