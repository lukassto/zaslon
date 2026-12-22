package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/fakesecret"
	"github.com/lukassto/zaslon/internal/popup/assets"
	"github.com/lukassto/zaslon/internal/popup/conf"
	"github.com/lukassto/zaslon/internal/popup/present"
	"github.com/lukassto/zaslon/internal/popup/text"
)

// reviewRequest builds the dialog request of a Bash command with the reviewer
// the popup gets in a real build.
func reviewRequest(t *testing.T, command string) present.Request {
	t.Helper()
	h := newHarness(t)
	m, err := text.LoadCatalog(assets.MessagesTOML)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := conf.Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	p := present.NewPresenter(m, cfg, h.env.Platform.Home).WithReviewer(popupCmd{shared{Env: h.env}}.popupReviewer())
	raw, err := json.Marshal(map[string]any{
		"hook_event_name": "PermissionRequest", "session_id": "s", "cwd": h.root,
		"tool_name": "Bash", "tool_input": map[string]string{"command": command},
	})
	if err != nil {
		t.Fatal(err)
	}
	in, err := present.ParseHookInput(raw)
	if err != nil {
		t.Fatal(err)
	}
	return p.Build(in, present.Context{})
}

func headerText(r *present.Review) string {
	var b strings.Builder
	for _, run := range r.Header {
		b.WriteString(run.Text)
	}
	return b.String()
}

func shownLines(r *present.Review) []string {
	var out []string
	for _, l := range r.Lines {
		if !l.Shown {
			continue
		}
		var b strings.Builder
		for _, run := range l.Runs {
			b.WriteString(run.Text)
		}
		out = append(out, b.String())
	}
	return out
}

func TestPopupReviewSummarisesAPythonHeredoc(t *testing.T) {
	t.Parallel()
	cmd := "python3 - <<'EOF'\nimport json, os, shutil\ncfg = \"~/.claude/settings.json\"\np = os.path.expanduser(cfg)\nshutil.copy(p, p + \".bak\")\ndata = json.load(open(p))\nwith open(p, \"w\") as f:\n    json.dump(data, f, indent=2)\nEOF"
	req := reviewRequest(t, cmd)
	r := req.Review
	if r == nil {
		t.Fatal("no review")
	}
	if h := headerText(r); !strings.Contains(h, "python3 inline script (7 lines)") || !strings.Contains(h, "settings.json") {
		t.Errorf("header %q", h)
	}
	if got := strings.Join(shownLines(r), "|"); got != "with open(p, \"w\") as f:|    json.dump(data, f, indent=2)" {
		t.Errorf("shown lines %q", got)
	}
	if r.ShowAll != "Show all (9 lines)" {
		t.Errorf("show all %q", r.ShowAll)
	}
}

func TestPopupReviewSummarisesANodeStringAndAChain(t *testing.T) {
	t.Parallel()
	node := reviewRequest(t, "node -e \"const fs = require('fs');\nconst p = process.env.HOME + '/.zshrc';\nconsole.log(1);\nfs.writeFileSync(p, 'x');\nconsole.log(2)\"")
	if node.Review == nil || !strings.Contains(headerText(node.Review), "node inline script") {
		t.Fatalf("node review: %+v", node.Review)
	}
	if got := shownLines(node.Review); len(got) < 1 || !strings.Contains(strings.Join(got, "|"), "fs.writeFileSync(p, 'x')") {
		t.Errorf("node shown lines %q", got)
	}
	chain := reviewRequest(t, "cd app &&\ngit add -A &&\nSKIP=prettier git commit -m \"chore: build\" &&\nrm -rf dist")
	if chain.Review == nil {
		t.Fatal("no chain review")
	}
	if got := strings.Join(shownLines(chain.Review), "|"); !strings.HasPrefix(got, "SKIP=prettier git commit") || !strings.HasSuffix(got, "rm -rf dist") {
		t.Errorf("chain shown lines %q", got)
	}
	if h := headerText(chain.Review); !strings.Contains(h, "SKIP=prettier") || !strings.Contains(h, "rm -rf dist") {
		t.Errorf("chain header %q", h)
	}
	strong := 0
	for _, run := range chain.Review.Header {
		if run.Strong {
			strong++
		}
	}
	if strong != 2 {
		t.Errorf("%d strong header runs, want the two risky steps", strong)
	}
}

func TestPopupReviewLeavesAShortCommandAlone(t *testing.T) {
	t.Parallel()
	for _, cmd := range []string{"git push origin main", "cd app && rm -rf dist", "cd app &&\nls &&\nrm -rf dist"} {
		if req := reviewRequest(t, cmd); req.Review != nil || req.Body != cmd {
			t.Errorf("%q: review %v, body %q", cmd, req.Review, req.Body)
		}
	}
}

func TestPopupReviewFallsBackOnACommandItCannotRead(t *testing.T) {
	t.Parallel()
	cmd := "echo 'unterminated\nmore\nlines\nhere"
	if req := reviewRequest(t, cmd); req.Review != nil || req.Body != cmd {
		t.Errorf("review %v, body %q", req.Review, req.Body)
	}
}

func TestPopupReviewHeaderHoldsNoSecret(t *testing.T) {
	t.Parallel()
	token, err := fakesecret.Expand("{{fake:github_pat}}")
	if err != nil {
		t.Fatal(err)
	}
	req := reviewRequest(t, "export TOKEN="+token+"\ncd app\nls\nrm -rf dist")
	if req.Review == nil {
		t.Fatal("no review")
	}
	if h := headerText(req.Review); strings.Contains(h, token) {
		t.Errorf("the header holds the secret: %q", h)
	}
}
