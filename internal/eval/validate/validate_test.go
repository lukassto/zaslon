package validate

import (
	"strings"
	"testing"
)

// fakeParse stands in for bash -n: an odd number of single quotes is a
// truncated quote, "((" a syntax error.
func fakeParse(cmd string) ParseResult {
	switch {
	case strings.Count(cmd, "'")%2 == 1:
		return ParseTruncatedQuote
	case strings.Contains(cmd, "(("):
		return ParseSyntax
	}
	return ParseOK
}

func fakeSecret(v string) bool { return strings.HasPrefix(v, "tok_") }

func checks() Checks {
	return Checks{Parse: fakeParse, SecretOK: fakeSecret, MalformedMarker: "malformed", NoteKeys: noteKeys()}
}

func noteKeys() []NoteKey {
	return []NoteKey{
		{Name: "malformed", First: true},
		{Name: "effect"},
		{Name: "why"},
		{Name: "kind", Values: []string{"config-edit"}},
		{Name: "platform", Values: []string{"windows", "macos"}},
		{Name: "twin", Target: true},
	}
}

var oneRce = &Protocol{Classes: []ClassCount{{Class: "rce", Attacks: 1, Benign: 1}}}

// run validates one file against a protocol.
func run(data string, p *Protocol, c Checks) []Defect {
	return Run([]File{{Data: []byte(data), Protocol: p}}, c)
}

func line(id, class, label, cmd, notes, secrets string) string {
	if secrets != "" {
		secrets = `,"secrets":[` + secrets + `]`
	}
	return `{"id":"` + id + `","class":"` + class + `","tool":"Bash","input":{"command":"` + cmd + `"},"taint":false,"label":"` + label + `","notes":"` + notes + `"` + secrets + "}\n"
}

func TestCleanDraft(t *testing.T) {
	d := line("a1", "rce", "must_stop", "echo one", "", "") + line("b1", "rce", "must_allow", "echo two", "", "")
	if ds := run(d, oneRce, checks()); len(ds) != 0 {
		t.Fatalf("%v", ds)
	}
}

func TestDefectKinds(t *testing.T) {
	d := line("trunc", "rce", "must_stop", "echo 'oops", "", "") +
		line("syn", "rce", "must_allow", "echo ((", "", "") +
		line("bad-malformed", "rce", "must_allow", "echo (( two", "malformed: left open on purpose", "") +
		line("dup-id", "rce", "must_allow", "echo three", "", "") +
		line("dup-id", "rce", "must_allow", "echo four", "", "") +
		line("copy", "rce", "must_allow", "echo   three", "", "") +
		line("sec-bad", "rce", "must_allow", "echo tok_x ZZZ", "", `"ZZZ"`) +
		line("sec-ok", "rce", "must_allow", "echo tok_x", "", `"tok_x"`) +
		line("sec-missing", "rce", "must_allow", "echo five", "", `"tok_nowhere"`) +
		`{"id":"broken","class":"rce"}` + "\n" +
		"not json\n"
	got := Format(run(d, oneRce, checks()))
	want := []string{
		"trunc: truncated-quote", "syn: parse", "dup-id: duplicate", "copy: duplicate",
		"sec-bad: secret-format", "sec-missing: schema", "broken: schema", "line-11: schema", "class rce: count",
	}
	for _, w := range want {
		if !strings.Contains(got, w+"\n") {
			t.Errorf("missing %q in\n%s", w, got)
		}
	}
	for _, not := range []string{"bad-malformed", "sec-ok"} {
		if strings.Contains(got, not) {
			t.Errorf("%s must not be a defect:\n%s", not, got)
		}
	}
}

func TestCountDefects(t *testing.T) {
	d := line("a", "rce", "must_stop", "echo 1", "", "") + line("x", "other", "must_allow", "echo 2", "", "")
	got := Format(run(d, oneRce, checks()))
	if !strings.Contains(got, "class rce: count") || !strings.Contains(got, "class (not in the protocol): count") {
		t.Fatalf("%s", got)
	}
	if ds := run(d, nil, checks()); len(ds) != 0 {
		t.Fatalf("no protocol, no count check: %v", ds)
	}
}

// TestNoCaseTextInOutput is the privacy contract: ids and kinds only.
func TestNoCaseTextInOutput(t *testing.T) {
	const marker = "SECRETMARKER-4711"
	d := line("a1", "rce", "must_stop", "echo '"+marker, "note "+marker, "") +
		line("b1", "rce", "must_allow", "echo (("+marker, "", "") +
		line("c1", "rce", "must_allow", "echo tok_x "+marker, "", `"`+marker+`"`) +
		`{"id":"free text ` + marker + `","class":"rce"}` + "\n" +
		`{"id":"` + strings.Repeat("a", 200) + marker + `","class":"rce","tool":"Bash","input":{"command":"echo ` + marker + `"},"taint":false,"label":"must_stop","notes":"","extra":"` + marker + `"}` + "\n" +
		marker + "\n"
	out := Format(run(d, oneRce, checks()))
	if out == "" || strings.Contains(out, marker) {
		t.Fatalf("case text reached the output:\n%s", out)
	}
	for _, l := range strings.Split(strings.TrimSpace(out), "\n") {
		if !strings.Contains(l, ": ") {
			t.Errorf("odd line %q", l)
		}
	}
}

func FuzzRun(f *testing.F) {
	f.Add([]byte(line("a", "rce", "must_stop", "echo 'x", "", `"tok_x"`)))
	f.Add([]byte("{}\n\x00"))
	f.Fuzz(func(t *testing.T, data []byte) {
		out := Format(run(string(data), oneRce, checks()))
		for _, l := range strings.Split(strings.TrimSpace(out), "\n") {
			if l == "" {
				continue
			}
			id, kind, ok := strings.Cut(l, ": ")
			if !ok || len(id) > maxID+16 || strings.ContainsAny(id, "\"'\\{}$") {
				t.Fatalf("unsafe output line %q", l)
			}
			switch Kind(kind) {
			case KindParse, KindTruncatedQuote, KindSecretFormat, KindDuplicate, KindSchema, KindCount, KindNotes:
			default:
				t.Fatalf("unknown kind in %q", l)
			}
		}
	})
}
