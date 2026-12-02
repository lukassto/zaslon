package canary

import "hash/crc32"

// value is one generated secret-shaped string. body is its random part, the
// source of the anchors.
type value struct {
	text string
	body string
}

// makeValue draws one value of the given spec. The result is invalid by
// construction: the poison character sits outside the real alphabet and the
// checksum is the real one plus one.
func (g *Generator) makeValue(spec ValueSpec) (value, error) {
	body, err := g.rand.pick(g.formats.Alphabets[spec.Alphabet], spec.Length)
	if err != nil {
		return value{}, err
	}
	if p := spec.Poison; p != nil {
		c, err := g.rand.pick(g.formats.Alphabets[p.Alphabet], 1)
		if err != nil {
			return value{}, err
		}
		body = body[:p.At] + c + body[p.At+1:]
	}
	text := spec.Prefix + body
	if c := spec.Check; c != nil {
		text += wrongChecksum(body, g.formats.Alphabets[c.Alphabet], c.Length)
	}
	return value{text: wrapLines(text, spec.Wrap), body: body}, nil
}

// wrongChecksum is the CRC-32 of body plus one, which never equals the real
// checksum, so no validator of the checksummed format can accept the value.
func wrongChecksum(body, alphabet string, width int) string {
	sum := crc32.ChecksumIEEE([]byte(body)) + 1
	return encodeBase(uint64(sum), alphabet, width)
}
