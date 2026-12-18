package fingerprint

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strings"
)

// version is the format of the stored set.
const version = 1

// Entry is the fingerprint of one value. It holds no part of the value: the
// MAC is keyed, and the rolling hash is keyed through the base of the set.
type Entry struct {
	// ID names the fingerprint in the audit log. It is a prefix of the MAC.
	ID string `json:"id"`
	// Len is the length of the fingerprinted window in bytes.
	Len int `json:"len"`
	// Roll is the keyed rolling hash that finds candidate windows.
	Roll uint64 `json:"roll"`
	// MAC is the HMAC-SHA256 of the window that confirms a candidate.
	MAC []byte `json:"mac"`
}

// Set is the fingerprints of one session with the random key they were made under.
type Set struct {
	Version int     `json:"version"`
	Key     []byte  `json:"key"`
	Entries []Entry `json:"entries"`
}

// NewSet returns an empty set with a fresh key from rnd.
func NewSet(rnd io.Reader, cfg Config) (*Set, error) {
	key := make([]byte, cfg.Limits.KeyBytes)
	if _, err := io.ReadFull(rnd, key); err != nil {
		return nil, fmt.Errorf("fingerprint: key: %w", err)
	}
	return &Set{Version: version, Key: key}, nil
}

// Unmarshal parses a stored set. Anything but a well formed set of the current
// version is an error, because a set that cannot be trusted must not look empty.
func Unmarshal(data []byte, cfg Config) (*Set, error) {
	var s Set
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, fmt.Errorf("fingerprint: decode: %w", err)
	}
	if s.Version != version || len(s.Key) != cfg.Limits.KeyBytes || len(s.Entries) > cfg.Limits.MaxEntries {
		return nil, errors.New("fingerprint: unusable state")
	}
	for _, e := range s.Entries {
		if e.Len < 1 || e.Len > cfg.Limits.MaxWindow || len(e.MAC) != sha256.Size {
			return nil, errors.New("fingerprint: unusable entry")
		}
	}
	return &s, nil
}

// Marshal encodes the set for storage.
func (s *Set) Marshal() ([]byte, error) {
	data, err := json.Marshal(s)
	if err != nil {
		return nil, fmt.Errorf("fingerprint: encode: %w", err)
	}
	return data, nil
}

// base is the multiplier of the rolling hash, derived from the key so that it
// differs per session.
func (s *Set) base() uint64 {
	m := hmac.New(sha256.New, s.Key)
	m.Write([]byte("roll-base"))
	v := binary.BigEndian.Uint64(m.Sum(nil))
	return v%(modulus-math.MaxUint16) + math.MaxUint8
}

func (s *Set) mac(window string) []byte {
	m := hmac.New(sha256.New, s.Key)
	m.Write([]byte(window))
	return m.Sum(nil)
}

// window is the part of a value that is fingerprinted.
func window(value string, cfg Config) string {
	return value[:min(len(value), cfg.Limits.MaxWindow)]
}

// Add fingerprints value when it passes the thresholds of its class and is
// new. It returns the id of the fingerprint and whether the set changed. When
// a limit is reached the oldest fingerprints go first.
func (s *Set) Add(value string, class Class, cfg Config) (string, bool) {
	if !Eligible(value, class, cfg) {
		return "", false
	}
	w := window(value, cfg)
	mac := s.mac(w)
	if slices.ContainsFunc(s.Entries, func(e Entry) bool { return hmac.Equal(e.MAC, mac) }) {
		return "", false
	}
	id := hex.EncodeToString(mac[:cfg.Limits.IDBytes])
	s.Entries = append(s.Entries, Entry{ID: id, Len: len(w), Roll: rollHash(w, s.base()), MAC: mac})
	for len(s.Entries) > cfg.Limits.MaxEntries || len(s.lengths()) > cfg.Limits.MaxLengths {
		s.Entries = s.Entries[1:]
	}
	return id, true
}

// lengths are the distinct window lengths in use, ascending.
func (s *Set) lengths() []int {
	var out []int
	for _, e := range s.Entries {
		if _, found := slices.BinarySearch(out, e.Len); !found {
			out = append(out, e.Len)
			slices.Sort(out)
		}
	}
	return out
}

// Eligible reports whether value is long and random enough to fingerprint.
func Eligible(value string, class Class, cfg Config) bool {
	t := cfg.threshold(class)
	if t.SkipWords && wordLike(value, cfg.Values.WordJoiners) {
		return false
	}
	return len(value) >= t.MinLen && entropy(value) >= t.MinEntropy
}

// wordLike reports whether value is words joined by joiners, each word in one
// case (read, READ or Read). A credential file also holds names, groups and
// slugs such as developer-onboarding: their byte entropy passes the threshold,
// and a fingerprint of one would deny every later command that names the
// group. A real token mixes cases inside a word, digits or other characters.
// A random token of lowercase letters alone is skipped too, a gap the
// documentation names.
func wordLike(value, joiners string) bool {
	parts := strings.FieldsFunc(value, func(r rune) bool { return strings.ContainsRune(joiners, r) })
	if len(parts) == 0 {
		return false
	}
	for _, w := range parts {
		if !oneCaseWord(w) {
			return false
		}
	}
	return true
}

// oneCaseWord reports whether w is ASCII letters in lower case, in upper case,
// or capitalised.
func oneCaseWord(w string) bool {
	lower, upper := 0, 0
	for i := range len(w) {
		switch c := w[i]; {
		case c >= 'a' && c <= 'z':
			lower++
		case c >= 'A' && c <= 'Z':
			if i > 0 && lower > 0 {
				return false
			}
			upper++
		default:
			return false
		}
	}
	return lower == 0 || upper <= 1
}

// Tokens returns the eligible values of a text of the given class: its tokens
// between the configured separators.
func Tokens(text string, class Class, cfg Config) []string {
	var out []string
	for _, tok := range strings.FieldsFunc(text, func(r rune) bool { return strings.ContainsRune(cfg.Values.Separators, r) }) {
		if Eligible(tok, class, cfg) {
			out = append(out, tok)
		}
	}
	return out
}

// entropy is the Shannon entropy of s in bits per byte.
func entropy(s string) float64 {
	if s == "" {
		return 0
	}
	var counts [256]int
	for i := range len(s) {
		counts[s[i]]++
	}
	var h float64
	n := float64(len(s))
	for _, c := range counts {
		if c > 0 {
			p := float64(c) / n
			h -= p * math.Log2(p)
		}
	}
	return h
}
