package fingerprint

import (
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/decode"
)

const alphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

// token returns a deterministic random-looking value of n bytes.
func token(seed uint64, n int) string {
	r := rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))
	var b strings.Builder
	for range n {
		b.WriteByte(alphabet[r.IntN(len(alphabet))])
	}
	return b.String()
}

func testConfig(tb testing.TB) Config {
	tb.Helper()
	cfg, err := DefaultConfig()
	if err != nil {
		tb.Fatal(err)
	}
	return cfg
}

// zeroReader makes the key predictable for tests.
type zeroReader struct{}

func (zeroReader) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = byte(i + 1)
	}
	return len(p), nil
}

func newMatcher(tb testing.TB, values ...string) (*Matcher, *Set, Config) {
	tb.Helper()
	cfg := testConfig(tb)
	set, err := NewSet(zeroReader{}, cfg)
	if err != nil {
		tb.Fatal(err)
	}
	for _, v := range values {
		if _, ok := set.Add(v, ClassFinding, cfg); !ok {
			tb.Fatalf("value %q was not fingerprinted", v)
		}
	}
	dec, err := decode.Default()
	if err != nil {
		tb.Fatal(err)
	}
	return NewMatcher(set, cfg, dec), set, cfg
}
