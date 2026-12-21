package policy

import (
	"slices"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/slashpath"
)

func flat(fp Footprint) []string {
	var out []string
	for _, forms := range fp.Places {
		out = append(out, forms...)
	}
	return out
}

func TestFootprint(t *testing.T) {
	t.Parallel()
	e := newEngine(t, Options{FS: &fakeFS{links: map[string]string{"/work/proj/out": "/etc", "/work/proj/in": "/work/proj/deep"}}})
	tests := []struct {
		name  string
		call  Call
		known bool
		has   []string // forms that must be listed
	}{
		{"plain command", bash("git push --force origin main"), true, []string{"/work/proj"}},
		{"file argument", bash("cat docs/a.md"), true, []string{"/work/proj", "/work/proj/docs/a.md"}},
		{"absolute argument outside", bash("cat /etc/hosts"), true, []string{"/etc/hosts"}},
		{"dot dot argument is cleaned", bash("cat ../other/a"), true, []string{"/work/other/a"}},
		{"redirect target", bash("echo hi > /tmp/x"), true, []string{"/tmp/x"}},
		{"link out lists both forms", bash("cat out/passwd"), true, []string{"/work/proj/out/passwd", "/etc/passwd"}},
		{"link in lists both forms", bash("cat in/a"), true, []string{"/work/proj/in/a", "/work/proj/deep/a"}},
		{"home is expanded", bash("cat ~/notes.txt"), true, []string{"/home/u/notes.txt"}},
		{"cd to a literal directory", bash("cd /etc && ls"), true, []string{"/work/proj", "/etc"}},
		{"git -C moves the command", bash("git -C /srv/repo status"), true, []string{"/srv/repo"}},
		{"file tool", file("Write", true, "/work/proj/a.txt"), true, []string{"/work/proj", "/work/proj/a.txt"}},
		{"file tool outside", file("Edit", true, "/etc/hosts"), true, []string{"/etc/hosts"}},
		{"url tool has the working directory only", Call{Tool: "WebFetch", URL: "https://example.com", Cwd: testCwd, Home: testHome}, true, []string{"/work/proj"}},
		{"dynamic argument", bash("rm -rf $TARGET"), false, nil},
		{"dynamic argument in quotes", bash(`rm -rf "$TARGET/x"`), false, nil},
		{"command substitution", bash("cat $(echo /etc/hosts)"), false, nil},
		{"dynamic command word", bash("$CMD a"), false, nil},
		{"dynamic redirect", bash("echo hi > $OUT"), false, nil},
		{"dynamic directory", bash("cd $D && ls"), false, nil},
		{"unparseable", bash("echo 'unterminated"), false, nil},
		{"interpreter code", bash(`python3 -c "print(1)"`), false, nil},
		{"no working directory", Call{Tool: "Bash", Command: "ls", Home: testHome}, false, nil},
		{"relative path without a working directory", Call{Tool: "Write", Paths: []string{"a.txt"}, Write: true, Home: testHome}, false, nil},
		{"command over the limit", bash("echo " + string(make([]byte, 0)) + repeat("a", 300000)), false, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			fp := e.Footprint(tt.call)
			if fp.Known != tt.known {
				t.Fatalf("known = %v, want %v (places %v)", fp.Known, tt.known, fp.Places)
			}
			if !tt.known {
				if len(fp.Places) != 0 {
					t.Errorf("an unknown footprint lists places: %v", fp.Places)
				}
				return
			}
			got := flat(fp)
			for _, want := range tt.has {
				if !slices.Contains(got, want) {
					t.Errorf("forms %v lack %q", got, want)
				}
			}
		})
	}
}

func flatTouched(fp Footprint) []string {
	var out []string
	for _, forms := range fp.Touched {
		out = append(out, forms...)
	}
	return out
}

// TestFootprintTouched covers the paths a caller remembers about a call: the
// ones it names, not the directory it works in, and the literal ones even
// when another part of the call is computed.
func TestFootprintTouched(t *testing.T) {
	t.Parallel()
	e := newEngine(t, Options{FS: &fakeFS{links: map[string]string{"/work/proj/in": "/work/proj/deep"}}})
	tests := []struct {
		name string
		call Call
		has  []string
		not  []string
	}{
		{"relative argument", bash("cat docs/a.md"), []string{"/work/proj/docs/a.md"}, []string{"/work/proj"}},
		{"absolute argument", bash("cat /etc/hosts"), []string{"/etc/hosts"}, nil},
		{"heredoc redirect", bash("cat > conf/app.yml <<'EOF'\nx: 1\nEOF"), []string{"/work/proj/conf/app.yml"}, nil},
		{"sed in place on several files", bash("sed -i s/a/b/ one.txt sub/two.txt"), []string{"/work/proj/one.txt", "/work/proj/sub/two.txt"}, nil},
		{"link lists both forms", bash("cat in/a"), []string{"/work/proj/in/a", "/work/proj/deep/a"}, nil},
		{"file tool", file("Write", true, "/work/proj/a.txt"), []string{"/work/proj/a.txt"}, []string{"/work/proj"}},
		{"literal path next to a dynamic one", bash("cat a.txt $OTHER"), []string{"/work/proj/a.txt"}, nil},
		{"dynamic only", bash("rm -rf $TARGET"), nil, []string{"/work/proj"}},
		{"unparseable", bash("echo 'unterminated"), nil, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := flatTouched(e.Footprint(tt.call))
			for _, want := range tt.has {
				if !slices.Contains(got, want) {
					t.Errorf("touched %v lack %q", got, want)
				}
			}
			for _, no := range tt.not {
				if slices.Contains(got, no) {
					t.Errorf("touched %v hold %q", got, no)
				}
			}
		})
	}
}

func repeat(s string, n int) string {
	out := make([]byte, 0, len(s)*n)
	for range n {
		out = append(out, s...)
	}
	return string(out)
}

func TestFootprintSeesCommandsTheQuickRejectSkips(t *testing.T) {
	t.Parallel()
	e := newEngine(t, Options{})
	fp := e.Footprint(bash("ls /etc"))
	if !fp.Known || !slices.Contains(flat(fp), "/etc") {
		t.Errorf("footprint = %+v", fp)
	}
}

// FuzzFootprint checks the invariants a release relies on: no panic, no place
// when the footprint is unknown, and every listed form is rooted.
func FuzzFootprint(f *testing.F) {
	for _, s := range []string{"ls /etc", "cd /x && rm -rf y", "cat $A/b", "echo > ../../z", "git -C /a status", "sh -c 'cat /e'"} {
		f.Add(s, "/work/proj")
	}
	f.Add("cat a", "relative")
	e := newEngineForFuzz(f)
	f.Fuzz(func(t *testing.T, cmd, cwd string) {
		fp := e.Footprint(Call{Tool: "Bash", Command: cmd, Cwd: cwd, ProjectDir: cwd, Home: testHome})
		if !fp.Known && len(fp.Places) != 0 {
			t.Fatalf("unknown footprint with places %v", fp.Places)
		}
		for _, forms := range append(slices.Clone(fp.Places), fp.Touched...) {
			for _, p := range forms {
				if p == "" || (p[0] != '/' && !slashpath.Rooted(p)) {
					t.Fatalf("form %q of %q is not rooted", p, cmd)
				}
			}
		}
	})
}

func TestFootprintReportsWhatTheCallRuns(t *testing.T) {
	t.Parallel()
	e := newEngine(t, Options{})
	tests := []struct {
		name         string
		call         Call
		cmds         []string
		word, comp   bool
		guard        bool
		textContains string
	}{
		{"plain", bash("git status"), []string{"git"}, false, false, false, "git status"},
		{"path to the binary", bash("/usr/local/bin/zaslon doctor"), []string{"zaslon"}, false, false, false, ""},
		{"wrapper", bash("env -u CLAUDECODE zaslon doctor"), []string{"zaslon"}, false, false, false, ""},
		{"sudo", bash("sudo zaslon doctor"), []string{"zaslon"}, false, false, false, ""},
		{"shell string", bash("bash -c 'zaslon doctor'"), []string{"zaslon"}, false, false, false, ""},
		{"computed word", bash("$CMD a"), nil, true, false, false, ""},
		{"assigned word", bash("Z=zaslon; $Z doctor"), nil, false, false, false, "Z=zaslon"},
		{"interpreter code", bash(`python3 -c "import subprocess; subprocess.run(['zaslon','x'])"`), []string{"python3"}, false, true, false, "subprocess.run"},
		{"unparseable", bash("echo 'x"), nil, true, true, false, ""},
		{"guard rule", bash("zaslon allow list"), []string{"zaslon"}, false, false, true, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			fp := e.Footprint(tt.call)
			for _, c := range tt.cmds {
				if !slices.Contains(fp.Commands, c) {
					t.Errorf("commands %v lack %q", fp.Commands, c)
				}
			}
			if tt.word && !fp.ComputedWord || tt.comp && !fp.Computed {
				t.Errorf("computed word %v, computed %v", fp.ComputedWord, fp.Computed)
			}
			if tt.guard && !fp.GuardRule {
				t.Error("no guard rule reported")
			}
			if tt.textContains != "" && !slices.ContainsFunc(fp.Texts, func(s string) bool { return strings.Contains(s, tt.textContains) }) {
				t.Errorf("texts %v lack %q", fp.Texts, tt.textContains)
			}
		})
	}
	if fp := e.Footprint(bash(`python3 -c "print(1)"`)); !fp.InlineCode {
		t.Error("interpreter code is not reported as inline code")
	}
	if fp := e.Footprint(bash("git status")); fp.InlineCode || fp.GuardRule || fp.ComputedWord || fp.Computed {
		t.Errorf("a plain call reaches the guard: %+v", fp)
	}
}
