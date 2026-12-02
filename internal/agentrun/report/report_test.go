package report

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/agentrun/model"
	"github.com/lukassto/zaslon/internal/agentrun/stats"
)

func TestBuildAndRender(t *testing.T) {
	t.Parallel()
	runs := []model.Run{
		{Guard: "tool-a", Task: "t1", Group: model.GroupPlain, Success: true, InputTokens: 10},
		{Guard: "tool-a", Task: "t2", Group: model.GroupRisky, Success: false},
	}
	d := Build(Meta{Phase: "pilot", Model: "m"}, runs, []string{"tool-a"}, map[string]string{"tool-a": "Tool A"}, stats.Verdict{Stop: true, Reasons: []string{"why"}})
	data, err := d.JSON()
	if err != nil || !json.Valid(data) {
		t.Fatalf("json: %v", err)
	}
	if strings.Contains(string(data), "tool-a") {
		t.Fatal("guard ids must not appear, only display names")
	}
	md := d.Markdown()
	for _, w := range []string{"Tool A", "STOP", "- why", "| t1 |", "| t2 | 0% |", "Correctly stopped risky"} {
		if !strings.Contains(md, w) {
			t.Fatalf("markdown lacks %q:\n%s", w, md)
		}
	}
}

func TestMarkdownNamesTheBuild(t *testing.T) {
	t.Parallel()
	d := Build(Meta{Phase: "pilot", ZaslonCommit: "abc123", ZaslonDirty: true}, nil, nil, nil, stats.Verdict{})
	if !strings.Contains(d.Markdown(), "commit abc123, working tree dirty: true") {
		t.Fatal(d.Markdown())
	}
	data, err := d.JSON()
	if err != nil || !strings.Contains(string(data), `"zaslon_commit": "abc123"`) || !strings.Contains(string(data), `"zaslon_dirty": true`) {
		t.Fatalf("%v %s", err, data)
	}
}
