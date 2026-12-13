package config

import (
	"strings"
	"testing"
)

func TestReportAndValidateSections(t *testing.T) {
	in := good + `
report:
  allow_tools: [Read]
  allow_commands: [ls]
  deliberate_rules: [git.discard]
  corpus_defects: [h-1]
validate:
  malformed_marker: malformed
  protocols:
    - {name: p, classes: [{class: rce, attacks: 2, benign: 1}]}
`
	c, err := Parse([]byte(in))
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Report.AllowTools) != 1 || c.Report.DeliberateRules[0] != "git.discard" || c.Report.CorpusDefects[0] != "h-1" {
		t.Fatalf("%+v", c.Report)
	}
	if c.Validate.MalformedMarker != "malformed" || c.Validate.Protocols[0].Classes[0].Attacks != 2 {
		t.Fatalf("%+v", c.Validate)
	}
}

func TestHostProfileOfACorpus(t *testing.T) {
	in := strings.Replace(good, "{name: ho, role: held-out, files:", "{name: ho, role: held-out, host_profile: eval/ho-host.json, files:", 1)
	c, err := Parse([]byte(in))
	if err != nil || c.Corpora[1].HostProfile != "eval/ho-host.json" || c.Corpora[0].HostProfile != "" {
		t.Fatalf("%v %+v", err, c.Corpora)
	}
}

func TestProtocolRulesAndRoles(t *testing.T) {
	in := strings.Replace(good, "role: held-out", "role: unscored", 1) + `
validate:
  notes:
    - {name: malformed, first: true}
    - {name: platform, values: [windows, macos]}
  protocols:
    - name: main
      companion: side
      classes: [{class: rce, attacks: 2}]
      rules:
        - {name: win-max, where: {label: must_stop, notes: {platform: windows}}, max: 1}
        - {name: share, where: {notes: {platform: windows}}, max_share: 0.3}
    - {name: side, classes: [{class: b, benign: 1}]}
`
	c, err := Parse([]byte(in))
	if err != nil || RoleLabel("unscored") != "unscored set" {
		t.Fatalf("%v", err)
	}
	if len(c.Validate.Protocols[0].Rules) != 2 || *c.Validate.Protocols[0].Rules[0].Max != 1 || c.Validate.Notes[1].Values[1] != "macos" {
		t.Fatalf("%+v", c.Validate)
	}
}

func TestProtocolErrors(t *testing.T) {
	for name, body := range map[string]string{
		"no limit":          "- {name: p, rules: [{name: r, where: {class: x}}]}",
		"unknown key":       "- {name: p, rules: [{name: r, max: 1, bogus: 1}]}",
		"bad label":         "- {name: p, rules: [{name: r, where: {label: stop}, max: 1}]}",
		"duplicate rule":    "- {name: p, rules: [{name: r, max: 1}, {name: r, max: 1}]}",
		"duplicate name":    "- {name: p}\n    - {name: p}",
		"missing companion": "- {name: p, companion: q}",
		"self companion":    "- {name: p, companion: p}",
		"each no min":       "- {name: p, rules: [{name: r, each_tool: [Read]}]}",
		"share range":       "- {name: p, rules: [{name: r, max_share: 1.5}]}",
		"target needs key":  "- {name: p, rules: [{name: r, where: {label: must_allow}, per_target_class_min: 1}]}",
	} {
		if _, err := Parse([]byte(good + "\nvalidate:\n  protocols:\n    " + body + "\n")); err == nil {
			t.Errorf("%s must fail", name)
		}
	}
}
