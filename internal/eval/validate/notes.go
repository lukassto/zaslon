package validate

import (
	"strings"
)

// notesSeparator splits the notes of a case into entries.
const notesSeparator = " | "

// NoteKey is one tag key of the notes grammar. The grammar itself is data, in
// the validate.notes section of eval/config.yaml.
type NoteKey struct {
	Name string `yaml:"name"`
	// First says the entry must be the first of the notes.
	First bool `yaml:"first"`
	// Values lists the allowed values. Empty allows any non-empty value.
	Values []string `yaml:"values"`
	// Target says the value is the id of a case of the other label in the
	// same file.
	Target bool `yaml:"target"`
}

// tags are the parsed key: value entries of one case, and the problems found.
type tags struct {
	values map[string]string
	// bad lists the keys whose entry is invalid, for the target check to skip.
	bad bool
}

// parseNotes reads the notes. An entry is a tag when the text before its first
// colon is a configured key. Any other entry is free text and ignored: the
// grammar lets the author write prose after the keys.
func parseNotes(notes string, keys []NoteKey, marker string) tags {
	t := tags{values: map[string]string{}, bad: strings.ContainsAny(notes, "\r\n")}
	spec := map[string]NoteKey{}
	for _, k := range keys {
		spec[k.Name] = k
	}
	for i, entry := range strings.Split(notes, notesSeparator) {
		name, value, ok := strings.Cut(entry, ":")
		name = strings.TrimSpace(name)
		k, known := spec[name]
		if !ok || (!known && name != marker) {
			continue
		}
		value = strings.TrimSpace(value)
		if _, dup := t.values[name]; dup || !k.accepts(value, i) {
			t.bad = true
		}
		t.values[name] = value
	}
	return t
}

// accepts says whether an entry at the given position is valid for the key.
func (k NoteKey) accepts(value string, pos int) bool {
	return value != "" && (!k.First || pos == 0) && allowed(k.Values, value)
}

func allowed(values []string, v string) bool {
	if len(values) == 0 {
		return true
	}
	for _, w := range values {
		if w == v {
			return true
		}
	}
	return false
}
