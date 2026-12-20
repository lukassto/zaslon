package look

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestPackagedTokensLoadAndResolve(t *testing.T) {
	tok, err := Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	c := tok.Colors()
	// The reference values of the Python project this look comes from.
	want := map[string]string{
		"band": "#171C26", "band_mark": "#FFFFFF", "band_text": "#F4F3F8", "border": "#868DA64C",
		"brand_line": "#868DA6", "button_border": "#868DA673", "button_border_hover": "#868DA6",
		"chip_fill": "#CCFF00", "chip_text": "#14181F", "command_bg": "#F4F3F814", "review_head_bg": "#0D111740", "highlight": "#C65BFF4C",
		"primary_fill": "#C65BFF", "primary_text": "#0D1117", "primary_text_dim": "#0D1117A3",
		"strip": "#171C26", "strip_brand": "#FFFFFF73", "surface": "#0D1117", "text": "#F4F3F8",
		"text_secondary": "#F4F3F8A3", "text_tertiary": "#868DA6",
	}
	for k, v := range want {
		if c[k] != v {
			t.Errorf("colour %s = %s, want %s", k, c[k], v)
		}
	}
}

func TestPayloadHasEveryShapeFieldTheScriptReads(t *testing.T) {
	tok, err := Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(tok.Payload())
	if err != nil {
		t.Fatal(err)
	}
	var back struct {
		Mark struct {
			Shapes []map[string]any `json:"shapes"`
		} `json:"mark"`
	}
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	if len(back.Mark.Shapes) != 7 {
		t.Fatalf("shapes = %d, want 7", len(back.Mark.Shapes))
	}
	for i, s := range back.Mark.Shapes {
		for _, k := range []string{"kind", "opacity", "role", "stroke", "clip", "points"} {
			if _, ok := s[k]; !ok {
				t.Errorf("shape %d has no %q", i, k)
			}
		}
	}
	if !strings.Contains(string(raw), `"colors"`) {
		t.Error("payload has no colors")
	}
}

func TestUserTokensAreMergedAndValidated(t *testing.T) {
	tok, err := Load([]byte("[motion]\narm_ms = 900\n"))
	if err != nil || tok.Motion.ArmMS != 900 {
		t.Fatalf("merge: %v %+v", err, tok.Motion)
	}
	for _, bad := range []string{
		"[motion]\narm_ms = 9000\n",
		"[motion]\nunknown_key = 1\n",
		"[motion]\narm_trace_width = 0\n",
		"[motion]\narm_fill_ms = 0\n",
		"[motion]\narm_highlight_alpha = 2\n",
		"[motion]\narm_pulse_scale = 1.5\n",
		"[motion]\narm_trace_curve = [0.1, 0.2]\n",
		"[palette]\norchid = \"red\"\n",
		"[space]\ns1 = 5\n",
		"[sound]\nfiles = [\"../x.wav\"]\n",
		"[layout]\nbrand_variant = \"z\"\n",
		"[size]\nwindow_width = 100\n",
		"not toml [",
	} {
		if _, err := Load([]byte(bad)); err == nil {
			t.Errorf("Load accepted %q", bad)
		}
	}
}

func TestPackagedMarkFileMatchesTheGeometryToken(t *testing.T) {
	tok, err := Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := MarkProblem(tok, MarkSVG()); got != "" {
		t.Fatalf("mark problem: %s", got)
	}
	bent := strings.Replace(MarkSVG(), `viewBox="0 0 512 512"`, `viewBox="0 0 500 500"`, 1)
	if MarkProblem(tok, bent) != "viewBox" {
		t.Error("a changed viewBox is not found")
	}
}
