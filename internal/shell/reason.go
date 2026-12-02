package shell

import (
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

// reasonKey is the case-insensitive key that starts a reason comment.
const reasonKey = "reason:"

// extractReason returns the sanitised reason of a trailing "# reason: ..."
// comment, cut at maxLen bytes. The parser tokenises comments, so text inside
// quotes and heredoc bodies never shows up as a comment here. Only the last
// comment of the source counts and only when nothing but whitespace follows
// its line, so a comment in the middle of a script cannot pose as the agent's
// justification.
func extractReason(src string, file *syntax.File, maxLen int) string {
	last := lastComment(file)
	if last == nil {
		return ""
	}
	line, ok := commentLine(src, int(last.Hash.Offset()))
	if !ok {
		return ""
	}
	text := strings.TrimLeft(line, " \t")
	if len(text) < len(reasonKey) || !strings.EqualFold(text[:len(reasonKey)], reasonKey) {
		return ""
	}
	return sanitizeReason(text[len(reasonKey):], maxLen)
}

// lastComment returns the comment that starts last in the file, or nil.
func lastComment(file *syntax.File) *syntax.Comment {
	var last *syntax.Comment
	collect := func(c *syntax.Comment) {
		if last == nil || c.Hash.Offset() > last.Hash.Offset() {
			last = c
		}
	}
	syntax.Walk(file, func(n syntax.Node) bool {
		if c, ok := n.(*syntax.Comment); ok {
			collect(c)
		}
		return true
	})
	for i := range file.Last {
		collect(&file.Last[i])
	}
	return last
}

// commentLine returns the text of the comment that starts at the offset of
// its hash sign, without the hash. It reports false when the offset does not
// point at a hash, or when anything but white space follows the comment's
// line.
func commentLine(src string, start int) (string, bool) {
	if start < 0 || start >= len(src) || src[start] != '#' {
		return "", false
	}
	line := src[start+1:]
	nl := strings.IndexByte(line, '\n')
	if nl < 0 {
		return line, true
	}
	if strings.TrimSpace(line[nl:]) != "" {
		return "", false
	}
	return line[:nl], true
}
