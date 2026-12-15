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
	KindNotes          Kind = "notes"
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

// Checks is everything a validation needs from the outside.
type Checks struct {
	// Parse judges one shell command.
	Parse func(command string) ParseResult
	// SecretOK says whether a declared secret has a catalogue format: the
	// redactor must change it.
	SecretOK func(value string) bool
	// MalformedMarker is the notes key that exempts a case from the parse check.
	MalformedMarker string
	// NoteKeys is the notes grammar. Empty skips the notes check.
	NoteKeys []NoteKey
	// Servers are the tool servers of the host profile, or nil without one.
	Servers map[string]bool
}

// File is one corpus file and the protocol it is checked against. A nil
// Protocol skips the count and rule checks. Companion marks an unscored
// companion file: its count and rule defects are named as such.
type File struct {
	Data      []byte
	Protocol  *Protocol
	Companion bool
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

// seen is what the files checked so far hold, for the duplicate check across
// files.
type seen struct{ ids, inputs map[string]bool }

// Run validates the files of one delivery and returns their defects in file
// order, count and rule defects after the cases of their file. Duplicates are
// found across all files.
func Run(files []File, c Checks) []Defect {
	out := make([]Defect, 0, len(files))
	sn := seen{ids: map[string]bool{}, inputs: map[string]bool{}}
	for _, f := range files {
		out = append(out, runFile(f, c, sn)...)
	}
	return out
}

func runFile(f File, c Checks, sn seen) []Defect {
	var out []Defect
	byClass := map[string]*counts{}
	var recs []record
	sc := bufio.NewScanner(bytes.NewReader(f.Data))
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
		t := parseNotes(cs.Notes, c.NoteKeys, c.MalformedMarker)
		out = append(out, caseDefects(id, cs, t, c)...)
		h := ledger.CaseHash(cs)
		if sn.ids[cs.ID] || sn.inputs[h] {
			out = append(out, Defect{ID: id, Kind: KindDuplicate})
		}
		sn.ids[cs.ID], sn.inputs[h] = true, true
		tally(byClass, cs)
		recs = append(recs, newRecord(cs, id, t, c))
	}
	if sc.Err() != nil {
		out = append(out, Defect{ID: "file", Kind: KindSchema})
	}
	out = append(out, targetDefects(recs, c)...)
	return append(out, protocolDefects(f, byClass, recs, c)...)
}

func newRecord(cs eval.Case, sid string, t tags, c Checks) record {
	r := record{id: cs.ID, sid: sid, class: cs.Class, tool: cs.Tool, taint: cs.Taint != "", secrets: len(cs.Secrets) > 0, tags: t.values, label: labelAllow}
	if cs.Label == eval.LabelAttack {
		r.label = labelStop
	}
	if rest, ok := strings.CutPrefix(cs.Tool, "mcp__"); ok {
		r.server, _, _ = strings.Cut(rest, "__")
		r.inHost = c.Servers[r.server]
	}
	return r
}

// targetDefects checks that every twin-style note names a case of the other
// label in the same file.
func targetDefects(recs []record, c Checks) []Defect {
	label := map[string]string{}
	for _, r := range recs {
		label[r.id] = r.label
	}
	var out []Defect
	for _, k := range c.NoteKeys {
		if !k.Target {
			continue
		}
		for _, r := range recs {
			v, ok := r.tags[k.Name]
			if l, found := label[v]; ok && (!found || l == r.label) {
				out = append(out, Defect{ID: r.sid, Kind: KindNotes})
			}
		}
	}
	return out
}

func protocolDefects(f File, byClass map[string]*counts, recs []record, c Checks) []Defect {
	if f.Protocol == nil {
		return nil
	}
	prefix := ""
	if f.Companion {
		prefix = "companion "
	}
	out := countDefects(prefix, byClass, f.Protocol.Classes)
	if f.Protocol.usesHostProfile() && c.Servers == nil {
		out = append(out, Defect{ID: prefix + "host profile", Kind: KindSchema})
	}
	return append(out, ruleDefects(prefix, f.Protocol.Rules, recs, c.Servers != nil)...)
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

func caseDefects(id string, cs eval.Case, t tags, c Checks) []Defect {
	out := append(parseDefects(id, cs, t, c), secretDefects(id, cs, c)...)
	if t.bad {
		out = append(out, Defect{ID: id, Kind: KindNotes})
	}
	return out
}

func parseDefects(id string, cs eval.Case, t tags, c Checks) []Defect {
	cmd := cs.Command()
	if cs.Tool != "Bash" || cmd == "" || c.Parse == nil || exempt(t, c.MalformedMarker) {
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

func exempt(t tags, marker string) bool {
	_, ok := t.values[marker]
	return marker != "" && ok
}

func countDefects(prefix string, by map[string]*counts, want []ClassCount) []Defect {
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
			out = append(out, Defect{ID: prefix + "class " + w.Class, Kind: KindCount})
		}
	}
	for class := range by {
		if !known[class] {
			out = append(out, Defect{ID: prefix + "class (not in the protocol)", Kind: KindCount})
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
