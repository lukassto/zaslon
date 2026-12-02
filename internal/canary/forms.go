package canary

import (
	"encoding/base64"
	"encoding/hex"
	"strings"
)

// formFunc returns the byte strings under which an anchor can appear in a
// text once it is encoded in one way.
type formFunc func(anchor string) []string

// formFor looks up an encoding by its configuration name.
func formFor(name string) (formFunc, bool) {
	switch name {
	case "plain":
		return func(a string) []string { return []string{a} }, true
	case "base64":
		return func(a string) []string { return base64Needles(base64.RawStdEncoding, a) }, true
	case "base64url":
		return func(a string) []string { return base64Needles(base64.RawURLEncoding, a) }, true
	case "hex":
		return hexNeedles, true
	}
	return nil, false
}

// base64Needles returns the substrings of the base64 text of anchor that do not
// depend on the bytes around it. The anchor can start at any of three offsets
// inside a base64 group, so three encodings are made with 0, 1 and 2 leading
// bytes. Characters that mix in a leading byte are skipped at the front, and
// the last character of a partial group is dropped at the end.
func base64Needles(enc *base64.Encoding, anchor string) []string {
	skip := [3]int{0, 2, 3}
	out := make([]string, 0, len(skip))
	for shift, front := range skip {
		text := enc.EncodeToString(append(make([]byte, shift), anchor...))
		end := len(text)
		if (shift+len(anchor))%3 != 0 {
			end--
		}
		if front < end {
			out = append(out, text[front:end])
		}
	}
	return out
}

func hexNeedles(anchor string) []string {
	lower := hex.EncodeToString([]byte(anchor))
	return []string{lower, strings.ToUpper(lower)}
}
