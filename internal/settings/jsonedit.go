package settings

import (
	"bytes"
	"encoding/json"
	"strings"
)

// This file edits JSON text in place. The input must already be valid JSON
// (callers check with json.Valid), so the scanner does not report syntax
// errors, it only finds where values start and end.

// span is a byte range [start, end) of data.
type span struct{ start, end int }

// member is one "key": value pair of an object.
type member struct {
	key  string
	full span // from the opening quote of the key to the end of the value
	val  span
}

func skipWS(data []byte, i int) int {
	for i < len(data) && (data[i] == ' ' || data[i] == '\t' || data[i] == '\n' || data[i] == '\r') {
		i++
	}
	return i
}

// scanString returns the offset after the string that starts at i.
func scanString(data []byte, i int) int {
	i++
	for i < len(data) {
		switch data[i] {
		case '\\':
			i += 2
			continue
		case '"':
			return i + 1
		}
		i++
	}
	return i
}

// scanValue returns the end offset of the value that starts at i.
func scanValue(data []byte, i int) int {
	switch data[i] {
	case '"':
		return scanString(data, i)
	case '{', '[':
		depth := 0
		for i < len(data) {
			switch data[i] {
			case '"':
				i = scanString(data, i)
				continue
			case '{', '[':
				depth++
			case '}', ']':
				depth--
				if depth == 0 {
					return i + 1
				}
			}
			i++
		}
		return i
	}
	for i < len(data) && strings.IndexByte(",]} \t\r\n", data[i]) < 0 {
		i++
	}
	return i
}

// rootValue returns the span of the top-level value.
func rootValue(data []byte) span {
	s := skipWS(data, 0)
	return span{s, scanValue(data, s)}
}

// members lists the pairs of the object at v.
func members(data []byte, v span) []member {
	var out []member
	i := skipWS(data, v.start+1)
	for i < v.end-1 {
		if data[i] == '"' {
			keyEnd := scanString(data, i)
			var key string
			_ = json.Unmarshal(data[i:keyEnd], &key)
			j := skipWS(data, keyEnd)
			j = skipWS(data, j+1) // the colon
			end := scanValue(data, j)
			out = append(out, member{key, span{i, end}, span{j, end}})
			i = end
		}
		i = skipWS(data, i)
		if i < len(data) && data[i] == ',' {
			i = skipWS(data, i+1)
		}
		if i < len(data) && (data[i] == '}' || data[i] == ']') {
			break
		}
	}
	return out
}

// elements lists the values of the array at v.
func elements(data []byte, v span) []span {
	var out []span
	i := skipWS(data, v.start+1)
	for i < v.end-1 && data[i] != ']' {
		end := scanValue(data, i)
		out = append(out, span{i, end})
		i = skipWS(data, end)
		if i < len(data) && data[i] == ',' {
			i = skipWS(data, i+1)
		}
	}
	return out
}

// findMember returns the member with the given key. Duplicate keys are an
// error because the host and Go could disagree about which one counts.
func findMember(data []byte, obj span, key string) (member, bool, error) {
	var found member
	n := 0
	for _, m := range members(data, obj) {
		if m.key == key {
			found = m
			n++
		}
	}
	if n > 1 {
		return member{}, false, &duplicateKeyError{key: key, count: n}
	}
	return found, n == 1, nil
}

// layout describes how the container at c is formatted.
type layout struct {
	multiline   bool
	childIndent string
	closeIndent string
	unit        string
}

// lineIndent returns the leading whitespace of the line that contains offset.
func lineIndent(data []byte, off int) string {
	start := bytes.LastIndexByte(data[:off], '\n') + 1
	end := start
	for end < len(data) && (data[end] == ' ' || data[end] == '\t') {
		end++
	}
	return string(data[start:end])
}

// onlyIndentBefore reports whether only spaces and tabs precede off on its line.
func onlyIndentBefore(data []byte, off int) bool {
	start := bytes.LastIndexByte(data[:off], '\n') + 1
	return len(bytes.Trim(data[start:off], " \t")) == 0
}

// detectUnit finds the indentation unit of the document from its first
// indented line, defaulting to two spaces.
func detectUnit(data []byte) string {
	for _, line := range strings.Split(string(data), "\n") {
		trim := strings.TrimLeft(line, " \t")
		if trim != "" && trim != line {
			return line[:len(line)-len(trim)]
		}
	}
	return "  "
}

// layoutOf works out the formatting of container c with the given children.
func layoutOf(data []byte, c span, children []span, isRoot bool) layout {
	l := layout{unit: detectUnit(data), closeIndent: lineIndent(data, c.start)}
	switch {
	case len(children) > 0:
		first := children[0].start
		if onlyIndentBefore(data, first) {
			l.multiline = true
			l.childIndent = lineIndent(data, first)
		}
	case bytes.IndexByte(data[c.start:c.end], '\n') >= 0 || isRoot:
		l.multiline = true
		l.childIndent = l.closeIndent + l.unit
	}
	return l
}

// render encodes v for insertion into a container laid out as l.
func render(v any, l layout) (string, error) {
	var b []byte
	var err error
	if l.multiline {
		b, err = json.MarshalIndent(v, l.childIndent, l.unit)
	} else {
		b, err = json.Marshal(v)
	}
	return string(b), err
}

// splice replaces data[s.start:s.end] with text.
func splice(data []byte, s span, text string) []byte {
	out := make([]byte, 0, len(data)-(s.end-s.start)+len(text))
	out = append(out, data[:s.start]...)
	out = append(out, text...)
	return append(out, data[s.end:]...)
}

// appendChild adds text (an element, or a `"key": value` pair) as the last
// child of the container at c.
func appendChild(data []byte, c span, children []span, text string, isRoot bool) []byte {
	l := layoutOf(data, c, children, isRoot)
	switch {
	case len(children) > 0 && l.multiline:
		last := children[len(children)-1]
		return splice(data, span{last.end, last.end}, ",\n"+l.childIndent+text)
	case len(children) > 0:
		last := children[len(children)-1]
		return splice(data, span{last.end, last.end}, ", "+text)
	case l.multiline:
		return splice(data, span{c.start + 1, c.end - 1}, "\n"+l.childIndent+text+"\n"+l.closeIndent)
	default:
		return splice(data, span{c.start + 1, c.end - 1}, text)
	}
}

// insertMember adds key: value as the last member of the object at obj.
func insertMember(data []byte, obj span, key string, value any, isRoot bool) ([]byte, error) {
	ms := members(data, obj)
	children := make([]span, len(ms))
	for i, m := range ms {
		children[i] = m.full
	}
	l := layoutOf(data, obj, children, isRoot)
	text, err := render(value, l)
	if err != nil {
		return nil, err
	}
	k, _ := json.Marshal(key)
	sep := ": "
	if !l.multiline {
		sep = ":"
	}
	return appendChild(data, obj, children, string(k)+sep+text, isRoot), nil
}

// appendElement adds value as the last element of the array at arr.
func appendElement(data []byte, arr span, value any) ([]byte, error) {
	els := elements(data, arr)
	text, err := render(value, layoutOf(data, arr, els, false))
	if err != nil {
		return nil, err
	}
	return appendChild(data, arr, els, text, false), nil
}

// removeChild deletes children[idx] (with its comma) from the container c.
func removeChild(data []byte, c span, children []span, idx int) []byte {
	switch {
	case len(children) == 1:
		return splice(data, span{c.start + 1, c.end - 1}, "")
	case idx < len(children)-1:
		return splice(data, span{children[idx].start, children[idx+1].start}, "")
	default:
		return splice(data, span{children[idx-1].end, children[idx].end}, "")
	}
}

func isKind(data []byte, v span, open byte) bool {
	return v.start < len(data) && data[v.start] == open
}

// compactJSON removes insignificant whitespace without reordering keys.
func compactJSON(src []byte) ([]byte, error) {
	var buf bytes.Buffer
	err := json.Compact(&buf, src)
	return buf.Bytes(), err
}
