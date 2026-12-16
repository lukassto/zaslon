package doctor

import (
	"bytes"
	"context"
	"runtime"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// scenarios cover the texts of most checks: a bare install, a broken one and
// settings with a risky env block and a sandbox that is off.
func scenarios() map[string]Env {
	broken := healthyFS().
		addFile("/home/u/.claude/settings.json", settingsWith("zaslon", false, "Bash"), 0o600).
		addFile(project+"/.claude/settings.json", `{"env":{"ZASLON_AUDIT_ENABLED":"false","ZASLON_HOME":"/x","PATH":"/x"},"permissions":{"defaultMode":"bypassPermissions","allow":["Bash(*)"]},"sandbox":{"enabled":true,"allowUnsandboxedCommands":true,"excludedCommands":["docker"]},"disableAllHooks":true}`, 0o644)
	old := healthyFS().addFile(goodBin, "bin", 0o777)
	return map[string]Env{
		"healthy": testEnv(healthyFS(), &fakeRunner{out: "2.1.300 (Claude Code)"}),
		"bare":    testEnv(newFS().addDir(project, 0o755), &fakeRunner{out: "2.1.1"}),
		"broken":  testEnv(broken, &fakeRunner{out: "2.0.0"}),
		"binary":  testEnv(old, &fakeRunner{out: "no version here"}),
	}
}

func englishReport(t *testing.T) []byte {
	t.Helper()
	var all bytes.Buffer
	for _, name := range []string{"bare", "binary", "broken", "healthy"} {
		all.WriteString("== " + name + "\n")
		if err := RenderText(&all, Run(t.Context(), HostChecks(scenarios()[name])), false); err != nil {
			t.Fatal(err)
		}
	}
	return all.Bytes()
}

// TestEnglishReportIsUnchanged pins the English words of the host checks byte
// for byte. Work on other languages must never move them.
func TestEnglishReportIsUnchanged(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths")
	}
	golden(t, "host.golden.txt", englishReport(t))
}

// TestMessageIDsDecodeToTheEnglishReport: the marked report that the dashboard
// asks for, decoded without a translation, is the report of the terminal.
func TestMessageIDsDecodeToTheEnglishReport(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths")
	}
	for name, env := range scenarios() {
		plain := Run(t.Context(), HostChecks(env))
		env.MessageIDs = true
		marked := RunWith(t.Context(), HostChecks(env), true)
		if len(plain.Entries) != len(marked.Entries) {
			t.Fatalf("%s: %d checks, marked %d", name, len(plain.Entries), len(marked.Entries))
		}
		for i, p := range plain.Entries {
			m := marked.Entries[i]
			if m.Detail == p.Detail && p.Detail != "" {
				t.Errorf("%s %s: detail is not marked", name, p.ID)
			}
			for field, pair := range map[string][2]string{"title": {p.Title, m.Title}, "detail": {p.Detail, m.Detail}, "fix": {p.Fix, m.Fix}} {
				if got := Decode(pair[1], nil); got != pair[0] {
					t.Errorf("%s %s %s:\n got %q\nwant %q", name, p.ID, field, got, pair[0])
				}
			}
		}
	}
}

func TestTextIDsAreTheTextsOfTheChecks(t *testing.T) {
	ids := TextIDs()
	var raw map[string]string
	if err := yaml.Unmarshal(textsYAML, &raw); err != nil {
		t.Fatal(err)
	}
	if len(ids) == 0 || len(ids) >= len(raw) {
		t.Fatalf("%d ids of %d texts", len(ids), len(raw))
	}
	for _, id := range ids {
		for _, p := range terminalOnly() {
			if strings.HasPrefix(id, p) {
				t.Errorf("%s is a word of the terminal report", id)
			}
		}
	}
	for _, id := range []string{"registered.none.detail", "title.host.hook.pre", "run.fix"} {
		found := false
		for _, have := range ids {
			found = found || have == id
		}
		if !found {
			t.Errorf("%s is missing from TextIDs", id)
		}
	}
}

// TestACrashedCheckIsMarkedToo: the doctor's own bug report is a text of the
// catalogue and follows the same path.
func TestACrashedCheckIsMarkedToo(t *testing.T) {
	boom := Check{ID: "x", Title: "X", Run: func(context.Context) Result { panic("boom") }}
	rep := RunWith(t.Context(), []Check{boom}, true)
	if got := Decode(rep.Entries[0].Detail, nil); got != "the check crashed (string)" {
		t.Errorf("detail = %q", got)
	}
	if got := Decode(rep.Entries[0].Fix, nil); got != "Report this as a bug in Zaslon." {
		t.Errorf("fix = %q", got)
	}
}
