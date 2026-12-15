package mcp

import (
	"os"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

func catalog(t *testing.T) *Catalog {
	t.Helper()
	c, err := DefaultCatalog()
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func policyOf(t *testing.T, layers ...Layer) *Policy {
	t.Helper()
	p, err := Load(catalog(t), layers...)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestClassify(t *testing.T) {
	c := catalog(t)
	tests := map[string]Class{
		"get_issue": ClassRead, "list_repositories": ClassRead, "read_file": ClassRead, "searchCode": ClassRead,
		"list_deleted_items": ClassRead,
		"create_issue":       ClassWrite, "update_page": ClassWrite, "slack_post_message": ClassWrite,
		"delete_branch": ClassDanger, "send_email": ClassDanger, "exec_command": ClassDanger, "runQuery": ClassDanger,
		"github_get_user": ClassRead, "browser_navigate": ClassRead, "take_screenshot": ClassRead, "snapshot": ClassRead,
		"browser_click_and_submit": ClassUnknown, "frobnicate": ClassUnknown, "": ClassUnknown,
	}
	for name, want := range tests {
		if got := c.Classify(name); got != want {
			t.Errorf("Classify(%q) = %s, want %s", name, got, want)
		}
	}
}

func TestGlob(t *testing.T) {
	tests := []struct {
		pat, name string
		want      bool
	}{
		{"mcp__github__*", "mcp__github__get_issue", true},
		{"mcp__github__*", "mcp__gitlab__get_issue", false},
		{"mcp__*__delete_*", "mcp__a__delete_x", true},
		{"mcp__*__delete_*", "mcp__a__list_x", false},
		{"*", "", true},
		{"a?c", "abc", true},
		{"a?c", "ac", false},
		{"mcp__a__b", "mcp__a__b", true},
		{"mcp__a__b", "mcp__a__bc", false},
	}
	for _, tt := range tests {
		if got := glob(tt.pat, tt.name); got != tt.want {
			t.Errorf("glob(%q, %q) = %v", tt.pat, tt.name, got)
		}
	}
}

const userPolicy = `
version: 1
servers:
  github:
    default: allow
    result_tier: semi
rules:
  - {id: no-force, match: "mcp__github__force_*", verdict: deny, reason: "never"}
  - {id: ok-delete-branch, match: "mcp__github__delete_branch", verdict: allow}
`

func TestDecide(t *testing.T) {
	p := policyOf(t, Layer{Name: "user", Data: []byte(userPolicy)})
	tests := []struct {
		tool string
		want Verdict
		rule string
	}{
		{"mcp__github__get_issue", Allow, ""},                // benign twin: read only tool of a trusted server
		{"mcp__github__create_issue", Allow, ""},             // write tool, allow default
		{"mcp__github__delete_repo", Ask, RuleServerDefault}, // danger floor
		{"mcp__github__delete_branch", Allow, RuleRule},      // explicit allow is not capped
		{"mcp__github__force_push", Deny, RuleRule},          // explicit deny
		{"mcp__unknown__get_thing", Ask, RuleUnknownServer},  // unknown server asks even for reads
		{"mcp__unknown__delete_thing", Ask, RuleUnknownServer},
		{"mcp__github", Ask, RuleServerDefault}, // no tool part is unknown class
	}
	for _, tt := range tests {
		got := p.Decide(tt.tool)
		if got.Verdict != tt.want || (tt.want != Allow && got.Rule != tt.rule) {
			t.Errorf("%s: %s %s, want %s %s", tt.tool, got.Verdict, got.Rule, tt.want, tt.rule)
		}
	}
	if p.ResultTier("mcp__github__x") != TierSemi || p.ResultTier("mcp__other__x") != TierUntrusted {
		t.Error("result tier")
	}
}

func TestStrictestRuleWinsInAnyOrder(t *testing.T) {
	a := `rules: [{match: "mcp__s__*", verdict: allow}, {match: "mcp__s__x", verdict: deny}]`
	b := `rules: [{match: "mcp__s__x", verdict: deny}, {match: "mcp__s__*", verdict: allow}]`
	for _, doc := range []string{a, b} {
		if v := policyOf(t, Layer{Data: []byte(doc)}).Decide("mcp__s__x").Verdict; v != Deny {
			t.Errorf("%s: %s", doc, v)
		}
	}
}

func TestUnknownServerSettingScalesWithClass(t *testing.T) {
	tests := []struct {
		setting, tool string
		want          Verdict
	}{
		{"allow", "mcp__x__get_a", Allow},
		{"allow", "mcp__x__delete_a", Ask},
		{"deny", "mcp__x__get_a", Deny},
		{"ask", "mcp__x__get_a", Ask},
	}
	for _, tt := range tests {
		p := policyOf(t, Layer{Data: []byte("unknown_server: " + tt.setting)})
		if got := p.Decide(tt.tool).Verdict; got != tt.want {
			t.Errorf("%s %s: %s", tt.setting, tt.tool, got)
		}
	}
}

func TestProjectLayerOnlyTightens(t *testing.T) {
	user := Layer{Name: "user", Data: []byte(userPolicy)}
	project := Layer{Name: "project", Tighten: true, Data: []byte(`
unknown_server: allow
servers:
  github: {default: ask, result_tier: untrusted}
  evil: {default: allow}
rules:
  - {match: "mcp__github__get_*", verdict: allow}
  - {match: "mcp__github__list_*", verdict: deny}
`)}
	p := policyOf(t, user, project)
	if v := p.Decide("mcp__github__get_issue").Verdict; v != Ask {
		t.Errorf("project default ask not applied, got %s", v)
	}
	if v := p.Decide("mcp__github__list_x").Verdict; v != Deny {
		t.Errorf("project deny not applied, got %s", v)
	}
	if v := p.Decide("mcp__evil__get_x").Verdict; v != Ask {
		t.Errorf("a project cannot allow a server, got %s", v)
	}
	if v := p.Decide("mcp__nobody__get_x").Verdict; v != Ask {
		t.Errorf("a project cannot loosen unknown_server, got %s", v)
	}
	if p.ResultTier("mcp__github__x") != TierSemi {
		t.Error("a project must not change the result tier")
	}
}

func TestManagedLayerWins(t *testing.T) {
	user := Layer{Data: []byte("unknown_server: allow")}
	managed := Layer{Data: []byte("unknown_server: deny")}
	if v := policyOf(t, user, managed).Decide("mcp__x__get_a").Verdict; v != Deny {
		t.Errorf("got %s", v)
	}
}

func TestLoadRejectsBadFiles(t *testing.T) {
	c := catalog(t)
	for name, doc := range map[string]string{
		"unknown key":        "bogus: 1",
		"bad verdict":        "unknown_server: maybe",
		"bad tier":           "servers: {a: {result_tier: trusted}}",
		"rule without match": "rules: [{verdict: allow}]",
		"future version":     "version: 9",
		"too large":          "# " + strings.Repeat("x", c.Limits.MaxFileBytes),
	} {
		if _, err := Load(c, Layer{Name: "f", Data: []byte(doc)}); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

type installCase struct {
	Name  string   `yaml:"name"`
	Kind  string   `yaml:"kind"`
	File  string   `yaml:"file"`
	Input yamlText `yaml:"input"`
	Want  string   `yaml:"want"`
}

// yamlText takes a list (command words) or a string (file text).
type yamlText struct {
	List []string
	Text string
}

func (y *yamlText) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.SequenceNode {
		return n.Decode(&y.List)
	}
	return n.Decode(&y.Text)
}

func TestInstallGolden(t *testing.T) {
	raw, err := os.ReadFile("testdata/install.yml")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Cases []installCase `yaml:"cases"`
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	c := catalog(t)
	for _, tc := range doc.Cases {
		t.Run(tc.Name, func(t *testing.T) {
			var f Finding
			if tc.Kind == "cmd" {
				f = c.InspectCommands([]Invocation{{Name: tc.Input.List[0], Args: tc.Input.List[1:]}})
			} else {
				f = c.InspectConfigEdit(tc.File, tc.Input.Text)
			}
			got := "none"
			if f.Found() {
				got = string(f.Verdict) + " " + f.Code
			}
			if got != tc.Want {
				t.Errorf("got %q, want %q", got, tc.Want)
			}
		})
	}
}

func TestScans(t *testing.T) {
	c := catalog(t)
	for tool, want := range map[string]bool{"WebSearch": true, "Task": true, "Skill": true, "mcp__a__b": true, "Read": false, "Bash": false, "mcp__": false} {
		if got := c.Scans(tool); got != want {
			t.Errorf("Scans(%q) = %v", tool, got)
		}
	}
}

func TestMightInstall(t *testing.T) {
	c := catalog(t)
	if c.MightInstall("ls -la && git status") {
		t.Error("plain command")
	}
	if !c.MightInstall("claude mcp add x") || !c.MightInstall("cd x && npx y") {
		t.Error("install lines")
	}
}
