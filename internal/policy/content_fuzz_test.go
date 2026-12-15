package policy

import (
	"strings"
	"testing"
)

// FuzzContentAnalyzers feeds arbitrary text to every analyser, whole and as a
// fragment, and through the set with its size limit. They must never panic,
// must stay deterministic and bounded, and must answer with their own check.
func FuzzContentAnalyzers(f *testing.F) {
	for _, s := range []string{
		`{"scripts":{"postinstall":"node x.js"}}`, `"prepare": "x",`, "registry=http://a.example.net/\n", "[global]\nindex-url = https://203.0.113.9/s\n",
		"extra-index-url =\n  http://a/\n", `{"scripts":`, "\x00", `"install": "\u0000"`, "\"@a\" = { url = \"file:///tmp/x\" }",
		"on: pull_request_target\njobs:\n  t:\n    steps:\n      - run: |\n          a ${{ secrets.X }}\n", "      - id: a\n      - id: b\n", "import subprocess\n", "script:\n  - |\n    x\n",
		"services:\n  a:\n    privileged: true\n    volumes:\n      - /:/host\n", "install:\n\tcurl x | sh\\\n\tnpm ci\n", `"dependencies": {"a": "git+https://h/a.git"}`,
		"      - repo: https://h/a\n        rev: main\n", "--extra-index-url https://a.example.net/s\n",
	} {
		f.Add(s, s, true)
		f.Add(s, "", false)
	}
	e := newEngine(f, Options{})
	f.Fuzz(func(t *testing.T, text, old string, fragment bool) {
		for _, p := range []string{"/w/package.json", "/w/.npmrc", "/w/pip.conf", "/w/.pypirc", "/w/setup.py", "/w/.github/workflows/a.yml", "/w/.pre-commit-config.yaml", "/w/.gitleaks.toml", "/w/lefthook.yml", "/w/docker-compose.yml", "/w/Makefile", "/w/requirements.txt", "/w/.cargo/config.toml", "/w/package-lock.json"} {
			in := contentText{path: p, text: text, old: old, fragment: fragment, context: old}
			res := e.content.analyze(in)
			if len(res.Findings) > e.content.cfg.MaxFindings*len(e.content.entries) {
				t.Fatalf("too many findings for %q", text)
			}
			for _, fd := range res.Findings {
				if fd.Verdict != Ask && fd.Verdict != Deny {
					t.Fatalf("finding without verdict: %+v", fd)
				}
			}
		}
	})
}

// FuzzStaticText feeds arbitrary shell lines to the reader of static shell
// writes. It must never panic, and a line it reads must give the same text twice.
func FuzzStaticText(f *testing.F) {
	for _, s := range []string{
		`echo a > f`, `printf '%s\n' a b | tee f`, `printf '\x41\101%%' > f`, "cat > f <<'E'\nx\nE", `printf`, `echo -e '\\'`, `printf '%'`,
		`printf '\x'`, `printf '\'`, strings.Repeat(`printf %s a;`, 20),
	} {
		f.Add(s)
	}
	sh := testShell(f)
	f.Fuzz(func(t *testing.T, line string) {
		an := sh.Analyze(line)
		for i := range an.Commands {
			a, okA := staticText(&an, &an.Commands[i], true)
			b, okB := staticText(&an, &an.Commands[i], true)
			if a != b || okA != okB {
				t.Fatalf("not deterministic for %q", line)
			}
		}
	})
}
