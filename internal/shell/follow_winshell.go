package shell

import (
	"encoding/base64"
	"errors"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// followWindows reads the command string of PowerShell or cmd.exe. Without
// it, "powershell -Command '...'" and "cmd /c '...'" would be one command with
// an opaque argument, and everything in the string would pass unseen.
func (b *builder) followWindows(fc *followCall, sh winShell, name string) {
	if sh == winPowerShell {
		b.followPowerShell(fc, name)
		return
	}
	b.followCmd(fc)
}

// followPowerShell reads the command line of powershell.exe or pwsh up to the
// command string, the encoded command or the script file. A parameter it does
// not know could take the next word, so the line counts as not known.
func (b *builder) followPowerShell(fc *followCall, name string) {
	t := b.cfg.win
	args := fc.args
	for i := 0; i < len(args); i++ {
		f := args[i]
		if f.dyn {
			b.markDynamic(fc.idx, noteWindowsDynamic)
			return
		}
		if f.text == "-" {
			break
		}
		p, val, isParam := t.psParam(f.text)
		switch {
		case !isParam && t.psOperand[name]:
			b.psCommandString(fc, name, args[i:])
			return
		case !isParam:
			return
		case p == nil:
			b.markDynamic(fc.idx, noteWindowsOption)
			return
		}
		if done := b.psParamStep(fc, name, p, val, &i); done {
			return
		}
	}
	b.psStdin(fc, name)
}

// psParamStep handles one parameter. It reports whether the scan is over.
func (b *builder) psParamStep(fc *followCall, name string, p *psParam, val string, i *int) bool {
	args := fc.args
	switch p.kind {
	case psKindCommand:
		rest := args[*i+1:]
		if val != "" {
			rest = append([]field{{text: val}}, rest...)
		}
		b.psCommandString(fc, name, rest)
		return true
	case psEncoded:
		if val == "" && *i+1 < len(args) {
			val = args[*i+1].text
		}
		b.psEncoded(fc, name, val)
		return true
	case psFile:
		return true
	case psValue:
		if val == "" {
			*i++
		}
	case psSwitch:
	}
	return false
}

// psParam reads a word as a parameter of the PowerShell command line. It
// returns isParam false for an operand, and a nil parameter for a word that
// looks like a parameter but names none.
func (t *winTables) psParam(word string) (p *psParam, val string, isParam bool) {
	body, ok := paramBody(word)
	if !ok {
		return nil, "", false
	}
	key, val, _ := strings.Cut(strings.ToLower(body), ":")
	for i := range t.psParams {
		if t.psParams[i].aliases[key] {
			return &t.psParams[i], val, true
		}
	}
	for i := range t.psParams {
		if strings.HasPrefix(t.psParams[i].name, key) {
			return &t.psParams[i], val, true
		}
	}
	if word[0] == '/' {
		return nil, "", false
	}
	return nil, "", true
}

// paramBody strips the "-", "--" or "/" in front of a parameter. A word with
// a slash in its body is a path, not a parameter.
func paramBody(word string) (string, bool) {
	switch {
	case strings.HasPrefix(word, "--") && len(word) > 2:
		return word[2:], true
	case len(word) > 1 && word[0] == '-':
		return word[1:], true
	case len(word) > 1 && word[0] == '/' && !strings.ContainsAny(word[1:], `/\.`):
		return word[1:], true
	}
	return "", false
}

// psCommandString reads the words that form the command string. PowerShell
// joins them with spaces; "-" alone means the script comes on standard input.
func (b *builder) psCommandString(fc *followCall, name string, rest []field) {
	if len(rest) == 0 {
		return
	}
	if len(rest) == 1 && rest[0].text == "-" {
		b.psStdin(fc, name)
		return
	}
	code, ok := joinStatic(rest)
	if !ok {
		b.markDynamic(fc.idx, noteWindowsDynamic)
		return
	}
	b.runPS(fc, name, code)
}

// joinStatic joins the words with spaces, or reports that one is not known.
func joinStatic(fields []field) (string, bool) {
	parts := make([]string, len(fields))
	for i, f := range fields {
		if f.dyn {
			return "", false
		}
		parts[i] = f.text
	}
	return strings.Join(parts, " "), true
}

// errNotEncoded is returned for an encoded command that is not base64 of
// UTF-16LE text.
var errNotEncoded = errors.New("encoded command cannot be decoded")

// psEncoded decodes an encoded command and reads it. One that does not
// decode to text is not known: the guard asks rather than guess.
func (b *builder) psEncoded(fc *followCall, name, val string) {
	code, err := decodePSEncoded(val)
	if err != nil {
		b.markDynamic(fc.idx, noteWindowsEncoded)
		return
	}
	b.runPS(fc, name, code)
}

// decodePSEncoded decodes the value of -EncodedCommand: base64 of UTF-16LE.
func decodePSEncoded(val string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(val)
	if err != nil {
		raw, err = base64.RawStdEncoding.DecodeString(strings.TrimRight(val, "="))
	}
	if err != nil || len(raw) == 0 || len(raw)%2 != 0 {
		return "", errNotEncoded
	}
	units := make([]uint16, len(raw)/2)
	for i := range units {
		units[i] = uint16(raw[2*i]) | uint16(raw[2*i+1])<<8
	}
	s := string(utf16.Decode(units))
	if !utf8.ValidString(s) || strings.ContainsRune(s, utf8.RuneError) || strings.ContainsRune(s, 0) {
		return "", errNotEncoded
	}
	return s, nil
}

// psStdin reads a script fed to PowerShell through a heredoc, a here-string
// or a pipe from a literal source.
func (b *builder) psStdin(fc *followCall, name string) {
	for _, r := range fc.in.redirs {
		if !isHereText(r.Op) {
			continue
		}
		if r.BodyDynamic {
			b.markDynamic(fc.idx, noteWindowsDynamic)
		}
		if r.Body != "" {
			b.runPS(fc, name, r.Body)
		}
	}
	if readsOwnRedirect(fc.in.redirs) {
		return
	}
	if src, ok := b.pipeSource(fc.idx); ok {
		if text, ok := literalOutput(src); ok && text != "" {
			b.runPS(fc, name, text)
		}
	}
}

// runPS reads a PowerShell string and analyses the shell line it becomes.
func (b *builder) runPS(fc *followCall, name, code string) {
	text, err := translatePS(b.cfg.win, code, b.lim.MaxTreeDepth)
	if err != nil {
		b.note(noteNestedSyntaxError)
		b.a.Unparseable = true
		return
	}
	b.runString(fc.idx, text, child(fc.c, name+" -Command"), "")
}

// followCmd reads the switches of cmd.exe up to /c, /k or /r, after which the
// rest of the line is the command string. "/c" may also be glued to the
// string ("/cdir").
func (b *builder) followCmd(fc *followCall) {
	t := b.cfg.win
	for i, f := range fc.args {
		if f.dyn {
			b.markDynamic(fc.idx, noteWindowsDynamic)
			return
		}
		low := strings.ToLower(f.text)
		switch {
		case t.cmdCommand[low]:
			b.cmdCommandString(fc, fc.args[i+1:], "")
			return
		case t.cmdSwitches[low] || t.cmdValuedSwitch(low):
			continue
		}
		if glued, ok := t.cmdGlued(f.text); ok {
			b.cmdCommandString(fc, fc.args[i+1:], glued)
			return
		}
		if strings.HasPrefix(low, "/") {
			b.markDynamic(fc.idx, noteWindowsOption)
		}
		return
	}
}

func (t *winTables) cmdValuedSwitch(low string) bool {
	for _, s := range t.cmdValued {
		if strings.HasPrefix(low, s) {
			return true
		}
	}
	return false
}

// cmdGlued returns the start of the command string glued to /c.
func (t *winTables) cmdGlued(word string) (string, bool) {
	for s := range t.cmdCommand {
		if len(word) > len(s) && strings.EqualFold(word[:len(s)], s) {
			return word[len(s):], true
		}
	}
	return "", false
}

// cmdCommandString joins the rest of the line and reads it. With the quotes
// cmd.exe strips (/s, or a string that starts and ends with one) removed.
func (b *builder) cmdCommandString(fc *followCall, rest []field, glued string) {
	code, ok := joinStatic(rest)
	if !ok {
		b.markDynamic(fc.idx, noteWindowsDynamic)
		return
	}
	if glued != "" {
		code = strings.TrimSpace(glued + " " + code)
	}
	if len(code) >= 2 && code[0] == '"' && code[len(code)-1] == '"' {
		code = code[1 : len(code)-1]
	}
	if strings.TrimSpace(code) == "" {
		return
	}
	text, err := translateCmd(b.cfg.win, code)
	switch {
	case errors.Is(err, errCmdUnsupported):
		b.markDynamic(fc.idx, noteWindowsConstruct)
	case err != nil:
		b.note(noteNestedSyntaxError)
		b.a.Unparseable = true
	default:
		b.runString(fc.idx, text, child(fc.c, "cmd /c"), "")
	}
}
