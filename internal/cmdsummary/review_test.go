package cmdsummary_test

import (
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/cmdsummary"
	"github.com/lukassto/zaslon/internal/fakesecret"
	"github.com/lukassto/zaslon/internal/secrets"
)

const (
	pythonHeredoc = "python3 - <<'EOF'\nimport json, os, shutil\ncfg = \"~/.claude/settings.json\"\np = os.path.expanduser(cfg)\nshutil.copy(p, p + \".bak-before-popup\")\ndata = json.load(open(p))\ndata[\"env\"][\"ZASLON_POPUP\"] = \"on\"\nwith open(p, \"w\") as f:\n    json.dump(data, f, indent=2)\nEOF"
	skipChain     = "cd app &&\ngit add -A &&\nSKIP=prettier git commit -m \"chore: build\" &&\nrm -rf dist"
)

func review(t *testing.T, cmd string) (cmdsummary.Review, bool) {
	t.Helper()
	red, _ := secrets.Redact(cmd)
	return cmdsummary.New(nil).Review(cmd, red, 400)
}

// marked returns the text of the marked lines and the semibold parts of each.
func marked(rv cmdsummary.Review, cmd string) map[int][]string {
	lines := strings.Split(cmd, "\n")
	out := map[int][]string{}
	for _, m := range rv.Marks {
		out[m.Line] = []string{}
		for _, sp := range m.Spans {
			out[m.Line] = append(out[m.Line], lines[m.Line][sp.Start:sp.End])
		}
	}
	return out
}

func TestReviewOfAPythonHeredocMarksTheWritingLines(t *testing.T) {
	t.Parallel()
	rv, ok := review(t, pythonHeredoc)
	if !ok {
		t.Fatal("no review")
	}
	got := marked(rv, pythonHeredoc)
	if len(got) != 3 || rv.Marks[0].Weight != cmdsummary.Notable || rv.Marks[1].Weight != cmdsummary.Danger {
		t.Fatalf("marked lines %v (%v), want the copy as notable and the open and the dump line as dangerous", got, rv.Marks)
	}
	if s := got[7]; len(s) != 1 || s[0] != `open(p, "w")` {
		t.Errorf("line 7 spans %q", s)
	}
	if s := got[8]; len(s) != 1 || s[0] != "json.dump" {
		t.Errorf("line 8 spans %q", s)
	}
	var danger bool
	for _, sg := range rv.Segments {
		danger = danger || (sg.Weight == cmdsummary.Danger && strings.Contains(sg.Text, "settings.json"))
	}
	if !danger {
		t.Errorf("segments %v do not name the settings file as dangerous", rv.Segments)
	}
}

func TestReviewOfAChainMarksTheRiskySteps(t *testing.T) {
	t.Parallel()
	rv, ok := review(t, skipChain)
	if !ok {
		t.Fatal("no review")
	}
	got := marked(rv, skipChain)
	if len(got) != 2 || len(got[2]) != 1 || got[2][0] != "SKIP=prettier" || len(got[3]) != 1 || got[3][0] != "rm -rf dist" {
		t.Errorf("marks %v, want SKIP=prettier on line 2 and rm -rf dist on line 3", got)
	}
}

func TestReviewOfANodeStringMarksTheWriteAndTheFirstLine(t *testing.T) {
	t.Parallel()
	cmd := "node -e \"const fs = require('fs');\nconst p = process.env.HOME + '/.zshrc';\nconsole.log(1);\nfs.writeFileSync(p, 'x');\nconsole.log(2)\""
	rv, ok := review(t, cmd)
	if !ok {
		t.Fatal("no review")
	}
	got := marked(rv, cmd)
	if _, first := got[0]; !first {
		t.Errorf("the line that holds the program is not marked: %v", got)
	}
	if s := got[3]; len(s) != 1 || s[0] != "fs.writeFileSync(p, 'x')" {
		t.Errorf("line 3 spans %q", s)
	}
	if _, plain := got[2]; plain {
		t.Errorf("a plain line is marked: %v", got)
	}
}

func TestReviewKeepsTextItCannotReadInView(t *testing.T) {
	t.Parallel()
	cmd := "echo a\necho 'open\nstill open'\necho b"
	rv, ok := review(t, cmd)
	if !ok {
		t.Fatal("no review")
	}
	got := marked(rv, cmd)
	if _, a := got[1]; !a {
		t.Errorf("a line that cannot be read alone is folded: %v", got)
	}
	if _, a := got[3]; a {
		t.Errorf("a routine line is marked: %v", got)
	}
}

func TestReviewJoinsContinuationLines(t *testing.T) {
	t.Parallel()
	cmd := "cd x\ngit push \\\n  --force \\\n  origin main\nls"
	rv, ok := review(t, cmd)
	if !ok {
		t.Fatal("no review")
	}
	got := marked(rv, cmd)
	for _, i := range []int{1, 2, 3} {
		if _, a := got[i]; !a {
			t.Errorf("line %d of the push is not marked: %v", i, got)
		}
	}
	if len(got[1]) != 1 || got[1][0] != "git push" {
		t.Errorf("the step is not set apart: %q", got[1])
	}
}

func TestReviewTreatsHeredocBodiesAsData(t *testing.T) {
	t.Parallel()
	cmd := "cat > notes.txt <<'EOF'\nrm -rf /\nsudo reboot\nEOF\nls"
	rv, ok := review(t, cmd)
	if !ok {
		t.Fatal("no review")
	}
	got := marked(rv, cmd)
	if _, a := got[1]; a {
		t.Errorf("the body of a here-document is analysed as commands: %v", got)
	}
	if _, a := got[2]; a {
		t.Errorf("the body of a here-document is analysed as commands: %v", got)
	}
}

func TestReviewFallsBackWhenTheCommandCannotBeRead(t *testing.T) {
	t.Parallel()
	for name, cmd := range map[string]string{
		"unparseable": "echo 'unterminated\nmore\nlines\nhere",
		"empty":       "  \n ",
		"escaped":     "python3 -c \"print(\\\"a\\\")\nx = 1\ny = 2\nz = 3\"",
	} {
		if rv, ok := review(t, cmd); ok {
			t.Errorf("%s: a review of %v", name, rv)
		}
	}
}

func TestReviewHeaderNeverCarriesASecret(t *testing.T) {
	t.Parallel()
	token, err := fakesecret.Expand("{{fake:github_pat}}")
	if err != nil {
		t.Fatal(err)
	}
	cmd := "export TOKEN=" + token + "\ncd x\nls\nrm -rf dist"
	rv, ok := review(t, cmd)
	if !ok {
		t.Fatal("no review")
	}
	for _, sg := range rv.Segments {
		if strings.Contains(sg.Text, token) {
			t.Errorf("secret in the header: %q", sg.Text)
		}
	}
}
