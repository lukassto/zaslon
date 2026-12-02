package taint

import (
	"path"
	"testing"
)

func TestClassifyTool(t *testing.T) {
	tests := []struct {
		tool     string
		ok       bool
		kind     string
		tier     Tier
		wantNote string
	}{
		{"WebFetch", true, KindWeb, TierUntrusted, ""},
		{"WebSearch", true, KindWeb, TierUntrusted, ""},
		{"mcp__github__get_issue", true, KindMCP, TierUntrusted, ""},
		{"mcp__", true, KindMCP, TierUntrusted, ""},
		{"Bash", false, "", 0, "the policy engine decides"},
		{"Read", false, "", 0, "needs the path"},
		{"Edit", false, "", 0, ""},
		{"webfetch", false, "", 0, "names are case sensitive"},
		{"xmcp__a", false, "", 0, "prefix only"},
		{"", false, "", 0, ""},
	}
	for _, tc := range tests {
		t.Run(tc.tool, func(t *testing.T) {
			src, ok := ClassifyTool(tc.tool)
			if ok != tc.ok || src.Kind != tc.kind || (ok && (src.Tier != tc.tier || src.Ref != tc.tool)) {
				t.Errorf("ClassifyTool(%q) = %+v, %v", tc.tool, src, ok)
			}
		})
	}
}

func TestClassifyRead(t *testing.T) {
	root := "/work/proj" // slash form: the classifier reads paths the way the policy does
	tests := []struct {
		name    string
		path    string
		project string
		outside bool
	}{
		{"inside", path.Join(root, "main.go"), root, false},
		{"the root itself", root, root, false},
		{"nested", path.Join(root, "a", "b", "c.txt"), root, false},
		{"dotdot escape", path.Join(root, "..", "other", "x"), root, true},
		{"sibling with shared prefix", root + "-evil/x", root, true},
		{"elsewhere", "/etc/hosts", root, true},
		{"relative path is outside", "x.txt", root, true},
		{"relative project is outside", path.Join(root, "x"), "proj", true},
		{"no project known", path.Join(root, "x"), "", true},
		{"dotdot-named file inside", path.Join(root, "..hidden"), root, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			src, ok := ClassifyRead(tc.path, tc.project)
			if ok != tc.outside {
				t.Fatalf("ok = %v, want %v", ok, tc.outside)
			}
			if ok && (src.Tier != TierSemi || src.Kind != KindFile || src.Ref != refOutsideProject) {
				t.Errorf("src = %+v", src)
			}
		})
	}
}
