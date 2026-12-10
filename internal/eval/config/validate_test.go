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
