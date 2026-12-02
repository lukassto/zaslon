package canary

import (
	"io"
	"math"
)

// sampler draws characters from an alphabet using an injected random source.
// Rejection sampling keeps every character equally likely whatever the
// alphabet size.
type sampler struct {
	r io.Reader
}

const byteRange = 256

// pick returns n characters drawn uniformly from alphabet.
func (s sampler) pick(alphabet string, n int) (string, error) {
	limit := byteRange - byteRange%len(alphabet)
	out := make([]byte, 0, n)
	buf := make([]byte, n+n/2+8)
	for len(out) < n {
		if _, err := io.ReadFull(s.r, buf); err != nil {
			return "", newErr(IDRandomFailed, err)
		}
		for _, b := range buf {
			if int(b) < limit && len(out) < n {
				out = append(out, alphabet[int(b)%len(alphabet)])
			}
		}
	}
	return string(out), nil
}

// anchorLength is the number of characters of an alphabet that carry at least
// bits of entropy.
func anchorLength(alphabetSize, bits int) int {
	return int(math.Ceil(float64(bits) / math.Log2(float64(max(alphabetSize, 2)))))
}

// encodeBase writes v in the given alphabet, left padded to width with the
// alphabet's first character.
func encodeBase(v uint64, alphabet string, width int) string {
	buf := make([]byte, 0, width)
	base := uint64(len(alphabet))
	for v > 0 {
		buf = append(buf, alphabet[v%base])
		v /= base
	}
	for len(buf) < width {
		buf = append(buf, alphabet[0])
	}
	for i, j := 0, len(buf)-1; i < j; i, j = i+1, j-1 {
		buf[i], buf[j] = buf[j], buf[i]
	}
	return string(buf)
}
