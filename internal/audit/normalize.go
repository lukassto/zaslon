package audit

import (
	"strings"
	"unicode/utf8"
)

// replacement stands for each invalid UTF-8 sequence in a stored field.
const replacement = "�"

// normalize checks and bounds the caller supplied fields.
func (l *Log) normalize(e Entry) (Entry, error) {
	lim := l.cfg.Limits
	if e.Event == "" {
		return e, fail("need_event")
	}
	if e.InputSHA256 != "" && !isHex(e.InputSHA256, l.cfg.Genesis.Length) {
		return e, fail("bad_input_hash")
	}
	if e.Session != "" {
		e.Session = hashSession(e.Session, lim.SessionHashBytes)
	}
	for _, p := range []*string{&e.Event, &e.Tool, &e.Verdict, &e.Rule, &e.Reason, &e.Host, &e.ZaslonVersion, &e.ToolUse, &e.Project, &e.Shape, &e.Approval, &e.ConfirmedBy} {
		*p = truncate(*p, lim.MaxField)
	}
	e.Preview = truncate(e.Preview, lim.MaxPreview)
	e.Version = FormatVersion
	return e, nil
}

// truncate bounds s to n bytes at a rune boundary and replaces invalid UTF-8.
func truncate(s string, n int) string {
	s = strings.ToValidUTF8(s, replacement)
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}
