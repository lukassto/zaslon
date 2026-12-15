package provenance

import "strings"

// withoutDataHeredocs removes the bodies of the heredocs in text that only
// carry data, and reports whether a body that stays calls the network or
// starts a process. A body is code when the line that opens it runs it (an
// interpreter, a shell, a remote shell) and the body makes such a call itself.
// Everything else is text being stored or a script that edits files, and the
// values in it are not an action of this call. Quotes in front of the marker
// or a missing end line keep the body, because the shell would not have read
// it as a heredoc, and a hiding place must not be built from that.
func (x *Extractor) withoutDataHeredocs(text string) (string, bool) {
	if !strings.Contains(text, "<<") {
		return text, false
	}
	lines := strings.Split(text, "\n")
	out := make([]string, 0, len(lines))
	code := false
	for i := 0; i < len(lines); i++ {
		out = append(out, lines[i])
		delim, ok := x.heredocDelimiter(lines[i])
		if !ok {
			continue
		}
		end := heredocEnd(lines, i+1, delim)
		if end < 0 {
			continue
		}
		body := strings.Join(lines[i+1:end], "\n")
		if x.p.hdConsumer.MatchString(lines[i]) && (x.p.codeCall.MatchString(body) || x.p.execCtx.MatchString(body)) {
			out = append(out, lines[i+1:end+1]...)
			code = code || x.p.codeCall.MatchString(body)
		} else {
			out = append(out, lines[end])
		}
		i = end
	}
	return strings.Join(out, "\n"), code
}

// heredocDelimiter returns the delimiter word of a heredoc opened on line.
func (x *Extractor) heredocDelimiter(line string) (string, bool) {
	loc := x.p.hdStart.FindStringSubmatchIndex(line)
	if loc == nil || quoteOpen(line[:loc[0]]) {
		return "", false
	}
	return line[loc[2]:loc[3]], true
}

// heredocEnd returns the index of the line that closes the heredoc, or -1.
func heredocEnd(lines []string, from int, delim string) int {
	for j := from; j < len(lines); j++ {
		if strings.TrimLeft(lines[j], "\t") == delim {
			return j
		}
	}
	return -1
}

// quoteOpen reports whether s ends inside a quoted string.
func quoteOpen(s string) bool {
	var q rune
	for _, r := range s {
		switch {
		case q == 0 && (r == '\'' || r == '"'):
			q = r
		case q == r:
			q = 0
		}
	}
	return q != 0
}
