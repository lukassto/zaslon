package cli

import (
	"flag"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/taint"
)

var updateCompletionGolden = flag.Bool("update-completion-golden", false, "rewrite testdata/completion_*.golden")

func TestCompletionScriptsGolden(t *testing.T) {
	t.Parallel()
	for _, shell := range []string{"zsh", "bash", "fish"} {
		t.Run(shell, func(t *testing.T) {
			t.Parallel()
			h := newHarness(t)
			if code := h.run("completion", shell); code != ExitOK {
				t.Fatalf("exit %d: %s", code, h.errb)
			}
			if h.errb.Len() != 0 {
				t.Errorf("stderr: %s", h.errb)
			}
			path := filepath.Join("testdata", "completion_"+shell+".golden")
			if *updateCompletionGolden {
				if err := os.WriteFile(path, h.out.Bytes(), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("%v: run go test ./internal/cli -run CompletionScripts -update-completion-golden", err)
			}
			if h.out.String() != string(want) {
				t.Errorf("%s script differs from %s, run with -update-completion-golden and review the diff.\n%s", shell, path, h.out)
			}
		})
	}
}

func TestCompletionScriptsCallTheHiddenCommand(t *testing.T) {
	t.Parallel()
	for shell, script := range completionScripts() {
		if !strings.Contains(script, hiddenComplete) {
			t.Errorf("%s script does not call %s", shell, hiddenComplete)
		}
	}
}

func TestCompletionCommandArguments(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		args []string
		code int
	}{
		{"no shell", nil, ExitUsage},
		{"unknown shell", []string{"powershell"}, ExitUsage},
		{"two shells", []string{"zsh", "bash"}, ExitUsage},
		{"help", []string{"--help"}, ExitOK},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			h := newHarness(t)
			if code := h.run(append([]string{"completion"}, tc.args...)...); code != tc.code {
				t.Fatalf("exit %d, want %d", code, tc.code)
			}
			stream := h.errb.String()
			if tc.code == ExitOK {
				stream = h.out.String()
			}
			h.mustContain("usage", stream, "usage: zaslon completion zsh|bash|fish", `eval "$(zaslon completion zsh)"`)
		})
	}
}

func TestCompletionDataParses(t *testing.T) {
	t.Parallel()
	d := loadCompletionData()
	if len(d.FlagKinds) == 0 || len(d.Positionals) == 0 {
		t.Fatalf("data/completion.yml gave %+v", d)
	}
	for key, kind := range d.FlagKinds {
		if len(strings.Fields(key)) != 2 || !slices.Contains([]valueKind{kindSession, kindRule, kindGrant, kindFile, kindDir}, kind) {
			t.Errorf("flag_kinds %q: %q", key, kind)
		}
	}
}

// complete runs the hidden command and returns the candidate values, the
// descriptions by value and the directive.
func complete(t *testing.T, h *harness, words ...string) (values []string, descs map[string]string, directive string) {
	t.Helper()
	if code := h.run(append([]string{hiddenComplete}, words...)...); code != ExitOK {
		t.Fatalf("exit %d: %s", code, h.errb)
	}
	if h.errb.Len() != 0 {
		t.Errorf("stderr: %s", h.errb)
	}
	lines := strings.Split(strings.TrimSuffix(h.out.String(), "\n"), "\n")
	directive = strings.TrimPrefix(lines[len(lines)-1], ":")
	descs = map[string]string{}
	for _, l := range lines[:len(lines)-1] {
		v, d, _ := strings.Cut(l, "\t")
		values = append(values, v)
		descs[v] = d
	}
	return values, descs, directive
}

func TestCompleteCandidates(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name      string
		words     []string
		want      []string // exactly these values, in this order
		contain   []string // at least these values
		absent    []string
		directive string
	}{
		{name: "empty line lists the commands", words: []string{""}, contain: []string{"init", "taint", "completion", "scan-text"}, absent: []string{hiddenComplete}, directive: "0"},
		{name: "command prefix", words: []string{"ta"}, want: []string{"taint"}, directive: "0"},
		{name: "subcommands in usage order", words: []string{"taint", ""}, want: []string{"list", "status", "release", "clear"}, directive: "0"},
		{name: "shells", words: []string{"completion", ""}, want: []string{"zsh", "bash", "fish"}, directive: "0"},
		{name: "shell prefix", words: []string{"completion", "f"}, want: []string{"fish"}, directive: "0"},
		{name: "flags of one subcommand", words: []string{"taint", "clear", "--"}, want: []string{"--session", "--all", "--yes"}, directive: "0"},
		{name: "a flag already given is not offered again", words: []string{"taint", "clear", "--all", "--"}, want: []string{"--session", "--yes"}, directive: "0"},
		{name: "flags without a dash on a flat command", words: []string{"doctor", ""}, want: []string{"--json", "--update-check", "--timing", "--message-ids"}, directive: "0"},
		{name: "fixed choices", words: []string{"explain", "--taint", ""}, want: []string{"none", "semi", "untrusted"}, directive: "0"},
		{name: "fixed choice prefix", words: []string{"explain", "--taint", "un"}, want: []string{"untrusted"}, directive: "0"},
		{name: "choice after an equals sign", words: []string{"init", "--scope=p"}, want: []string{"--scope=project"}, directive: "0"},
		{name: "a flag value is not a subcommand", words: []string{"audit", "export", "--format", ""}, want: []string{"json", "csv", "otlp-json"}, directive: "0"},
		{name: "alternatives of one usage line", words: []string{"hook", ""}, want: []string{"pre", "post", "prompt"}, directive: "0"},
		{name: "nested subcommands", words: []string{"popup", "windows", ""}, want: []string{"list", "revoke", "revoke-all"}, directive: "0"},
		{name: "a path asks for files", words: []string{"test", ""}, directive: "1"},
		{name: "a flag with a path asks for files", words: []string{"audit", "verify", "--file", ""}, directive: "1"},
		{name: "a directory flag asks for directories", words: []string{"grant", "add", "AGENTS.md", "--under", ""}, directive: "2"},
		{name: "unknown command", words: []string{"nope", ""}, directive: "0"},
		{name: "hidden command is no command", words: []string{"__complete", ""}, directive: "0"},
		{name: "unknown flag value", words: []string{"doctor", "--bogus", ""}, want: []string{"--json", "--update-check", "--timing", "--message-ids"}, directive: "0"},
		{name: "rule ids", words: []string{"allow", "--rule", "selfprotect.zaslon-cl"}, want: []string{"selfprotect.zaslon-cli"}, directive: "0"},
		{name: "no grants yet", words: []string{"grant", "revoke", ""}, directive: "0"},
		{name: "no sessions yet", words: []string{"taint", "clear", "--session", ""}, directive: "0"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			h := newHarness(t)
			got, _, dir := complete(t, h, tc.words...)
			if tc.want != nil && !slices.Equal(got, tc.want) {
				t.Errorf("candidates %v, want %v", got, tc.want)
			}
			for _, w := range tc.contain {
				if !slices.Contains(got, w) {
					t.Errorf("%q is missing from %v", w, got)
				}
			}
			for _, w := range tc.absent {
				if slices.Contains(got, w) {
					t.Errorf("%q must not be offered", w)
				}
			}
			if dir != tc.directive {
				t.Errorf("directive %q, want %q", dir, tc.directive)
			}
		})
	}
}

func TestCompleteDescriptions(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	_, descs, _ := complete(t, h, "")
	if !strings.Contains(descs["doctor"], "check the installation") {
		t.Errorf("command description: %q", descs["doctor"])
	}
	_, descs, _ = complete(t, h, "taint", "")
	if !strings.Contains(descs["clear"], "forget the state of one session") || strings.ContainsAny(descs["clear"], "\t\n") {
		t.Errorf("subcommand description: %q", descs["clear"])
	}
	_, descs, _ = complete(t, h, "allow", "--")
	if !strings.Contains(descs["--rule"], "the rule to cover") {
		t.Errorf("flag description: %q", descs["--rule"])
	}
}

func TestCompleteSessionsNewestFirstAndShort(t *testing.T) {
	t.Parallel()
	h, _ := taintHarness(t)
	got, descs, dir := complete(t, h, "taint", "clear", "--session", "")
	if len(got) != 2 || dir != "0" {
		t.Fatalf("candidates %v directive %s", got, dir)
	}
	for _, id := range []string{"raw-session-one", "raw-session-two"} {
		if !slices.Contains(got, taint.SessionID(id)[:shortID]) {
			t.Errorf("short id of %s is missing from %v", id, got)
		}
	}
	h.mustNotContain("stdout", h.out.String(), "raw-session")
	for v, d := range descs {
		if len(v) != shortID || strings.Contains(d, "WebFetch") {
			t.Errorf("candidate %q %q shows more than the short id and an age", v, d)
		}
	}
	// A prefix narrows the list, as the shell would.
	first := got[0]
	if one, _, _ := complete(t, h, "taint", "clear", "--session", first[:4]); !slices.Contains(one, first) {
		t.Errorf("prefix %q lost %q: %v", first[:4], first, one)
	}
	if two, _, _ := complete(t, h, "taint", "status", "--session="+first[:4]); !slices.Contains(two, "--session="+first) {
		t.Errorf("equals form: %v", two)
	}
}

func TestCompleteGrantIDs(t *testing.T) {
	t.Parallel()
	h, scope := grantHarness(t)
	h.env.Tty = answers("yes")
	if code := h.run("grant", "add", "AGENTS.md", "--under", scope, "--for", "2h"); code != ExitOK {
		t.Fatalf("grant add: %d %s", code, h.errb)
	}
	id := between(t, string(h.fs.files[h.grantsFile()]), `"id": "`, `"`)
	writes := h.fs.writes
	got, descs, _ := complete(t, h, "grant", "revoke", "")
	if !slices.Equal(got, []string{id}) || descs[id] == "" {
		t.Errorf("grant revoke: %v %v", got, descs)
	}
	if h.fs.writes != writes {
		t.Error("completion wrote a file")
	}
}

func TestCompleteSurvivesBrokenStores(t *testing.T) {
	t.Parallel()
	h, _ := grantHarness(t)
	h.fs.files[h.grantsFile()] = []byte("{not json")
	if got, _, dir := complete(t, h, "grant", "revoke", ""); len(got) != 0 || dir != "0" {
		t.Errorf("broken grants file: %v %s", got, dir)
	}
	h.vars["ZASLON_STATE_DIR"] = filepath.Join(h.root, "missing")
	if got, _, _ := complete(t, h, "taint", "clear", "--session", ""); len(got) != 0 {
		t.Errorf("missing state directory: %v", got)
	}
}

var longFlags = regexp.MustCompile(`--[a-z][a-z0-9-]*`)

// TestCompletionCoversRegistry fails when a registered command, a subcommand
// word or a long flag of a usage text is missing from the candidates, like
// TestCLIReferenceCoversEveryCommand does for the docs.
func TestCompletionCoversRegistry(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	top, _, _ := complete(t, h, "")
	specs := shared{Env: h.env}.commandSpecs(loadCompletionData().FlagKinds)
	if len(specs) != len(Names()) {
		t.Fatalf("%d specs for %d commands", len(specs), len(Names()))
	}
	for _, name := range Names() {
		if !slices.Contains(top, name) {
			t.Errorf("command %q is not offered", name)
		}
	}
	for _, sp := range specs {
		if sp.Desc == "" {
			t.Errorf("command %q has no row in the main usage text", sp.Name)
		}
		usage := h.env.Msg.Text(usageKey(sp.Name))
		want := map[string]bool{}
		for _, f := range longFlags.FindAllString(usage, -1) {
			want[f] = true
		}
		got := map[string]bool{}
		for _, f := range sp.Forms {
			words := append([]string{sp.Name}, f.Path...)
			// Every word of the path must be offered by the level above it.
			for i := range f.Path {
				level, _, _ := complete(t, h, append(slices.Clone(words[:i+1]), "")...)
				if !slices.Contains(level, f.Path[i]) {
					t.Errorf("%s: %q is not offered after %v", sp.Name, f.Path[i], words[:i+1])
				}
			}
			flags, _, _ := complete(t, h, append(slices.Clone(words), "--")...)
			for _, fl := range flags {
				got[fl] = true
			}
		}
		for f := range want {
			// Prose may name a flag of another command, so only the usage lines count.
			if usageLineMentions(usage, sp.Name, f) && !got[f] {
				t.Errorf("%s: flag %s of the usage text is not offered", sp.Name, f)
			}
		}
	}
}

// usageLineMentions reports whether a usage line of the command names the flag.
func usageLineMentions(usage, name, flagName string) bool {
	for _, l := range usageLines(name, usage) {
		if slices.Contains(longFlags.FindAllString(l, -1), flagName) {
			return true
		}
	}
	return false
}
