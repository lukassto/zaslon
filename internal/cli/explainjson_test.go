package cli

import (
	"encoding/json"
	"testing"
)

// TestExplainJSONIsOneDocument guards the clients that parse standard output
// (the dashboard and the analyst MCP server): a shell command must not add the
// text of the shell analysis in front of the document.
func TestExplainJSONIsOneDocument(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	if code := h.run("explain", "--json", "--", "rm -rf /"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, h.errb.String())
	}
	var doc struct {
		Schema  int    `json:"schema"`
		Verdict string `json:"verdict"`
	}
	if err := json.Unmarshal(h.out.Bytes(), &doc); err != nil || doc.Schema != 1 || doc.Verdict == "" {
		t.Fatalf("standard output is not one document: %q (%v)", h.out.String(), err)
	}
}
