package policy

import (
	"slices"
	"strconv"
	"strings"

	"github.com/lukassto/zaslon/internal/shell"
)

// Static shell writes: the text of `echo`, `printf` or a heredoc that a
// redirect or `tee` puts into a file is known, so it is read like the text of
// a Write call. Text that depends on a variable or a substitution is not known
// and is not analysed here, the dynamic-command rules ask about such lines.

// commandTexts lists the texts a command writes into files that have an analyser.
func (e *Engine) commandTexts(u *unit) []contentText {
	c := u.cmd
	var out []contentText
	for _, rd := range c.Redirects {
		if rd.Dynamic || rd.IsDescriptor() || !e.writes(rd.Op) {
			continue
		}
		out = e.appendText(out, u, rd.Target, rd.Op != ">" && rd.Op != ">|")
	}
	if u.commandName() == "tee" {
		appendMode := slices.Contains(c.Args, "-a") || slices.Contains(c.Args, "--append")
		for i, a := range c.Args {
			if !strings.HasPrefix(a, "-") && !slices.Contains(c.DynamicArgs, i) {
				out = e.appendText(out, u, a, appendMode)
			}
		}
	}
	return out
}

// appendText adds the static text of the unit's command for a file, if any.
func (e *Engine) appendText(out []contentText, u *unit, target string, appendMode bool) []contentText {
	p := u.env.abs(unquote(target))
	if len(e.content.matching(p)) == 0 {
		return out
	}
	text, ok := staticText(u.an, u.cmd, true)
	if !ok {
		return out
	}
	prev := e.previous(p)
	if appendMode {
		// An append replaces nothing, so it has no old text.
		return append(out, contentText{path: p, text: text, context: prev, fragment: true})
	}
	return append(out, contentText{path: p, text: text, old: prev})
}

// writes says whether a redirect operator writes its target.
func (e *Engine) writes(op string) bool { return containsString(e.access.f.WriteRedirects, op) }

// staticText returns the text a command prints or passes on, when it is
// known: the arguments of echo and printf, a heredoc or here-string given to
// cat or tee, and for tee the text of the command before it in the pipeline.
func staticText(an *shell.Analysis, c *shell.Command, viaPipe bool) (string, bool) {
	if len(c.DynamicArgs) > 0 {
		return "", false
	}
	switch strings.ToLower(c.Name) {
	case "echo":
		return echoText(c.Args), true
	case "printf":
		return printfText(c.Args)
	}
	if body, ok := stdinBody(c); ok {
		return body, true
	}
	name := strings.ToLower(c.Name)
	if viaPipe && (name == "tee" || name == "cat" && len(c.Args) == 0) {
		if prev := previousInPipe(an, c); prev != nil {
			return staticText(an, prev, false)
		}
	}
	return "", false
}

// stdinBody returns the heredoc or here-string of a command, unless it holds
// an expansion that was not resolved.
func stdinBody(c *shell.Command) (string, bool) {
	for _, r := range c.Redirects {
		if (r.Op == "<<" || r.Op == "<<-" || r.Op == "<<<") && !r.BodyDynamic {
			return r.Body, true
		}
	}
	return "", false
}

// previousInPipe returns the one command that feeds c in its pipeline, or nil.
func previousInPipe(an *shell.Analysis, c *shell.Command) *shell.Command {
	if an == nil || c.Pipeline < 0 || c.Pipeline >= len(an.Pipelines) {
		return nil
	}
	var prev *shell.Command
	for _, i := range an.Pipelines[c.Pipeline] {
		if i < len(an.Commands) && an.Commands[i].Position == c.Position-1 {
			if prev != nil {
				return nil
			}
			prev = &an.Commands[i]
		}
	}
	return prev
}

// echoText joins the arguments after the flags. With -e the escapes are read.
func echoText(args []string) string {
	escapes := false
	for len(args) > 0 && isEchoFlag(args[0]) {
		escapes = escapes || strings.Contains(args[0], "e")
		args = args[1:]
	}
	text := strings.Join(args, " ") + "\n"
	if escapes {
		return unescapePrintf(text)
	}
	return text
}

func isEchoFlag(a string) bool {
	if len(a) < 2 || a[0] != '-' {
		return false
	}
	return strings.Trim(a[1:], "neE") == ""
}

// printfText applies the format to the arguments the way printf does for the
// verbs a file text needs (%s, %b, %d, %%), reusing the format while arguments
// remain.
func printfText(args []string) (string, bool) {
	if len(args) == 0 {
		return "", false
	}
	format, rest := unescapePrintf(args[0]), args[1:]
	var b strings.Builder
	for {
		text, used := fillVerbs(format, rest)
		b.WriteString(text)
		if used == 0 || used >= len(rest) {
			return b.String(), true
		}
		rest = rest[used:]
	}
}

// fillVerbs replaces the verbs of one round and counts the arguments used.
func fillVerbs(format string, args []string) (string, int) {
	var b strings.Builder
	used := 0
	for i := 0; i < len(format); i++ {
		if format[i] != '%' || i+1 >= len(format) {
			b.WriteByte(format[i])
			continue
		}
		i++
		if format[i] == '%' {
			b.WriteByte('%')
			continue
		}
		if used < len(args) {
			b.WriteString(args[used])
		}
		used++
	}
	return b.String(), used
}

// unescapePrintf reads the escapes \n \t \\ \" \' \xHH and \NNN (octal).
func unescapePrintf(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 >= len(s) {
			b.WriteByte(s[i])
			continue
		}
		i++
		switch s[i] {
		case 'n':
			b.WriteByte('\n')
		case 't':
			b.WriteByte('\t')
		case 'x':
			i = hexEscape(&b, s, i)
		case '0', '1', '2', '3', '4', '5', '6', '7':
			i = octalEscape(&b, s, i)
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

func hexEscape(b *strings.Builder, s string, i int) int {
	end := i + 1
	for end < len(s) && end < i+3 && strings.IndexByte("0123456789abcdefABCDEF", s[end]) >= 0 {
		end++
	}
	if n, err := strconv.ParseUint(s[i+1:end], 16, 8); err == nil {
		b.WriteByte(byte(n))
	}
	return end - 1
}

func octalEscape(b *strings.Builder, s string, i int) int {
	end := i + 1
	for end < len(s) && end < i+3 && s[end] >= '0' && s[end] <= '7' {
		end++
	}
	if n, err := strconv.ParseUint(s[i:end], 8, 8); err == nil {
		b.WriteByte(byte(n))
	}
	return end - 1
}
