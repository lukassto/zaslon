package untrusted

import "strings"

// kindSpec is the severity and detail template of one finding kind.
type kindSpec struct {
	severity Severity
	detail   string
}

// codeFormat says how code points are listed in a detail.
type codeFormat struct {
	max              int
	prefix, ellipsis string
}

// allKinds are the kinds a configuration must define.
func allKinds() []Kind {
	return []Kind{InvisibleCharacters, BidiControls, HiddenInstruction, Instruction, ExfilImage, EncodedBlob, EncodedInstruction}
}

func (s *Scanner) setCodes(cfg Config) error {
	c := cfg.Codes
	if c.Max < 1 || c.Prefix == "" {
		return fail("codes_invalid")
	}
	s.codes = codeFormat{c.Max, c.Prefix, c.Ellipsis}
	return nil
}

func (s *Scanner) setKinds(cfg Config) error {
	s.kinds = map[Kind]kindSpec{}
	for name, f := range cfg.Findings {
		if !knownKind(name) {
			return fail("finding_unknown", "name", name)
		}
		sev := Severity(f.Severity)
		if sev != Low && sev != High {
			return fail("severity_invalid", "name", name)
		}
		if strings.TrimSpace(f.Detail) == "" {
			return fail("detail_empty", "name", name)
		}
		s.kinds[Kind(name)] = kindSpec{sev, f.Detail}
	}
	for _, k := range allKinds() {
		if _, ok := s.kinds[k]; !ok {
			return fail("finding_missing", "name", string(k))
		}
	}
	return nil
}

func knownKind(name string) bool {
	for _, k := range allKinds() {
		if string(k) == name {
			return true
		}
	}
	return false
}

// finding builds a Finding of kind with its configured severity and detail.
func (s *Scanner) finding(k Kind, line int, kv ...string) Finding {
	spec := s.kinds[k]
	return Finding{Kind: k, Severity: spec.severity, Line: line, Detail: fill(spec.detail, kv)}
}
