package secrets

import (
	"math/rand/v2"
	"strings"
	"sync"
)

// Alphabets used to synthesise credential-shaped values at test time.
const (
	alphaUpper32 = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567"
	alphaAlnum   = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"
	alphaB64URL  = alphaAlnum + "-_"
	alphaB64     = alphaAlnum + "+/"
	alphaHex     = "0123456789abcdef"
)

// rnd returns n deterministic pseudo random characters from alphabet. Test
// secrets are built from parts at run time so that no secret-shaped literal
// exists in the repository, where scanners and agent hooks would react to it.
func rnd(seed uint64, alphabet string, n int) string {
	r := rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))
	var b strings.Builder
	for i := 0; i < n; i++ {
		b.WriteByte(alphabet[r.IntN(len(alphabet))])
	}
	return b.String()
}

// cat joins parts, so a prefix never appears next to its body in the source.
func cat(parts ...string) string { return strings.Join(parts, "") }

// awsLikeKey builds an access key id shaped value whose entropy passes the
// rule's gate, by moving to the next seed when a draw is too repetitive.
func awsLikeKey(seed uint64) string {
	for {
		k := cat("AK", "IA", rnd(seed, alphaUpper32, 16))
		if shannon(k) > 3.2 {
			return k
		}
		seed += 1 << 32
	}
}

// sharedRedactor builds one Redactor for the platform and shares it between
// the tests of the package, which only read it.
func sharedRedactor(platform string) func() *Redactor {
	return sync.OnceValue(func() *Redactor {
		r, err := New(Options{Platform: platform})
		if err != nil {
			panic(err)
		}
		return r
	})
}

var (
	linuxRedactor  = sharedRedactor("linux")
	darwinRedactor = sharedRedactor("darwin")
)

// tr is the Redactor most tests use: embedded data, case-sensitive paths.
func tr() *Redactor { return linuxRedactor() }

// trFold returns a Redactor whose file system folds case, or not.
func trFold(fold bool) *Redactor {
	if fold {
		return darwinRedactor()
	}
	return linuxRedactor()
}
