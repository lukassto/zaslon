package notify

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

// Texts is the fixed wording of the notifications, from data/text.yml.
type Texts struct {
	Title  map[string]string `yaml:"title"`
	Detail map[string]string `yaml:"detail"`
	Digest map[string]string `yaml:"digest"`
}

// DefaultTexts returns the built-in wording, from the table that
// scripts/genbuiltin compiled from data/text.yml, or from the source when the
// build has none.
func DefaultTexts() (Texts, error) {
	if t := generatedTexts(); len(t.Title) > 0 {
		return t, nil
	}
	return SourceTexts()
}

// SourceTexts parses and validates the embedded data/text.yml. It fails when a
// kind has no title, which a test prevents.
func SourceTexts() (Texts, error) {
	var t Texts
	dec := yaml.NewDecoder(bytes.NewReader(textYAML))
	dec.KnownFields(true)
	if err := dec.Decode(&t); err != nil {
		return Texts{}, fmt.Errorf("notify texts: %w", err)
	}
	for _, k := range append([]string{testKind}, kindNames()...) {
		if t.Title[k] == "" {
			return Texts{}, fmt.Errorf("notify texts: no title for %s", k)
		}
	}
	for _, key := range []string{"rule", "project", "time", "separator", "test"} {
		if t.Detail[key] == "" {
			return Texts{}, errors.New("notify texts: detail." + key + " is empty")
		}
	}
	for _, key := range digestTextKeys() {
		if t.Digest[key] == "" {
			return Texts{}, errors.New("notify texts: digest." + key + " is empty")
		}
	}
	return t, nil
}

// Message is a notification that is ready to send: a title and one detail
// line. Both come from the fixed wording and the filtered fields of an event.
type Message struct {
	// Kind is the event kind, or "test" for the test message.
	Kind    string
	Title   string
	Detail  string
	Rule    string
	Project string
	// At is the time as the person reads it, When the same moment in UTC.
	At   string
	When time.Time
}

// testKind is the kind name of the message `zaslon notify test` sends.
const testKind = "test"

// Render builds the message of an event. at is the time as the person reads it.
func (t Texts) Render(e Event, at string) Message {
	var parts []string
	if e.Rule != "" {
		parts = append(parts, fill(t.Detail["rule"], e.Rule))
	}
	if e.Project != "" {
		parts = append(parts, fill(t.Detail["project"], e.Project))
	}
	parts = append(parts, fill(t.Detail["time"], at))
	return Message{
		Kind: string(e.Kind), Title: t.Title[string(e.Kind)], Detail: strings.Join(parts, t.Detail["separator"]),
		Rule: e.Rule, Project: e.Project, At: at, When: e.At,
	}
}

// TestMessage is the fixed message of `zaslon notify test`.
func (t Texts) TestMessage(at string, when time.Time) Message {
	return Message{Kind: testKind, Title: t.Title[testKind], Detail: t.Detail["test"], At: at, When: when.UTC()}
}

func fill(tpl, value string) string { return strings.ReplaceAll(tpl, "{value}", value) }

// Text joins title and detail, the plain text every channel can carry.
func (m Message) Text() string { return m.Title + "\n" + m.Detail }
