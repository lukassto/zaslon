package bashread

import (
	"regexp"
	"strings"
)

var (
	reasonTrailing = regexp.MustCompile(`(?is)\s+#\s*reason:[^\n]*\z`)
	assignment     = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)
)

// wordStart holds the characters after which a "#" starts a shell comment.
const wordStart = " \t\n;&|("

// skipQuoted returns the index after the quoted part that opens at start.
func skipQuoted(command string, start int) int {
	quote := command[start]
	for i := start + 1; i < len(command); i++ {
		switch {
		case command[i] == '\\' && quote == '"':
			i++
		case command[i] == quote:
			return i + 1
		}
	}
	return len(command)
}

// reasonHead returns the index after "# reason:" when the comment that starts
// at i (a "#") is a reason comment ending at end, else -1.
func reasonHead(command string, i, end int) int {
	j := i + 1
	for j < end && (command[j] == ' ' || command[j] == '\t') {
		j++
	}
	const word = "reason:"
	if j+len(word) <= end && strings.EqualFold(command[j:j+len(word)], word) {
		return j + len(word)
	}
	return -1
}

// SplitReason returns the command without its "# reason:" comments and the
// text of the last reason (empty with ok false when there is none).
//
// Only a real shell comment counts: a "#" outside quotes at the start of a
// word, also right after ";", "&", "|" or "(". It runs to the end of its line,
// so a reason after ";" is cut out and the commands around it stay. Quoted
// text is never touched, and nothing after "<<" is, because a heredoc body is
// data. With several reasons the last one that has text wins. Other comments
// stay in the command, so the box always shows everything that runs.
func SplitReason(command string) (shown, reason string, ok bool) {
	sc := &reasonScan{command: command}
	i := 0
	for i < len(command) {
		ch := command[i]
		switch {
		case ch == '\'' || ch == '"':
			end := skipQuoted(command, i)
			sc.out = append(sc.out, command[i:end])
			i = end
		case ch == '\\':
			end := min(i+2, len(command))
			sc.out = append(sc.out, command[i:end])
			i = end
		case strings.HasPrefix(command[i:], "<<"):
			sc.out = append(sc.out, command[i:])
			i = len(command)
		case ch == '#' && (i == 0 || strings.IndexByte(wordStart, command[i-1]) >= 0):
			i = sc.comment(i)
		default:
			sc.out = append(sc.out, command[i:i+1])
			i++
		}
	}
	return strings.Join(sc.out, ""), sc.reason, sc.ok
}

// reasonScan is the state of SplitReason: the output so far and the last reason.
type reasonScan struct {
	command string
	out     []string
	reason  string
	ok      bool
}

// comment handles the comment that starts at i and returns the index to go on from.
func (sc *reasonScan) comment(i int) int {
	command := sc.command
	end := len(command)
	if nl := strings.IndexByte(command[i:], '\n'); nl >= 0 {
		end = i + nl
	}
	head := reasonHead(command, i, end)
	if head < 0 {
		sc.out = append(sc.out, command[i:end])
		return end
	}
	if text := strings.TrimSpace(command[head:end]); text != "" {
		sc.reason, sc.ok = text, true
	}
	for n := len(sc.out); n > 0 && (sc.out[n-1] == " " || sc.out[n-1] == "\t"); n = len(sc.out) {
		sc.out = sc.out[:n-1]
	}
	ownLine := len(sc.out) == 0 || strings.HasSuffix(sc.out[len(sc.out)-1], "\n")
	if ownLine && end < len(command) {
		return end + 1
	}
	return end
}

// StripTrailingReason removes a trailing "# reason:" comment from a
// single-line command.
func StripTrailingReason(command string) string {
	if strings.Contains(strings.TrimSpace(command), "\n") {
		return command
	}
	return reasonTrailing.ReplaceAllString(command, "")
}

// IsAssignment says whether a word is a leading variable assignment.
func IsAssignment(word string) bool { return assignment.MatchString(word) }
