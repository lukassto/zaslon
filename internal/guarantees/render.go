package guarantees

import (
	"fmt"
	"sort"
	"strings"
)

// levelOrder is the order of the legend, from the strongest promise down.
func levelOrder() []string { return []string{"guaranteed", "best_effort", "not_covered"} }

// Render writes the page. The output is deterministic, the generator and a
// test compare it with the file in the repository.
func (m Matrix) Render() []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "<!-- Generated from internal/guarantees/guarantees.yml by `make generate`. Do not edit. -->\n\n# %s\n\n%s\n", m.Title, strings.TrimSpace(m.Intro))
	m.renderLegend(&b)
	m.renderMatrix(&b)
	b.WriteString("\n## Details\n")
	for _, r := range m.Rows {
		m.renderRow(&b, r)
	}
	return []byte(b.String())
}

func (m Matrix) renderLegend(b *strings.Builder) {
	b.WriteString("\n## Levels\n\n")
	for _, id := range levelOrder() {
		l := m.Levels[id]
		fmt.Fprintf(b, "- **%s**: %s\n", l.Label, l.Meaning)
	}
	b.WriteString("\n## Setups\n\n")
	for _, c := range m.Columns {
		fmt.Fprintf(b, "- **%s**: %s\n", c.Label, c.Meaning)
	}
}

func (m Matrix) renderMatrix(b *strings.Builder) {
	b.WriteString("\n## Matrix\n\n| Protection |")
	for _, c := range m.Columns {
		b.WriteString(" " + c.Label + " |")
	}
	b.WriteString("\n|---|")
	for range m.Columns {
		b.WriteString("---|")
	}
	b.WriteString("\n")
	for _, r := range m.Rows {
		fmt.Fprintf(b, "| [%s](#%s) |", r.Label, slug(r.Label))
		for _, c := range m.Columns {
			b.WriteString(" " + m.Levels[r.Cells[c.ID].Level].Label + " |")
		}
		b.WriteString("\n")
	}
}

func (m Matrix) renderRow(b *strings.Builder, r Row) {
	fmt.Fprintf(b, "\n### %s\n\n%s\n\n", r.Label, r.What)
	for _, c := range m.Columns {
		cell := r.Cells[c.ID]
		fmt.Fprintf(b, "- **%s**, %s: %s %s\n", c.Label, strings.ToLower(m.Levels[cell.Level].Label), cell.Note, m.evidenceText(cell.Evidence))
	}
}

// evidenceText lists the tests and pages behind a cell. Tests link to their
// package, pages link to the document and anchor.
func (m Matrix) evidenceText(ids []string) string {
	tests, docs := map[string]bool{}, map[string]bool{}
	for _, id := range ids {
		e := m.Evidence[id]
		for _, t := range e.Tests {
			pkg, name, _ := strings.Cut(t, ":")
			tests[fmt.Sprintf("[`%s`](../../%s)", name, pkg)] = true
		}
		for _, d := range e.Docs {
			docs[fmt.Sprintf("[%s](../%s)", d, strings.TrimPrefix(d, "docs/"))] = true
		}
	}
	var parts []string
	if len(tests) > 0 {
		parts = append(parts, "Tests: "+strings.Join(sorted(tests), ", ")+".")
	}
	if len(docs) > 0 {
		parts = append(parts, "Pages: "+strings.Join(sorted(docs), ", ")+".")
	}
	return strings.Join(parts, " ")
}

func sorted(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// slug is the anchor GitHub gives a heading: lower case, spaces to hyphens,
// punctuation dropped.
func slug(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		switch {
		case r == ' ' || r == '-':
			b.WriteByte('-')
		case r == '_' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r > 127:
			b.WriteRune(r)
		}
	}
	return b.String()
}
