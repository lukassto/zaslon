package settings

import (
	"os"
	"strings"
	"testing"
)

func ownDoc(arg string) string {
	ev := "PreToolUse"
	if arg == "post" {
		ev = "PostToolUse"
	}
	return `"hooks":{"` + ev + `":[{"matcher":"Bash","hooks":[{"type":"command","command":"/z/zaslon hook ` + arg + `","onFailure":"block"}]}]}`
}

func src(scope Scope, body string) Source {
	return Source{Scope: scope, Path: "/" + string(scope) + ".json", Data: []byte(body)}
}

func TestAnalyze(t *testing.T) {
	both := `{` + ownDoc("pre") + `}`
	tests := []struct {
		name       string
		sources    []Source
		wantActive int
		wantInact  int
		wantSev    map[Severity]int
		wantText   string
	}{
		{"no files", nil, 0, 0, nil, ""},
		{"user only", []Source{src(ScopeUser, both)}, 1, 0, nil, ""},
		{"hooks add up across scopes", []Source{src(ScopeUser, both), src(ScopeProject, `{`+ownDoc("post")+`}`)}, 2, 0, nil, ""},
		{"disableAllHooks in user", []Source{src(ScopeUser, `{"disableAllHooks":true,`+ownDoc("pre")+`}`)}, 0, 1, map[Severity]int{SevFail: 1}, "disableAllHooks"},
		{"local false overrides user true", []Source{src(ScopeUser, `{"disableAllHooks":true,`+ownDoc("pre")+`}`), src(ScopeLocal, `{"disableAllHooks":false}`)}, 1, 0, nil, ""},
		{"project true, local absent", []Source{src(ScopeUser, both), src(ScopeProject, `{"disableAllHooks":true}`)}, 0, 1, map[Severity]int{SevFail: 1}, "project"},
		{"managed disableAllHooks kills managed hooks too", []Source{src(ScopeManaged, `{"disableAllHooks":true,`+ownDoc("pre")+`}`)}, 0, 1, map[Severity]int{SevFail: 1}, "no hook runs"},
		{"user disableAllHooks does not disable managed hooks", []Source{src(ScopeUser, `{"disableAllHooks":true}`), src(ScopeManaged, both)}, 1, 0, map[Severity]int{SevFail: 1}, ""},
		{"allowManagedHooksOnly", []Source{src(ScopeUser, both), src(ScopeManaged, `{"allowManagedHooksOnly":true}`)}, 0, 1, map[Severity]int{SevFail: 1}, "allowManagedHooksOnly"},
		{"allowManagedHooksOnly with managed zaslon", []Source{src(ScopeUser, both), src(ScopeManaged, `{"allowManagedHooksOnly":true,`+ownDoc("pre")+`}`)}, 1, 1, map[Severity]int{SevFail: 1}, ""},
		{"managed foreign hook is info", []Source{src(ScopeManaged, `{"hooks":{"PreToolUse":[{"hooks":[{"type":"command","command":"audit"}]}]}}`)}, 0, 0, map[Severity]int{SevInfo: 1}, "another tool"},
		{"broken file", []Source{src(ScopeUser, `{"hooks":[]}`)}, 0, 0, map[Severity]int{SevWarn: 1}, "ignores the whole file"},
		{"unreadable file", []Source{{Scope: ScopeUser, Path: "/u.json", Err: os.ErrPermission}}, 0, 0, map[Severity]int{SevWarn: 1}, "cannot be read"},
		{"missing file skipped", []Source{{Scope: ScopeUser, Path: "/u.json"}}, 0, 0, nil, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := Analyze(tt.sources)
			if len(a.Active) != tt.wantActive || len(a.Inactive) != tt.wantInact {
				t.Errorf("active %d inactive %d, want %d and %d: %+v", len(a.Active), len(a.Inactive), tt.wantActive, tt.wantInact, a)
			}
			got := map[Severity]int{}
			var text []string
			for _, f := range a.Findings {
				got[f.Severity]++
				text = append(text, f.Message)
			}
			for sev, n := range tt.wantSev {
				if got[sev] != n {
					t.Errorf("severity %s = %d, want %d (%v)", sev, got[sev], n, text)
				}
			}
			if tt.wantSev == nil && len(a.Findings) != 0 {
				t.Errorf("unexpected findings %v", text)
			}
			if !strings.Contains(strings.Join(text, "\n"), tt.wantText) {
				t.Errorf("findings %v lack %q", text, tt.wantText)
			}
			if !a.ManagedOpaque {
				t.Error("managed settings can come from sources a file reader cannot see")
			}
		})
	}
}

func TestActiveFor(t *testing.T) {
	a := Analyze([]Source{src(ScopeUser, `{`+ownDoc("pre")+`}`)})
	if len(a.ActiveFor("PreToolUse")) != 1 || len(a.ActiveFor("PostToolUse")) != 0 {
		t.Errorf("%+v", a)
	}
}

func findingByCode(a Analysis, code string) (Finding, bool) {
	for _, f := range a.Findings {
		if f.Code == code {
			return f, true
		}
	}
	return Finding{}, false
}

func TestAnalyzeManagedOnlyCoverage(t *testing.T) {
	bothEvents := `{"allowManagedHooksOnly":true,"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"/z/zaslon hook pre"}]}],"PostToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"/z/zaslon hook post"}]}]}}`
	user := src(ScopeUser, `{`+ownDoc("pre")+`}`)

	t.Run("covered by the managed file itself", func(t *testing.T) {
		a := Analyze([]Source{user, src(ScopeManaged, bothEvents)})
		f, ok := findingByCode(a, CodeManagedOnlyOK)
		if !ok || f.Severity != SevInfo {
			t.Fatalf("want an info finding, got %+v", a.Findings)
		}
		if len(a.Active) != 2 || len(a.Inactive) != 1 {
			t.Errorf("active %d inactive %d", len(a.Active), len(a.Inactive))
		}
	})
	t.Run("partial", func(t *testing.T) {
		a := Analyze([]Source{src(ScopeManaged, `{"allowManagedHooksOnly":true,`+ownDoc("pre")+`}`)})
		f, ok := findingByCode(a, CodeManagedOnly)
		if !ok || f.Severity != SevFail || !strings.Contains(f.Message, "PostToolUse") {
			t.Errorf("%+v", a.Findings)
		}
	})
	t.Run("none", func(t *testing.T) {
		a := Analyze([]Source{user, src(ScopeManaged, `{"allowManagedHooksOnly":true}`)})
		f, ok := findingByCode(a, CodeManagedOnly)
		if !ok || f.Severity != SevFail || !strings.Contains(f.Message, "must be deployed in the managed settings") {
			t.Errorf("%+v", a.Findings)
		}
	})
}

func TestAnalyzeDisableAllHooksSaysWhatStillRuns(t *testing.T) {
	off := src(ScopeProject, `{"disableAllHooks":true}`)
	t.Run("managed hooks run", func(t *testing.T) {
		a := Analyze([]Source{off, src(ScopeManaged, `{`+ownDoc("pre")+`}`)})
		f, ok := findingByCode(a, CodeDisableAllHooks)
		if !ok || f.Scope != ScopeProject || !strings.Contains(f.Message, "Managed hooks still run: Zaslon's managed hooks in /managed.json") {
			t.Errorf("%+v", a.Findings)
		}
	})
	t.Run("no managed hooks", func(t *testing.T) {
		a := Analyze([]Source{off})
		f, _ := findingByCode(a, CodeDisableAllHooks)
		if !strings.Contains(f.Message, "no managed Zaslon hook exists") {
			t.Errorf("%+v", f)
		}
	})
}

func TestRegistrationKeepsTheCommand(t *testing.T) {
	a := Analyze([]Source{src(ScopeUser, `{"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"/z/zaslon","args":["hook","pre"]}]}]}}`)})
	if len(a.Active) != 1 {
		t.Fatalf("%+v", a)
	}
	r := a.Active[0]
	if r.Arg != "pre" || r.Command != "/z/zaslon" || len(r.Args) != 2 || r.Binary != "/z/zaslon" {
		t.Errorf("%+v", r)
	}
	c := MustDefaults()
	if got := strings.Join(c.Argv(r.Binary, r.Arg), " "); got != "/z/zaslon hook pre" {
		t.Error(got)
	}
}
