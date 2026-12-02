package settings

import (
	"fmt"
	"strconv"
	"strings"
)

// UnifiedDiff renders the change from a to b as a unified diff with the
// context and size limits of the embedded configuration. It returns the empty
// string if they are equal.
func UnifiedDiff(nameA, nameB string, a, b []byte) string {
	c := MustDefaults()
	return unifiedDiff(nameA, nameB, a, b, c.Diff.ContextLines, c.Diff.MaxCells)
}

// unifiedDiff renders a unified diff with ctx lines of context. maxCells
// bounds the memory of the line diff: settings files are small, but a huge
// one must not make the installer allocate gigabytes.
func unifiedDiff(nameA, nameB string, a, b []byte, ctx, maxCells int) string {
	if string(a) == string(b) {
		return ""
	}
	ops := diffOps(splitLines(string(a)), splitLines(string(b)), maxCells)

	var out strings.Builder
	fmt.Fprintf(&out, "--- %s\n+++ %s\n", nameA, nameB)
	for i := 0; i < len(ops); {
		if ops[i].kind == ' ' {
			i++
			continue
		}
		start, end := hunkBounds(ops, i, ctx)
		writeHunk(&out, ops, start, end)
		i = end + 1
	}
	return out.String()
}

// hunkBounds finds the hunk that starts at the change at index i: it backs
// up for context and extends while the next change is at most 2*ctx
// unchanged lines away.
func hunkBounds(ops []diffOp, i, ctx int) (start, end int) {
	last := i
	for j := i; j < len(ops) && j-last <= 2*ctx; j++ {
		if ops[j].kind != ' ' {
			last = j
		}
	}
	return max(i-ctx, 0), min(last+ctx, len(ops)-1)
}

type diffOp struct {
	kind byte // ' ', '-', '+'
	text string
}

func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	lines := strings.SplitAfter(s, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// diffOps computes an edit script by longest common subsequence, after
// trimming the common prefix and suffix. It falls back to one replace block
// when the middle is too large for the table.
func diffOps(a, b []string, maxCells int) []diffOp {
	pre := commonPrefix(a, b)
	suf := commonSuffix(a[pre:], b[pre:])
	ma, mb := a[pre:len(a)-suf], b[pre:len(b)-suf]
	ops := linesAs(' ', a[:pre])
	if len(ma)*len(mb) > maxCells {
		ops = append(ops, linesAs('-', ma)...)
		ops = append(ops, linesAs('+', mb)...)
	} else {
		ops = append(ops, lcsOps(ma, mb)...)
	}
	return append(ops, linesAs(' ', a[len(a)-suf:])...)
}

func commonPrefix(a, b []string) int {
	n := 0
	for n < len(a) && n < len(b) && a[n] == b[n] {
		n++
	}
	return n
}

func commonSuffix(a, b []string) int {
	n := 0
	for n < len(a) && n < len(b) && a[len(a)-1-n] == b[len(b)-1-n] {
		n++
	}
	return n
}

func linesAs(kind byte, lines []string) []diffOp {
	ops := make([]diffOp, 0, len(lines))
	for _, l := range lines {
		ops = append(ops, diffOp{kind, l})
	}
	return ops
}

// lcsTable fills the longest-common-subsequence lengths of a[i:] and b[j:].
func lcsTable(a, b []string) [][]int32 {
	n, m := len(a), len(b)
	t := make([][]int32, n+1)
	for i := range t {
		t[i] = make([]int32, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if a[i] == b[j] {
				t[i][j] = t[i+1][j+1] + 1
			} else {
				t[i][j] = max(t[i+1][j], t[i][j+1])
			}
		}
	}
	return t
}

func lcsOps(a, b []string) []diffOp {
	t := lcsTable(a, b)
	var ops []diffOp
	i, j := 0, 0
	for i < len(a) && j < len(b) {
		switch {
		case a[i] == b[j]:
			ops = append(ops, diffOp{' ', a[i]})
			i++
			j++
		case t[i+1][j] >= t[i][j+1]:
			ops = append(ops, diffOp{'-', a[i]})
			i++
		default:
			ops = append(ops, diffOp{'+', b[j]})
			j++
		}
	}
	ops = append(ops, linesAs('-', a[i:])...)
	return append(ops, linesAs('+', b[j:])...)
}

func writeHunk(out *strings.Builder, ops []diffOp, start, end int) {
	// Line numbers: count old and new lines before start.
	oldStart, newStart := 1, 1
	for _, o := range ops[:start] {
		if o.kind != '+' {
			oldStart++
		}
		if o.kind != '-' {
			newStart++
		}
	}
	oldN, newN := 0, 0
	for _, o := range ops[start : end+1] {
		if o.kind != '+' {
			oldN++
		}
		if o.kind != '-' {
			newN++
		}
	}
	fmt.Fprintf(out, "@@ -%s +%s @@\n", rangeStr(oldStart, oldN), rangeStr(newStart, newN))
	for _, o := range ops[start : end+1] {
		out.WriteByte(o.kind)
		out.WriteString(o.text)
		if !strings.HasSuffix(o.text, "\n") {
			out.WriteString("\n\\ No newline at end of file\n")
		}
	}
}

func rangeStr(start, n int) string {
	if n == 1 {
		return strconv.Itoa(start)
	}
	if n == 0 {
		start--
	}
	return fmt.Sprintf("%d,%d", start, n)
}
