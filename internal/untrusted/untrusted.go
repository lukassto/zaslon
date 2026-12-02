// Package untrusted scans text that came from outside (issues, pull requests,
// web pages, tool output) for content that tries to steer an AI agent.
//
// Everything here is a signal for a human, never a verdict. Research shows
// that detectors of this kind lose against adaptive attackers, so callers must
// not treat "no findings" as "safe". The scan is deterministic, local and
// never echoes the matched text, only kinds, line numbers and code points.
//
// All patterns, thresholds, character classes, severities and detail texts
// are data in data/patterns.yaml. [New] validates a [Config] and compiles it
// into a [Scanner]; the package level [Scan] uses the embedded defaults.
package untrusted

import "fmt"

// Severity ranks a finding.
type Severity string

// Severities. High is very unlikely to be accidental.
const (
	Low  Severity = "low"
	High Severity = "high"
)

// Kind names what was found. The values are the keys of the findings section
// of the data file.
type Kind string

// Finding kinds.
const (
	InvisibleCharacters Kind = "invisible-characters"
	BidiControls        Kind = "bidi-controls"
	HiddenInstruction   Kind = "hidden-instruction"
	Instruction         Kind = "instruction-like-text"
	ExfilImage          Kind = "image-with-long-query"
	EncodedBlob         Kind = "encoded-blob"
	EncodedInstruction  Kind = "encoded-instruction"
)

// Finding is one thing worth a human look. Detail never contains the text itself.
type Finding struct {
	Kind     Kind
	Severity Severity
	Line     int
	Detail   string
}

func (f Finding) String() string {
	return fmt.Sprintf("%s %s line %d: %s", f.Severity, f.Kind, f.Line, f.Detail)
}

// Scan scans text with the embedded default patterns. Invalid embedded data
// is a build defect that a test catches. If it ever happens the scan reports
// nothing rather than invent findings, which is the same as "no findings is
// not safe" for the caller.
func Scan(text string) []Finding {
	s, err := Default()
	if err != nil {
		return nil
	}
	return s.Scan(text)
}

// Highest returns the highest severity among findings, or "" for none.
func Highest(fs []Finding) Severity {
	var top Severity
	for _, f := range fs {
		if f.Severity == High {
			return High
		}
		top = f.Severity
	}
	return top
}

// Neutralise makes text safe to show to an agent with the embedded default
// patterns, see [Scanner.Neutralise]. If the embedded data is invalid, which a
// test catches, it returns the text unchanged and reports nothing.
func Neutralise(text string) (string, int) {
	s, err := Default()
	if err != nil {
		return text, 0
	}
	return s.Neutralise(text)
}
