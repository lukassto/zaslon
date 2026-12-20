// Package stepstest helps tests of commands that show steps with package steps.
package stepstest

import (
	"regexp"
	"strconv"
	"strings"
)

var sgr = regexp.MustCompile(`\x1b\[[0-9;]*m`)

// Screen plays terminal output on a minimal terminal (cursor up, clear line,
// newline) and returns what a person would see, without colour and without
// trailing blank lines.
func Screen(out string) string {
	var lines []string
	row := 0
	grow := func() {
		for len(lines) <= row {
			lines = append(lines, "")
		}
	}
	out = strings.NewReplacer("\x1b[?25l", "", "\x1b[?25h", "").Replace(sgr.ReplaceAllString(out, ""))
	for len(out) > 0 {
		switch {
		case strings.HasPrefix(out, "\x1b[2K"):
			grow()
			lines[row] = ""
			out = out[4:]
		case strings.HasPrefix(out, "\x1b["):
			end := strings.IndexByte(out, 'A')
			if end < 0 {
				return strings.Join(lines, "\n")
			}
			n, _ := strconv.Atoi(out[2:end])
			row = max(row-n, 0)
			out = out[end+1:]
		case out[0] == '\n':
			row++
			out = out[1:]
		default:
			grow()
			r := []rune(out)[0]
			lines[row] += string(r)
			out = out[len(string(r)):]
		}
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n ")
}

// Lines joins lines with newlines, for expected screens.
func Lines(s ...string) string { return strings.Join(s, "\n") }
