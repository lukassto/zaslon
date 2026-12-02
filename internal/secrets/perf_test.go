package secrets

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"
)

// cleanText builds n bytes of source-like text that mentions key, token and
// auth words all the time, which is the worst case for the keyword prefilter,
// and contains hashes and identifiers that must not be redacted.
func cleanText(n int) string {
	var b strings.Builder
	for i := 0; b.Len() < n; i++ {
		fmt.Fprintf(&b, "func (c *Client) refreshToken%d(ctx context.Context, key string) (auth *Auth, err error) {\n", i)
		fmt.Fprintf(&b, "\t// cache key for the access token, commit %s\n", rnd(uint64(i), alphaHex, 40))
		fmt.Fprintf(&b, "\tc.tokenCache[key] = authorizationHeader(ctx, \"id-%d\")  // password policy: see docs\n", i)
		b.WriteString("\tif secretName == \"\" { return nil, errors.New(\"api key missing\") }\n}\n\n")
	}
	return b.String()[:n]
}

// denseText builds n bytes made of secrets of many kinds, one per line.
func denseText(n int) string {
	var b strings.Builder
	for i := uint64(0); b.Len() < n; i++ {
		switch i % 6 {
		case 0:
			b.WriteString("key " + awsLikeKey(i) + "\n")
		case 1:
			b.WriteString("token " + cat("gh", "p_", rnd(i, alphaAlnum, 36)) + "\n")
		case 2:
			b.WriteString(`{"api_key": "` + rnd(i, alphaB64, 40) + `"}` + "\n")
		case 3:
			b.WriteString("DB_PASSWORD=" + rnd(i, alphaAlnum, 14) + "\n")
		case 4:
			b.WriteString("Authorization: Bearer " + rnd(i, alphaB64URL, 48) + "\n")
		default:
			b.WriteString("postgres://app:" + rnd(i, alphaAlnum, 16) + "@db.internal/app\n")
		}
	}
	return b.String()
}

// bestOf returns the fastest of several runs, which filters out scheduler noise
// without hiding a real regression.
func bestOf(runs int, f func()) time.Duration {
	best := time.Duration(1 << 62)
	for i := 0; i < runs; i++ {
		start := time.Now()
		f()
		if d := time.Since(start); d < best {
			best = d
		}
	}
	return best
}

// baselineScan is the reference operation of the budgets: one regular
// expression pass over the same text, which scales with the speed of the
// machine and of the Go regexp engine in the same way as the redactor does.
func baselineScan(text string) {
	baselineRE.FindAllStringIndex(text, -1)
}

var baselineRE = regexp.MustCompile(`[0-9a-f]{40}|token[0-9]+`)

// Budgets as ratios of the baseline measured in the same test, so a slow or
// busy machine moves both sides. Measured on a laptop: clean about 5.6 times
// the baseline, dense about 24.5 times. The limits leave a margin of about
// 3 times for clean and 2.5 times for dense, and still catch a quadratic or
// per-line regexp regression, which costs far more.
const (
	cleanRatioBudget = 20.0
	denseRatioBudget = 60.0
)

func TestRedactBudgets(t *testing.T) {
	if raceEnabled || testing.Short() {
		t.Skip("latency budgets are not asserted under the race detector or in -short mode")
	}
	clean := cleanText(100_000)
	dense := denseText(100_000)
	tr().Redact(clean) // Warm the lazily compiled rules; the budget is for a warm process.
	tr().Redact(dense)

	if _, f := tr().Redact(clean); len(f) != 0 {
		t.Fatalf("clean text produced %d findings", len(f))
	}
	if _, f := tr().Redact(dense); len(f) < 1000 {
		t.Fatalf("dense text produced only %d findings", len(f))
	}
	baseClean := bestOf(7, func() { baselineScan(clean) })
	baseDense := bestOf(7, func() { baselineScan(dense) })
	cleanTime := bestOf(7, func() { tr().Redact(clean) })
	denseTime := bestOf(7, func() { tr().Redact(dense) })
	cleanRatio := float64(cleanTime) / float64(baseClean)
	denseRatio := float64(denseTime) / float64(baseDense)
	t.Logf("100 KB clean: %v = %.1fx baseline %v (budget %.0fx), dense: %v = %.1fx baseline %v (budget %.0fx)",
		cleanTime, cleanRatio, baseClean, cleanRatioBudget, denseTime, denseRatio, baseDense, denseRatioBudget)
	if cleanRatio > cleanRatioBudget {
		t.Errorf("clean 100 KB took %v, %.1fx the baseline %v, budget %.0fx", cleanTime, cleanRatio, baseClean, cleanRatioBudget)
	}
	if denseRatio > denseRatioBudget {
		t.Errorf("dense 100 KB took %v, %.1fx the baseline %v, budget %.0fx", denseTime, denseRatio, baseDense, denseRatioBudget)
	}
}

func BenchmarkRedactClean100KB(b *testing.B) {
	text := cleanText(100_000)
	b.SetBytes(int64(len(text)))
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		tr().Redact(text)
	}
}

func BenchmarkRedactDense100KB(b *testing.B) {
	text := denseText(100_000)
	b.SetBytes(int64(len(text)))
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		tr().Redact(text)
	}
}

func BenchmarkRedactClean1MiB(b *testing.B) {
	text := cleanText(1 << 20)
	b.SetBytes(int64(len(text)))
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		tr().Redact(text)
	}
}

func BenchmarkRedactDense1MiB(b *testing.B) {
	text := denseText(1 << 20)
	b.SetBytes(int64(len(text)))
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		tr().Redact(text)
	}
}

func BenchmarkRedactColdStart(b *testing.B) {
	text := denseText(10_000)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		// A fresh Redactor per iteration: measures loading plus first-call compilation.
		r, err := New(Options{})
		if err != nil {
			b.Fatal(err)
		}
		r.Redact(text)
	}
}

func BenchmarkCredentialPathColdStart(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		r, err := New(Options{})
		if err != nil {
			b.Fatal(err)
		}
		r.CredentialPath("~/.aws/credentials", macHome)
	}
}

func BenchmarkSecretCommandColdStart(b *testing.B) {
	args := []string{"get", "secret", "db", "-o", "yaml"}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		r, err := New(Options{})
		if err != nil {
			b.Fatal(err)
		}
		r.SecretCommand("kubectl", args)
	}
}

func BenchmarkCredentialPath(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		tr().CredentialPath("/work/app/src/main.go", macHome)
	}
}

func BenchmarkCredentialPathMatch(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		tr().CredentialPath("~/.aws/credentials", macHome)
	}
}

func BenchmarkSecretCommand(b *testing.B) {
	args := []string{"get", "secret", "db", "-o", "yaml"}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		tr().SecretCommand("kubectl", args)
	}
}
