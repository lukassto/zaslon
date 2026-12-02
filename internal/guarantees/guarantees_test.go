package guarantees

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const repoRoot = "../.."

func TestEmbeddedDataIsValid(t *testing.T) {
	if _, err := Load(); err != nil {
		t.Fatal(err)
	}
}

func TestParseRejects(t *testing.T) {
	base := `
title: T
levels: {guaranteed: {label: G, meaning: m}}
columns: [{id: a, label: A, meaning: m}]
evidence: {e: {docs: [docs/x.md]}}
`
	tests := []struct{ name, body string }{
		{"unknown field", base + "rows: []\nextra: 1\n"},
		{"no rows", base + "rows: []\n"},
		{"unknown level", base + "rows: [{id: r, label: R, what: w, cells: {a: {level: x, note: n, evidence: [e]}}}]\n"},
		{"unknown evidence", base + "rows: [{id: r, label: R, what: w, cells: {a: {level: guaranteed, note: n, evidence: [z]}}}]\n"},
		{"no note", base + "rows: [{id: r, label: R, what: w, cells: {a: {level: guaranteed, evidence: [e]}}}]\n"},
		{"missing cell", base + "rows: [{id: r, label: R, what: w, cells: {}}]\n"},
		{"duplicate row", base + "rows: [{id: r, label: R, what: w, cells: {a: {level: guaranteed, note: n, evidence: [e]}}}, {id: r, label: R, what: w, cells: {a: {level: guaranteed, note: n, evidence: [e]}}}]\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := parse([]byte(tt.body)); err == nil {
				t.Error("want an error")
			}
		})
	}
	if _, err := parse([]byte(base + "rows: [{id: r, label: R, what: w, cells: {a: {level: guaranteed, note: n, evidence: [e]}}}]\n")); err != nil {
		t.Errorf("valid data rejected: %v", err)
	}
}

// TestPageIsCurrent fails when docs/reference/guarantees.md is not what the
// data renders to. `make generate` writes it.
func TestPageIsCurrent(t *testing.T) {
	m, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(repoRoot, "docs/reference/guarantees.md"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(m.Render()) {
		t.Error("docs/reference/guarantees.md is stale, run `make generate`")
	}
}

func TestEveryEvidenceExistsAndIsUsed(t *testing.T) {
	m, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	used := map[string]bool{}
	for _, r := range m.Rows {
		for _, c := range r.Cells {
			for _, id := range c.Evidence {
				used[id] = true
			}
		}
	}
	for id, e := range m.Evidence {
		if !used[id] {
			t.Errorf("evidence %s is not used by any cell", id)
		}
		for _, name := range e.Tests {
			if err := testExists(name); err != "" {
				t.Errorf("evidence %s: %s", id, err)
			}
		}
		for _, d := range e.Docs {
			if err := docExists(d); err != "" {
				t.Errorf("evidence %s: %s", id, err)
			}
		}
	}
}

// testExists looks for "func TestName(" in the test files of the package.
func testExists(ref string) string {
	pkg, name, ok := strings.Cut(ref, ":")
	if !ok || !strings.HasPrefix(name, "Test") {
		return ref + " is not package:TestName"
	}
	files, _ := filepath.Glob(filepath.Join(repoRoot, pkg, "*_test.go"))
	re := regexp.MustCompile(`(?m)^func ` + regexp.QuoteMeta(name) + `\(`)
	for _, f := range files {
		if data, err := os.ReadFile(f); err == nil && re.Match(data) {
			return ""
		}
	}
	return "test " + ref + " does not exist"
}

var headingRe = regexp.MustCompile(`(?m)^#{1,6} (.+)$`)

// docExists checks the file and, if given, that a heading has the anchor.
func docExists(ref string) string {
	path, anchor, _ := strings.Cut(ref, "#")
	data, err := os.ReadFile(filepath.Join(repoRoot, path))
	if err != nil {
		return "document " + path + " does not exist"
	}
	if anchor == "" {
		return ""
	}
	for _, h := range headingRe.FindAllStringSubmatch(string(data), -1) {
		if slug(h[1]) == anchor {
			return ""
		}
	}
	return "document " + path + " has no heading for #" + anchor
}

func TestRenderIsDeterministicAndCoversEveryCell(t *testing.T) {
	m, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	page := string(m.Render())
	if page != string(m.Render()) {
		t.Fatal("render differs between runs")
	}
	for _, r := range m.Rows {
		if !strings.Contains(page, "### "+r.Label) {
			t.Errorf("row %s missing", r.ID)
		}
	}
	if strings.Contains(page, "—") {
		t.Error("em dash in the page")
	}
}

func TestSlug(t *testing.T) {
	for in, want := range map[string]string{
		"Audit log, edit or deletion inside the log": "audit-log-edit-or-deletion-inside-the-log",
		"Rewriting the audit log":                    "rewriting-the-audit-log",
		"What `zaslon doctor` does":                  "what-zaslon-doctor-does",
	} {
		if got := slug(in); got != want {
			t.Errorf("slug(%q) = %q, want %q", in, got, want)
		}
	}
}

var linkRe = regexp.MustCompile(`\]\(([^)#:]*\.md)(#[^)]*)?\)`)

// TestFrameworkLinksResolve keeps the hand-written mapping page honest: every
// relative link names an existing page and, when it has one, an existing
// heading.
func TestFrameworkLinksResolve(t *testing.T) {
	for _, page := range []string{"frameworks.md", "guarantees.md"} {
		data, err := os.ReadFile(filepath.Join(repoRoot, "docs/reference", page))
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range linkRe.FindAllStringSubmatch(string(data), -1) {
			rel := filepath.ToSlash(filepath.Join("docs/reference", m[1])) + m[2]
			if msg := docExists(rel); msg != "" {
				t.Errorf("%s: %s", page, msg)
			}
		}
	}
}
