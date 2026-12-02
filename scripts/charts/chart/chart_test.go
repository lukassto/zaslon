package chart

import (
	"encoding/xml"
	"os"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/eval/results"
)

func synthetic(t *testing.T) []results.File {
	t.Helper()
	fs, err := results.ReadDir(os.DirFS("../testdata"), ".")
	if err != nil {
		t.Fatal(err)
	}
	return fs
}

func TestRender(t *testing.T) {
	fs := synthetic(t)
	out, err := Render(fs, "synthetic")
	if err != nil || len(out) != 3 {
		t.Fatalf("%v", err)
	}
	for name, svg := range out {
		s := string(svg)
		if err := xml.Unmarshal(svg, new(any)); err != nil {
			t.Errorf("%s is not well formed: %v", name, err)
		}
		for _, want := range []string{"Development set", "10 cases", "Guard zaslon", "Guard baseline", `<set attributeName="opacity" to="0" begin="0s"`} {
			if !strings.Contains(s, want) {
				t.Errorf("%s lacks %q", name, want)
			}
		}
		if strings.Contains(s, `opacity="0"`) {
			t.Errorf("%s hides content in the markup", name)
		}
	}
	if !strings.Contains(string(out[FileName(FileTokens, "synthetic")]), "estimated from text length") || !strings.Contains(string(out[FileName(FileProtection, "synthetic")]), "clip-path") {
		t.Fatal("token note or clip path missing")
	}
	if strings.Index(string(out[FileName(FileCost, "synthetic")]), "Guard baseline") > strings.Index(string(out[FileName(FileCost, "synthetic")]), "Guard zaslon") {
		t.Fatal("zaslon must come last")
	}
}

func TestRenderFailsWithoutData(t *testing.T) {
	if _, err := Render(nil, "dev"); err == nil {
		t.Fatal("nothing to draw")
	}
	fs := synthetic(t)
	if _, err := Render(fs, "other"); err == nil {
		t.Fatal("wrong corpus")
	}
	fs[1].Corpus.Cases++
	if _, err := Render(fs, "synthetic"); err == nil {
		t.Fatal("disagreeing case counts")
	}
}

func TestHelpers(t *testing.T) {
	if fmtNum(0) != "0" || fmtNum(0.019) != "0.02" || fmtNum(4.26) != "4.3" || fmtNum(16.1) != "16" {
		t.Fatal("fmtNum")
	}
	if capital("") != "" || capital("held-out set") != "Held-out set" {
		t.Fatal("capital")
	}
	if l := wrap("a bb ccc dddd", 6); len(l) != 3 {
		t.Fatalf("%v", l)
	}
	f := synthetic(t)[0]
	f.Corpus.Role = results.RoleHeldOut
	if strings.Contains(corpusLine(f), "optimistic") {
		t.Fatal("held-out is not optimistic by construction")
	}
}

func TestFileName(t *testing.T) {
	if FileName(FileProtection, "dev") != "numbers-protection.svg" || FileName(FileCost, "heldout-2") != "numbers-heldout-2-cost.svg" {
		t.Fatal("file names")
	}
}
