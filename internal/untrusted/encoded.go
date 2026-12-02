package untrusted

import (
	"strings"

	"github.com/lukassto/zaslon/internal/decode"
)

// encodedInstructions finds instructions that were wrapped in an encoding
// (base64, hex, percent, entities, escapes, UTF-16, quoting, reversal,
// invisible characters). Only a decoded text that reads like an instruction is
// reported, so ordinary encoded data such as an image stays quiet. A finding
// names the decoders, never the decoded text.
func (s *Scanner) encodedInstructions(text string) []Finding {
	var out []Finding
	s.dec.Walk(text, func(v decode.Variant) bool {
		if !s.matchesInstruction(v.Text) {
			return false
		}
		line := strings.Count(text[:v.Start], "\n") + 1
		out = append(out, s.finding(EncodedInstruction, line, "codecs", strings.Join(v.Codecs, ">")))
		return true
	})
	return out
}
