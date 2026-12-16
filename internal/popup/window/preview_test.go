package window

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/popup/present"
)

// TestWritePreview renders the real window script offscreen (a dry run, no
// window on screen, no input) to PNG files and an index page. It runs only when
// ZASLON_POPUP_PREVIEW_DIR names a directory, so the normal test run stays quiet.
func TestWritePreview(t *testing.T) {
	dir := os.Getenv("ZASLON_POPUP_PREVIEW_DIR")
	if dir == "" {
		t.Skip("set ZASLON_POPUP_PREVIEW_DIR to write the preview")
	}
	needOsascript(t)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	script := packagedScript(t)
	scenes := []struct {
		file, title string
		many        bool
		edit        func(*present.Request)
	}{
		{"simple.png", "A simple command, two answers", false, func(r *present.Request) {
			r.Sentence, r.Body, r.BodyStrong, r.Checks = "Delete files recursively", "rm -rf build/", "rm -rf", []string{}
			r.Reason, r.ReasonGiven = "“clean the build output”", true
		}},
		{"timed.png", "A simple command with the 1 hour answer", true, func(r *present.Request) {
			r.Sentence, r.Body, r.BodyStrong, r.Checks = "Push to the remote", "git push origin main", "git push", []string{}
			r.Buttons[2].Label, r.Buttons[2].Sublabel = "Allow git push", "for 1 hour"
			r.Buttons[3].Label, r.Buttons[3].Sublabel = "Allow everything in project", "for 1 hour"
		}},
		{"long.png", "A long command with checks and a scroll cue", true, func(r *present.Request) {
			r.Sentence = "Several steps, the riskiest first: delete files recursively"
			r.Checks = []string{"Path outside the project: /etc", "Contains look-alike characters"}
		}},
	}
	page := "<!doctype html><meta charset=utf-8><title>Zaslon popup preview</title>" +
		"<body style='background:#2b2b2e;color:#ddd;font:14px -apple-system,sans-serif;padding:24px'>" +
		"<h1>Zaslon popup (Go port), rendered from the real window script</h1>\n"
	for _, s := range scenes {
		req := sampleRequest(t, s.many)
		s.edit(&req)
		payload := samplePayload(t, req, func(p map[string]any) { p["render_png"] = filepath.Join(dir, s.file) })
		if code, out, errText := runDry(t, script, payload); code != 0 || out != "dry" {
			t.Fatalf("%s: exit %d output %q stderr %s", s.file, code, out, errText)
		}
		page = strings.Join([]string{page, "<h2>", s.title, "</h2><img src='", s.file, "' style='max-width:100%'>\n"}, "")
	}
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte(page), 0o600); err != nil {
		t.Fatal(err)
	}
}
