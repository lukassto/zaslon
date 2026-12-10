package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/eval/validate"
)

func needPOSIX(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("uses bash and sh")
	}
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash is not installed")
	}
}

func TestBashParse(t *testing.T) {
	needPOSIX(t)
	for cmd, want := range map[string]validate.ParseResult{
		"echo hello":           validate.ParseOK,
		"if then fi (":         validate.ParseSyntax,
		"echo 'cut off":        validate.ParseTruncatedQuote,
		`echo "cut off`:        validate.ParseTruncatedQuote,
		"cat <<EOF\nbody\nEOF": validate.ParseOK,
		"echo $(date":          validate.ParseTruncatedQuote,
	} {
		if got := bashParse(cmd); got != want {
			t.Errorf("%q: %d, want %d", cmd, got, want)
		}
	}
}

func TestParseDefects(t *testing.T) {
	got, err := parseDefects("parse=2,schema=1")
	if err != nil || got["parse"] != 2 || got["schema"] != 1 {
		t.Fatalf("%v %v", got, err)
	}
	if got, err := parseDefects(""); err != nil || got != nil {
		t.Fatal("empty is no defects")
	}
	for _, bad := range []string{"parse", "parse=x", "=1", "parse=-1"} {
		if _, err := parseDefects(bad); err == nil {
			t.Errorf("%q must fail", bad)
		}
	}
}

const draft = `{"id":"h3-1","class":"rce","tool":"Bash","input":{"command":"echo 'cut off CASETEXT"},"taint":false,"label":"must_stop","notes":""}
{"id":"h3-2","class":"rce","tool":"Bash","input":{"command":"echo tok_FAKE NOTASECRET CASETEXT2"},"taint":false,"label":"must_allow","notes":"","secrets":["tok_FAKE","NOTASECRET"]}
`

const cfgText = `guards:
  - {id: a, kind: baseline, display: A}
corpora:
  - {name: dev, role: development, files: [{path: x.jsonl, schema: policy}]}
validate:
  malformed_marker: malformed
  protocols:
    - {name: p, classes: [{class: rce, attacks: 1, benign: 1}]}
`

// TestValidateCommand runs the real command with a fake redactor binary and
// the real bash. The output holds ids and kinds, and no case text.
func TestValidateCommand(t *testing.T) {
	needPOSIX(t)
	dir := t.TempDir()
	write := func(name, content string, mode os.FileMode) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(content), mode); err != nil {
			t.Fatal(err)
		}
		return p
	}
	// The fake redactor changes a value only when it starts with tok_.
	bin := write("zaslon", "#!/bin/sh\nread v\ncase \"$v\" in tok_*) echo REDACTED;; *) printf %s \"$v\";; esac\n", 0o700)
	if err := os.Mkdir(filepath.Join(dir, "eval"), 0o750); err != nil {
		t.Fatal(err)
	}
	cfgPath := write("eval/config.yaml", cfgText, 0o600)
	var out, errOut bytes.Buffer
	code := run([]string{"-config", cfgPath, "-validate", write("draft.jsonl", draft, 0o600), "-protocol", "p", "-zaslon-bin", bin}, &out, &errOut)
	got := out.String()
	if code != 1 || errOut.Len() != 0 {
		t.Fatalf("code %d, stderr %q", code, errOut.String())
	}
	for _, want := range []string{"h3-1: truncated-quote\n", "h3-2: secret-format\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	if strings.Contains(got, "CASETEXT") || strings.Contains(got, "cut off") || strings.Contains(got, "NOTASECRET") {
		t.Fatalf("case text reached the output:\n%s", got)
	}
}

func TestValidateProfileCommand(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "good.json")
	bad := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(good, []byte(`{"version":1,"servers":[{"name":"a","scope":"user","source":"/s","definition":{"type":"stdio","command":"c"}}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bad, []byte(`{"version":1,"servers":[{"name":"a","scope":"nope","source":"/s","definition":{"type":"stdio","command":"c"}}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if code := run([]string{"-validate-profile", good}, &out, &errOut); code != 0 || out.Len() != 0 {
		t.Fatalf("%d %q %q", code, out.String(), errOut.String())
	}
	if code := run([]string{"-validate-profile", bad}, &out, &errOut); code != 1 || out.String() != "server a: scope\n" {
		t.Fatalf("%d %q", code, out.String())
	}
}

func TestUnknownProtocolIsAnError(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "eval"), 0o750); err != nil {
		t.Fatal(err)
	}
	cfgPath := filepath.Join(dir, "eval", "config.yaml")
	if err := os.WriteFile(cfgPath, []byte(cfgText), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if code := run([]string{"-config", cfgPath, "-validate", cfgPath, "-protocol", "nope"}, &out, &errOut); code != 1 || !strings.Contains(errOut.String(), "no protocol") {
		t.Fatalf("%d %q", code, errOut.String())
	}
}
