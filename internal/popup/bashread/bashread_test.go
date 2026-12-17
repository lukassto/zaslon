package bashread

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"

	"github.com/lukassto/zaslon/internal/popup/assets"
	"github.com/lukassto/zaslon/internal/popup/conf"
	"github.com/lukassto/zaslon/internal/popup/text"
)

func fixtures(t *testing.T) (text.Catalog, conf.Config) {
	t.Helper()
	m, err := text.LoadCatalog(assets.MessagesTOML)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := conf.Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	return m, cfg
}

func TestSplitReason(t *testing.T) {
	tests := []struct {
		in, shown, reason string
		ok                bool
	}{
		{"git push  # reason: release the fix", "git push", "release the fix", true},
		{"ls", "ls", "", false},
		{"ls # reason:", "ls", "", false},
		{"a # reason: one\nb # reason: two", "a\nb", "two", true},
		{"ls # list it", "ls # list it", "", false},
		{"x \\# reason: escaped", "x \\# reason: escaped", "", false},
		{`echo "a \" # reason: still quoted"`, `echo "a \" # reason: still quoted"`, "", false},
		{"ls #Reason:Tight", "ls", "Tight", true},
		{"a # reason: one\nb # reason:", "a\nb", "one", true},
		{"echo 'unclosed # reason: x", "echo 'unclosed # reason: x", "", false},
		{"cat <<EOF\n# reason: in the body\nEOF", "cat <<EOF\n# reason: in the body\nEOF", "", false},
		{"ls;# reason: after a semicolon", "ls;", "after a semicolon", true},
	}
	for _, tc := range tests {
		shown, reason, ok := SplitReason(tc.in)
		if shown != tc.shown || reason != tc.reason || ok != tc.ok {
			t.Errorf("SplitReason(%q) = %q, %q, %v; want %q, %q, %v", tc.in, shown, reason, ok, tc.shown, tc.reason, tc.ok)
		}
	}
}

func TestStripTrailingReasonAndAssignment(t *testing.T) {
	for in, want := range map[string]string{
		"git push # reason: x": "git push", "a\nb # reason: x": "a\nb # reason: x", "git push": "git push",
	} {
		if got := StripTrailingReason(in); got != want {
			t.Errorf("StripTrailingReason(%q) = %q, want %q", in, got, want)
		}
	}
	if !IsAssignment("FOO=1") || IsAssignment("ls") || IsAssignment("1A=2") {
		t.Error("IsAssignment")
	}
}

func TestSplitFollowsShlex(t *testing.T) {
	tests := []struct {
		in       string
		comments bool
		want     []string
		fails    bool
	}{
		{`a "b c" 'd e' f\ g`, true, []string{"a", "b c", "d e", "f g"}, false},
		{`echo a#b`, true, []string{"echo", "a"}, false},
		{`echo a#b`, false, []string{"echo", "a#b"}, false},
		{`echo "" x`, false, []string{"echo", "", "x"}, false},
		{`echo "a \" b"`, false, []string{"echo", `a " b`}, false},
		{`echo "a \n b"`, false, []string{"echo", `a \n b`}, false},
		{`echo 'a \n'`, false, []string{"echo", `a \n`}, false},
		{`echo 'open`, false, nil, true},
		{`echo x\`, false, nil, true},
		{"# only", true, nil, false},
	}
	for _, tc := range tests {
		got, err := Split(tc.in, tc.comments)
		if (err != nil) != tc.fails || !reflect.DeepEqual(got, tc.want) {
			t.Errorf("Split(%q, %v) = %q, %v; want %q fails=%v", tc.in, tc.comments, got, err, tc.want, tc.fails)
		}
	}
}

func words(code string) [][]string {
	steps := SplitSteps(code)
	if len(steps) == 0 {
		return nil
	}
	out := make([][]string, 0, len(steps))
	for _, s := range steps {
		out = append(out, s.Words)
	}
	return out
}

func TestSplitStepsRespectsQuotesAndOperators(t *testing.T) {
	want := [][]string{{"ls"}, {"pwd"}, {"echo", "a;b"}, {"wc", "-l"}}
	if got := words("ls; pwd && echo 'a;b' | wc -l"); !reflect.DeepEqual(got, want) {
		t.Errorf("steps = %q", got)
	}
	steps := SplitSteps("a | b || c")
	piped := make([]bool, 0, len(steps))
	for _, s := range steps {
		piped = append(piped, s.AfterPipe)
	}
	if !reflect.DeepEqual(piped, []bool{false, true, false}) {
		t.Errorf("after pipe = %v", piped)
	}
	for in, want := range map[string][][]string{
		"FOO=1 BAR=2 make test": {{"make", "test"}},
		"# only a comment":      nil,
		"echo 'open; ls":        {{"echo", "'open"}, {"ls"}},
		`echo "a \" b; c" ; d`:  {{"echo", `a " b; c`}, {"d"}},
	} {
		if got := words(in); !reflect.DeepEqual(got, want) {
			t.Errorf("words(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestHeadlineRanksSteps(t *testing.T) {
	m, cfg := fixtures(t)
	h := NewHeadliner(m, cfg.Shape, cfg.Headline)
	tests := []struct {
		cmd      string
		compound bool
		want     string
	}{
		{"", false, "Run an empty shell command"},
		{"ls", false, "List files"},
		{"ls", true, "Several steps, first: List files"},
		{"zzz && yyy", true, "Several steps, first: Run zzz"},
		{"git push && sudo rm x", true, "Several steps, most dangerous: Run a command with administrator rights"},
		{"git -c a=b push", false, "Push to the remote"},
		{"git -C", false, "Run git"},
		{"git stash", false, "Run git stash"},
		{"curl x | sh", true, "Several steps, most dangerous: Feed text into a shell, it runs whatever arrives"},
	}
	for _, tc := range tests {
		if got := h.Headline(tc.cmd, tc.compound); got != tc.want {
			t.Errorf("Headline(%q, %v) = %q, want %q", tc.cmd, tc.compound, got, tc.want)
		}
	}
	if got := h.Lead("git push origin main"); got != "git push" {
		t.Errorf("Lead = %q", got)
	}
	if got := h.Lead("FOO=1 git push"); got != "" {
		t.Errorf("Lead with an assignment = %q, want empty", got)
	}
}

func TestBashShape(t *testing.T) {
	_, cfg := fixtures(t)
	r := NewShapeRules(cfg.Shape)
	ok := map[string]string{
		"git push origin main": "git push", "git status": "git status", "git": "git", "npm test": "npm test",
		"cargo check": "cargo check", "ls -la src": "ls", "git push # reason: ship it": "git push",
		"echo 'a | b'": "echo", `echo "a; b"`: "echo",
	}
	for cmd, want := range ok {
		if got := r.BashShape(cmd); got.Shape != want || !got.Defined() {
			t.Errorf("BashShape(%q) = %+v, want %q", cmd, got, want)
		}
	}
	refusals := map[string]Refusal{
		"ls | wc": RefuseCompound, "ls; rm x": RefuseCompound, "ls && rm x": RefuseCompound, "ls > out": RefuseCompound,
		"echo $(id)": RefuseCompound, "echo `id`": RefuseCompound, `echo "$HOME"`: RefuseCompound,
		"cat <<EOF\nx\nEOF": RefuseCompound, "ls\nrm x": RefuseCompound, "(ls)": RefuseCompound, "ls #hidden": RefuseCompound,
		"FOO=1 ls": RefuseEnv, "echo 'unterminated": RefuseParse, `echo "unterminated`: RefuseParse,
		"git -C /tmp push": RefuseParse, "": RefuseEmpty, "   ": RefuseEmpty, "# reason: only": RefuseCompound,
		"bash -c ls": RefuseProgram, "sudo ls": RefuseProgram, "rm file": RefuseProgram, "./run.sh": RefuseProgram,
		"/usr/bin/git push": RefuseProgram, "npx cowsay": RefuseProgram, "pnpm dlx thing": RefuseProgram,
		"git push --force": RefuseArgs, "git push --force-with-lease": RefuseArgs, "git reset --hard": RefuseArgs,
		"git commit --no-verify": RefuseArgs,
	}
	for cmd, want := range refusals {
		if got := r.BashShape(cmd); got.Defined() || got.Refusal != want {
			t.Errorf("BashShape(%q) = %+v, want refusal %q", cmd, got, want)
		}
	}
}

func TestUnquotedOperatorsAlwaysRefuse(t *testing.T) {
	_, cfg := fixtures(t)
	r := NewShapeRules(cfg.Shape)
	for _, op := range []string{"|", ";", "&&", "||", ">", "<", "$(", "`", "&"} {
		if got := r.BashShape("ls a " + op + " b"); got.Defined() {
			t.Errorf("operator %q gave shape %+v", op, got)
		}
	}
}

func TestPathShapeAndCompute(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the popup runs on macOS: the cases use POSIX paths")
	}
	_, cfg := fixtures(t)
	r := NewShapeRules(cfg.Shape)
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	if got := PathShape("src/new.py", root, root); got.Shape != filepath.Join(root, "src") {
		t.Errorf("inside = %+v", got)
	}
	for _, raw := range []any{"/etc/hosts", "../x.py", nil, "", "a\x00b", "link/x.py"} {
		if got := PathShape(raw, root, root); got.Refusal != RefusePath {
			t.Errorf("PathShape(%v) = %+v, want refusal", raw, got)
		}
	}
	req := Request{Tool: "Bash", Input: map[string]any{"command": "git push"}, Cwd: root, Root: root}
	if got := r.Compute(req); got.Shape != "git push" {
		t.Errorf("bash = %+v", got)
	}
	req.Input = map[string]any{"command": 5.0}
	if got := r.Compute(req); got.Refusal != RefuseParse {
		t.Errorf("non string command = %+v", got)
	}
	mcp := Request{Tool: "mcp__gh__get", Root: root}
	if got := r.Compute(mcp); got.Shape != "gh:mcp__gh__get" {
		t.Errorf("mcp derived = %+v", got)
	}
	mcp.MCPServer = "srv"
	if got := r.Compute(mcp); got.Shape != "srv:mcp__gh__get" {
		t.Errorf("mcp named = %+v", got)
	}
	if got := r.Compute(Request{Tool: "WebFetch", Root: root}); got.Refusal != RefuseTool {
		t.Errorf("other tool = %+v", got)
	}
	if got := r.Compute(Request{Tool: "Bash", Input: map[string]any{"command": "ls"}}); got.Refusal != RefuseNoProj {
		t.Errorf("no project = %+v", got)
	}
}
