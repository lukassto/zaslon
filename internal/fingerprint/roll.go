package fingerprint

import "math/bits"

// modulus is the Mersenne prime 2^61-1. Products of two residues fit in 128 bits
// and reduce with shifts, so the rolling hash needs no division.
const modulus = (1 << 61) - 1

func mulmod(a, b uint64) uint64 {
	hi, lo := bits.Mul64(a, b)
	r := (hi<<3 | lo>>61) + (lo & modulus)
	for r >= modulus {
		r -= modulus
	}
	return r
}

// digit maps a byte to a non-zero residue, so runs of zero bytes still differ by length.
func digit(b byte) uint64 { return uint64(b) + 1 }

// rollHash is the polynomial hash of a window under base.
func rollHash(window string, base uint64) uint64 {
	var h uint64
	for i := range len(window) {
		h = mulmod(h, base) + digit(window[i])
		if h >= modulus {
			h -= modulus
		}
	}
	return h
}

// power is base^(n-1) for the window length n, the weight of the leading byte.
func power(base uint64, n int) uint64 {
	p := uint64(1)
	for range n - 1 {
		p = mulmod(p, base)
	}
	return p
}

// slide moves the window of hash h one byte to the right: out leaves, in enters.
func slide(h uint64, out, in byte, base, lead uint64) uint64 {
	h += modulus - mulmod(digit(out), lead)
	if h >= modulus {
		h -= modulus
	}
	h = mulmod(h, base) + digit(in)
	if h >= modulus {
		h -= modulus
	}
	return h
}
