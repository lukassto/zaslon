package untrusted

import (
	"bytes"
	_ "embed" // the message catalogue is part of the binary.
	"errors"
	"fmt"
	"strings"

	"go.yaml.in/yaml/v3"
)

//go:embed data/messages.yaml
var messagesYAML []byte

// fail builds an error from the catalogue entry id. kv are name/value pairs
// for the {name} placeholders. An unknown id still yields an error that names it.
func fail(id string, kv ...string) error {
	var cat map[string]string
	dec := yaml.NewDecoder(bytes.NewReader(messagesYAML))
	dec.KnownFields(true)
	if err := dec.Decode(&cat); err != nil {
		return fmt.Errorf("untrusted: unreadable message catalogue for %s: %w", id, err)
	}
	text, ok := cat[id]
	if !ok {
		return errors.New("untrusted: " + id)
	}
	return errors.New(fill(text, kv))
}

// fill replaces {name} placeholders with the matching values of kv.
func fill(text string, kv []string) string {
	for i := 0; i+1 < len(kv); i += 2 {
		text = strings.ReplaceAll(text, "{"+kv[i]+"}", kv[i+1])
	}
	return text
}
