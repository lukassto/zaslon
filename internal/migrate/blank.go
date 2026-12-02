package migrate

import (
	"bytes"
	"regexp"
)

// blankMarker stands in for a blank line while a document is decoded and
// encoded. The YAML library keeps comments but drops blank lines, so each one
// travels as a comment and is turned back into an empty line afterwards.
const blankMarker = "#zaslon-blank-line"

// blockScalarLine matches a line that opens a literal or folded block scalar.
// Inside one, a marker would become part of the value, so documents with a
// block scalar keep the library's behaviour and lose their blank lines.
var blockScalarLine = regexp.MustCompile(`(?m)[:\-]\s+[|>][+\-0-9]*\s*(#.*)?$`)

// markBlankLines replaces every blank line by the marker. It reports false
// and returns the data unchanged when marking could alter a value.
func markBlankLines(data []byte) ([]byte, bool) {
	if bytes.Contains(data, []byte(blankMarker)) || blockScalarLine.Match(data) {
		return data, false
	}
	lines := bytes.Split(data, []byte("\n"))
	for i, l := range lines {
		// The last element is the empty rest after the final newline.
		if i < len(lines)-1 && len(bytes.TrimSpace(l)) == 0 {
			lines[i] = []byte(blankMarker)
		}
	}
	return bytes.Join(lines, []byte("\n")), true
}

var markerLine = regexp.MustCompile(`(?m)^[ \t]*` + blankMarker + `[ \t]*$`)

// restoreBlankLines turns the markers back into empty lines.
func restoreBlankLines(data []byte) []byte {
	return markerLine.ReplaceAll(data, nil)
}
