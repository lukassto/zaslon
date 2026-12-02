package shell

import (
	"fmt"
	"io/fs"
	"strconv"
	"strings"
)

const fileNotes = "notes.yml"

type notesFile struct {
	Notes map[string]string `yaml:"notes"`
}

// notes maps a note id to its final text, placeholders already filled.
type notes map[noteID]string

// loadNotes reads the catalogue and fills the placeholders with the effective
// limits. It rejects missing ids, unknown ids, empty texts and placeholders
// that name no limit.
func loadNotes(fsys fs.FS, lim Limits) (notes, error) {
	f, err := decodeStrict[notesFile](fsys, fileNotes)
	if err != nil {
		return nil, err
	}
	need := make(map[string]bool, len(f.Notes))
	for _, id := range requiredNotes() {
		need[string(id)] = true
		if f.Notes[string(id)] == "" {
			return nil, fmt.Errorf("%s: note %q is missing or empty", fileNotes, id)
		}
	}
	repl := placeholders(lim)
	out := make(notes, len(f.Notes))
	for id, text := range f.Notes {
		if !need[id] {
			return nil, fmt.Errorf("%s: unknown note id %q", fileNotes, id)
		}
		filled, err := fill(text, repl)
		if err != nil {
			return nil, fmt.Errorf("%s: note %q: %w", fileNotes, id, err)
		}
		out[noteID(id)] = filled
	}
	return out, nil
}

// placeholders maps {key} to the effective value of every limit.
func placeholders(lim Limits) map[string]string {
	out := map[string]string{}
	for _, f := range lim.fields() {
		if f.bytes {
			out[f.key] = humanBytes(*f.value)
		} else {
			out[f.key] = strconv.Itoa(*f.value)
		}
	}
	return out
}

// fill replaces every {name} in text. A name that is not a limit, or a brace
// that is not closed, is an error.
func fill(text string, repl map[string]string) (string, error) {
	var out strings.Builder
	for {
		open := strings.IndexByte(text, '{')
		if open < 0 {
			break
		}
		end := strings.IndexByte(text[open:], '}')
		if end < 0 {
			return "", fmt.Errorf("unclosed brace in %q", text)
		}
		name := text[open+1 : open+end]
		val, ok := repl[name]
		if !ok {
			return "", fmt.Errorf("unknown placeholder {%s}", name)
		}
		out.WriteString(text[:open])
		out.WriteString(val)
		text = text[open+end+1:]
	}
	out.WriteString(text)
	if strings.Contains(out.String(), "}") {
		return "", fmt.Errorf("stray closing brace in %q", out.String())
	}
	return out.String(), nil
}

// humanBytes writes n as "N MiB" or "N KiB" when it divides evenly, and as
// "N bytes" otherwise.
func humanBytes(n int) string {
	const kib = 1 << 10
	switch {
	case n >= kib<<10 && n%(kib<<10) == 0:
		return strconv.Itoa(n/(kib<<10)) + " MiB"
	case n >= kib && n%kib == 0:
		return strconv.Itoa(n/kib) + " KiB"
	}
	return strconv.Itoa(n) + " bytes"
}
