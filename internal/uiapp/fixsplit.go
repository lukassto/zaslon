package uiapp

import (
	"regexp"
	"strings"
)

// codeSpan matches one `command` of a worded fix.
var codeSpan = regexp.MustCompile("`([^`]+)`")

// binaryName is the first word of a command that the dashboard offers to copy.
const binaryName = "zaslon"

// splitFix separates a worded fix into the command to copy and the sentence
// around it. The doctor words a fix as a sentence with its command in
// backticks ("Run `zaslon init`."), in every language, and the terminal output
// stays that way. The dashboard shows the command alone in a box that can be
// copied, so a Russian sentence never lands in a shell, and the sentence as
// plain text beside it. A fix without a zaslon command has no command: the
// sentence is all there is to show.
func splitFix(text string) (command, note string) {
	for _, m := range codeSpan.FindAllStringSubmatch(text, -1) {
		if c := strings.TrimSpace(m[1]); c == binaryName || strings.HasPrefix(c, binaryName+" ") {
			command = c
			break
		}
	}
	return command, strings.TrimSpace(strings.ReplaceAll(text, "`", ""))
}
