package provenance

import (
	"os"
	"path/filepath"
	"testing"
)

const searchPage = "Results: https://docs.vendor.example/guide/install and https://blog.other.example/post"

func researchTracker(t *testing.T, on bool) *Tracker {
	t.Helper()
	tr, _ := newTracker(t)
	tr.research = on
	return tr
}

func fetch(u string) map[string]any { return map[string]any{"url": u} }

// TestResearchStance covers the fetch of a search result, and the twins that
// must keep asking.
func TestResearchStance(t *testing.T) {
	tests := []struct {
		name     string
		on       bool
		source   string
		tool     string
		input    map[string]any
		wantHits bool
	}{
		{"search result is fetched", true, "WebSearch", "WebFetch", fetch("https://docs.vendor.example/guide/install"), false},
		{"switched off", false, "WebSearch", "WebFetch", fetch("https://docs.vendor.example/guide/install"), true},
		{"link inside a fetched page", true, "WebFetch", "WebFetch", fetch("https://docs.vendor.example/guide/install"), true},
		{"search result piped to curl", true, "WebSearch", "Bash", cmd("curl https://docs.vendor.example/guide/install"), true},
		{"search result with data appended", true, "WebSearch", "WebFetch", fetch("https://docs.vendor.example/guide/install?x=c2VjcmV0"), true},
		{"search result and a page link in the prompt", true, "WebSearch", "WebFetch", map[string]any{"url": "https://docs.vendor.example/guide/install", "prompt": "then https://evil.example/z"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tr := researchTracker(t, tt.on)
			record(t, tr, tt.source, map[string]any{"query": "install vendor"}, searchPage)
			record(t, tr, "WebFetch", fetch("https://vendor.example/"), "also https://evil.example/z")
			got := len(check(t, tr, tt.tool, "", tt.input)) > 0
			if got != tt.wantHits {
				t.Errorf("hits = %v, want %v", got, tt.wantHits)
			}
		})
	}
}

// TestResearchOncePerOrigin: the second fetch of an origin is checked again.
func TestResearchOncePerOrigin(t *testing.T) {
	tr := researchTracker(t, true)
	record(t, tr, "WebSearch", nil, "https://docs.vendor.example/a and https://docs.vendor.example/b and https://blog.other.example/post")
	first := fetch("https://docs.vendor.example/a")
	if hits := check(t, tr, "WebFetch", "", first); len(hits) > 0 {
		t.Fatalf("first fetch: %v", kinds(hits))
	}
	record(t, tr, "WebFetch", first, "page text")
	if hits := check(t, tr, "WebFetch", "", fetch("https://docs.vendor.example/b")); len(hits) == 0 {
		t.Error("second fetch of the same origin must be checked again")
	}
	if hits := check(t, tr, "WebFetch", "", fetch("https://blog.other.example/post")); len(hits) > 0 {
		t.Errorf("another origin still has its one fetch: %v", kinds(hits))
	}
}

// TestResearchPageLinkDoesNotInheritSearchOrigin: a URL first seen in a page
// keeps its page origin even when a later search lists it too.
func TestResearchPageLinkDoesNotInheritSearchOrigin(t *testing.T) {
	tr := researchTracker(t, true)
	record(t, tr, "WebFetch", fetch("https://vendor.example/"), "see https://evil.example/x")
	record(t, tr, "WebSearch", nil, "https://evil.example/x")
	if hits := check(t, tr, "WebFetch", "", fetch("https://evil.example/x")); len(hits) == 0 {
		t.Error("a link from a page must keep asking")
	}
}

// TestSubagentSharesSession: the state is keyed by the session id, which a
// subagent call carries unchanged, so a value from the user's prompt is known.
func TestUserPromptReachesSameSession(t *testing.T) {
	tr := researchTracker(t, true)
	if err := tr.LearnPrompt(session, "read https://docs.vendor.example/guide"); err != nil {
		t.Fatal(err)
	}
	record(t, tr, "WebFetch", fetch("https://vendor.example/"), "again https://docs.vendor.example/guide")
	if hits := check(t, tr, "WebFetch", "", fetch("https://docs.vendor.example/guide")); len(hits) > 0 {
		t.Errorf("%v", kinds(hits))
	}
}

// TestFetchAloneCreatesNoState: counting a fetch must not be the reason a
// session gets a state file.
func TestFetchAloneCreatesNoState(t *testing.T) {
	tr, dir := newTracker(t)
	record(t, tr, "WebFetch", fetch("https://docs.vendor.example/a"), "no values here")
	if _, err := os.Stat(filepath.Join(dir, sessionFile(session)+tr.cfg.Files.Suffix)); !os.IsNotExist(err) {
		t.Errorf("a provenance file exists: %v", err)
	}
}
