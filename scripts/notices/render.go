package main

import (
	"fmt"
	"slices"
	"strings"
)

// document is everything the notices file is made of.
type document struct {
	header  string
	modules []component
	sources []dataSource
	data    []component
}

// render writes the notices file. The output depends on the input only, so the
// same inputs always give the same bytes.
func render(d document) string {
	var b strings.Builder
	b.WriteString(strings.TrimRight(d.header, "\n") + "\n\n")
	b.WriteString("## Go modules linked into the binary\n\n")
	writeTable(&b, d.modules, "Linked into the binary")
	b.WriteString("\n## Derived data\n\n")
	writeTable(&b, d.data, "Where it lives in this repository")
	for _, s := range d.sources {
		writeSourceDetails(&b, s)
	}
	b.WriteString("\n## Licence texts\n\n")
	writeTexts(&b, append(slices.Clone(d.modules), d.data...))
	return b.String()
}

func writeTable(b *strings.Builder, comps []component, usedHeading string) {
	fmt.Fprintf(b, "| Component | Version | SPDX | Copyright | Source | %s |\n", usedHeading)
	b.WriteString("|---|---|---|---|---|---|\n")
	for _, c := range comps {
		fmt.Fprintf(b, "| %s | %s | %s | %s | %s | %s |\n", cell(c.name), cell(c.version), cell(c.spdx),
			cell(c.copyright), cell(c.source), cell(codeList(c.usedBy)))
	}
}

func writeSourceDetails(b *strings.Builder, s dataSource) {
	fmt.Fprintf(b, "\n### %s\n\n- Taken: %s\n- Adapted: %s\n", s.name, s.taken, yesNo(s.adapted))
	fmt.Fprintf(b, "- Licence: %s, text in `%s`.\n", s.spdx, s.licenceFile)
	b.WriteString("- Files:\n")
	for _, l := range s.locations {
		if l.note == "" {
			fmt.Fprintf(b, "  - `%s`\n", l.path)
		} else {
			fmt.Fprintf(b, "  - `%s`: %s.\n", l.path, strings.TrimRight(l.note, "."))
		}
	}
	if s.regenerate != "" {
		fmt.Fprintf(b, "- Regenerate with `%s`.\n", s.regenerate)
	}
}

func yesNo(v bool) string {
	if v {
		return "yes, changed or converted"
	}
	return "no, verbatim copy"
}

func codeList(items []string) string {
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = "`" + it + "`"
	}
	return strings.Join(out, ", ")
}

// cell makes text safe inside a Markdown table cell.
func cell(s string) string {
	return strings.ReplaceAll(strings.Join(strings.Fields(s), " "), "|", `\|`)
}

type textEntry struct {
	label string
	text  string
	users []string
}

// collectTexts groups the licence texts of all components by text.
func collectTexts(comps []component) []*textEntry {
	byText := map[string]*textEntry{}
	var order []*textEntry
	for _, c := range comps {
		for _, t := range c.texts {
			e := byText[t.text]
			if e == nil {
				e = &textEntry{text: t.text, label: textLabel(t)}
				byText[t.text] = e
				order = append(order, e)
			}
			if !slices.Contains(e.users, c.name) {
				e.users = append(e.users, c.name)
			}
		}
	}
	for _, e := range order {
		slices.Sort(e.users)
	}
	slices.SortFunc(order, func(a, b *textEntry) int {
		if c := strings.Compare(strings.ToLower(a.users[0]), strings.ToLower(b.users[0])); c != 0 {
			return c
		}
		return strings.Compare(a.text, b.text)
	})
	return order
}

func textLabel(t licenceText) string {
	if len(t.ids) == 0 {
		return t.file
	}
	return strings.Join(t.ids, " and ")
}

func writeTexts(b *strings.Builder, comps []component) {
	for i, e := range collectTexts(comps) {
		fmt.Fprintf(b, "### %d. %s\n\nUsed by: %s.\n\n", i+1, e.label, strings.Join(e.users, ", "))
		fence := strings.Repeat("`", max(3, longestRun(e.text, '`')+1))
		fmt.Fprintf(b, "%stext\n%s\n%s\n\n", fence, e.text, fence)
	}
}

func longestRun(s string, r rune) int {
	best, cur := 0, 0
	for _, c := range s {
		if c == r {
			cur++
			best = max(best, cur)
		} else {
			cur = 0
		}
	}
	return best
}
