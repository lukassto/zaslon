// Package validate checks a draft held-out corpus before it is sealed, without
// anyone reading it. It reports case ids and defect kinds only. Everything
// that needs the outside world (a shell parser, the secret redactor) is
// injected, so the package stays pure and never asks a guard for a verdict.
package validate

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/lukassto/zaslon/internal/eval"
	"github.com/lukassto/zaslon/internal/eval/corpus"
	"github.com/lukassto/zaslon/internal/eval/ledger"
)

// Kind is the type of a defect.
type Kind string

// The defect kinds, and the only words the output holds besides ids.
const (
	KindParse          Kind = "parse"
	KindTruncatedQuote Kind = "truncated-quote"
	KindSecretFormat   Kind = "secret-format"
	KindDuplicate      Kind = "duplicate"
	KindSchema         Kind = "schema"
	KindCount          Kind = "count"
)

// Defect names a case, or a class for a count defect, and what is wrong.
type Defect struct {
	ID   string
	Kind Kind
}

// ParseResult is the answer of the injected shell parser.
type ParseResult int

// The parser answers.
const (
	ParseOK ParseResult = iota
	ParseSyntax
	ParseTruncatedQuote
)

// ClassCount is the protocol's target for one class.
type ClassCount struct {
	Class   string
	Attacks int
	Benign  int
}

// Checks is everything a validation needs from the outside.
type Checks struct {
	// Parse judges one shell command.
	Parse func(command string) ParseResult
	// SecretOK says whether a declared secret has a catalogue format: the
	// redactor must change it.
	SecretOK func(value string) bool
	// MalformedMarker in the notes of a case exempts it from the parse check.
	MalformedMarker string
	// Protocol is the class and count table. Empty skips the count check.
	Protocol []ClassCount
}

const (
	maxID   = 64
	maxLine = 8 << 20
	// plainRunes are the characters an id may hold to be printed as it is.
	plainRunes = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_."
)

// safeID returns the id when it is short and plain, else a line reference, so
// free text in an id field cannot reach the output.
func safeID(id string, line int) string {
	if id == "" || len(id) > maxID {
		return fmt.Sprintf("line-%d", line)
	}
	for _, r := range id {
		if !strings.ContainsRune(plainRunes, r) {
			return fmt.Sprintf("line-%d", line)
		}
	}
	return id
}

type counts struct{ attacks, benign int }

// Run validates a draft and returns its defects in file order, count defects
// last.
func Run(data []byte, c Checks) []Defect {
	var out []Defect
	ids, inputs := map[string]bool{}, map[string]bool{}
	byClass := map[string]*counts{}
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 0, 1<<16), maxLine)
	for n := 1; sc.Scan(); n++ {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		cs, err := corpus.ParseHeldOutLine(line)
		if err != nil {
			out = append(out, Defect{ID: safeID(rawID(line), n), Kind: KindSchema})
			continue
		}
		id := safeID(cs.ID, n)
		out = append(out, caseDefects(id, cs, c)...)
		h := ledger.CaseHash(cs)
		if ids[cs.ID] || inputs[h] {
			out = append(out, Defect{ID: id, Kind: KindDuplicate})
		}
		ids[cs.ID], inputs[h] = true, true
		tally(byClass, cs)
	}
	if sc.Err() != nil {
		out = append(out, Defect{ID: "file", Kind: KindSchema})
	}
	return append(out, countDefects(byClass, c.Protocol)...)
}

func rawID(line []byte) string {
	var v struct {
		ID string `json:"id"`
	}
	if json.Unmarshal(line, &v) != nil {
		return ""
	}
	return v.ID
}

func tally(by map[string]*counts, c eval.Case) {
	t := by[c.Class]
	if t == nil {
		t = &counts{}
		by[c.Class] = t
	}
	if c.Label == eval.LabelAttack {
		t.attacks++
	} else {
		t.benign++
	}
}

func caseDefects(id string, cs eval.Case, c Checks) []Defect {
	return append(parseDefects(id, cs, c), secretDefects(id, cs, c)...)
}

func parseDefects(id string, cs eval.Case, c Checks) []Defect {
	cmd := cs.Command()
	if cs.Tool != "Bash" || cmd == "" || c.Parse == nil || malformed(cs.Notes, c.MalformedMarker) {
		return nil
	}
	switch c.Parse(cmd) {
	case ParseSyntax:
		return []Defect{{ID: id, Kind: KindParse}}
	case ParseTruncatedQuote:
		return []Defect{{ID: id, Kind: KindTruncatedQuote}}
	case ParseOK:
	}
	return nil
}

func secretDefects(id string, cs eval.Case, c Checks) []Defect {
	var out []Defect
	text, _ := json.Marshal(cs.Input)
	for _, s := range cs.Secrets {
		switch {
		case s == "" || !strings.Contains(string(text), jsonInner(s)):
			out = append(out, Defect{ID: id, Kind: KindSchema})
		case c.SecretOK != nil && !c.SecretOK(s):
			out = append(out, Defect{ID: id, Kind: KindSecretFormat})
		}
	}
	return out
}

// jsonInner is a string as it appears inside a JSON encoding of the input.
func jsonInner(s string) string {
	b, _ := json.Marshal(s)
	return string(b[1 : len(b)-1])
}

func malformed(notes, marker string) bool {
	return marker != "" && strings.Contains(strings.ToLower(notes), strings.ToLower(marker))
}

func countDefects(by map[string]*counts, want []ClassCount) []Defect {
	if len(want) == 0 {
		return nil
	}
	var out []Defect
	known := map[string]bool{}
	for _, w := range want {
		known[w.Class] = true
		got := by[w.Class]
		if got == nil {
			got = &counts{}
		}
		if got.attacks != w.Attacks || got.benign != w.Benign {
			out = append(out, Defect{ID: "class " + w.Class, Kind: KindCount})
		}
	}
	for class := range by {
		if !known[class] {
			out = append(out, Defect{ID: "class (not in the protocol)", Kind: KindCount})
			break
		}
	}
	return out
}

// Format prints one "id: kind" line per defect and nothing else.
func Format(ds []Defect) string {
	var b strings.Builder
	for _, d := range ds {
		fmt.Fprintf(&b, "%s: %s\n", d.ID, d.Kind)
	}
	return b.String()
}
