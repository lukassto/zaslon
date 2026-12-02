package secrets

import (
	"strings"
	"unicode"

	"github.com/lukassto/zaslon/internal/secrets/internal/spec"
)

// nameKind classifies a variable or key name.
type nameKind int

const (
	nameOther    nameKind = iota // Not a credential name.
	nameToken                    // Token, secret, key and similar: values are high entropy.
	namePassword                 // Password and passphrase: values may be short and human chosen.
)

// classifier decides which names denote credentials and which values next to
// such a name are worth redacting. It holds only tables built from names.yml
// and is safe for concurrent use.
type classifier struct {
	segments     map[string]nameKind
	needsCompany map[string]bool
	pairs        map[[2]string]bool
	benign       map[string]bool
	words        map[string]bool
	parts        []string
	vals         spec.Values
}

func newClassifier(n *spec.Names) *classifier {
	c := &classifier{
		segments:     make(map[string]nameKind),
		needsCompany: toSet(n.NeedsCompany),
		pairs:        make(map[[2]string]bool, len(n.Pairs)),
		benign:       toSet(n.BenignSuffixes),
		words:        toSet(n.PlaceholderWords),
		parts:        n.PlaceholderParts,
		vals:         n.Values,
	}
	for _, s := range n.Segments.Token {
		c.segments[s] = nameToken
	}
	for _, s := range n.Segments.Password {
		c.segments[s] = namePassword
	}
	for _, p := range n.Pairs {
		c.pairs[[2]string{p[0], p[1]}] = true
	}
	return c
}

func toSet(in []string) map[string]bool {
	out := make(map[string]bool, len(in))
	for _, s := range in {
		out[s] = true
	}
	return out
}

// splitName breaks a name into lower case segments at non-alphanumeric
// characters and at camelCase boundaries.
func splitName(name string) []string {
	var segs []string
	var cur []rune
	flush := func() {
		if len(cur) > 0 {
			segs = append(segs, strings.ToLower(string(cur)))
			cur = cur[:0]
		}
	}
	var prev rune
	for _, r := range name {
		switch {
		case !unicode.IsLetter(r) && !unicode.IsDigit(r):
			flush()
		case unicode.IsUpper(r) && unicode.IsLower(prev):
			flush()
			cur = append(cur, r)
		default:
			cur = append(cur, r)
		}
		prev = r
	}
	flush()
	return segs
}

// classify reports whether a variable or key name denotes a credential.
func (c *classifier) classify(name string) nameKind {
	segs := splitName(name)
	if len(segs) == 0 || c.benign[segs[len(segs)-1]] {
		return nameOther
	}
	kind := nameOther
	for i := range segs {
		kind = c.upgrade(kind, segs, i)
	}
	return kind
}

// upgrade returns the kind after taking segment i into account. A password
// segment outranks a token one, and a pair of segments names a token.
func (c *classifier) upgrade(kind nameKind, segs []string, i int) nameKind {
	s := segs[i]
	if k, ok := c.segments[s]; ok && c.counts(s, len(segs)) && (kind == nameOther || k == namePassword) {
		kind = k
	}
	if i > 0 && kind == nameOther && c.pairs[[2]string{segs[i-1], s}] {
		kind = nameToken
	}
	return kind
}

// counts reports whether a segment may stand on its own: a bare PWD is the
// working directory, db_pwd is a password.
func (c *classifier) counts(seg string, segments int) bool {
	return !c.needsCompany[seg] || segments > 1
}
