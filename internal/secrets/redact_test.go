package secrets

import (
	"crypto/sha256"
	"encoding/hex"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/lukassto/zaslon/internal/secrets/internal/spec"
)

// TestFindingHasNoText guards the API promise that a Finding never carries
// matched text: only a rule id and two offsets.
func TestFindingHasNoText(t *testing.T) {
	typ := reflect.TypeOf(Finding{})
	want := map[string]reflect.Kind{"Rule": reflect.String, "Start": reflect.Int, "End": reflect.Int}
	if typ.NumField() != len(want) {
		t.Fatalf("Finding has %d fields, want %d", typ.NumField(), len(want))
	}
	for i := 0; i < typ.NumField(); i++ {
		f := typ.Field(i)
		if want[f.Name] != f.Type.Kind() {
			t.Errorf("field %s has kind %v", f.Name, f.Type.Kind())
		}
	}
}

func TestRedactEmptyAndPlain(t *testing.T) {
	if out, f := tr().Redact(""); out != "" || f != nil {
		t.Fatalf("empty input: got %q, %v", out, f)
	}
	text := "nothing to see here\n"
	if out, f := tr().Redact(text); out != text || f != nil {
		t.Fatalf("plain input changed: %q, %v", out, f)
	}
}

func TestRedactPlaceholderFormat(t *testing.T) {
	key := cat("AK", "IA", rnd(1, alphaUpper32, 16))
	out, f := tr().Redact("a " + key + " b")
	if out != "a [REDACTED:aws-access-token] b" {
		t.Fatalf("unexpected output %q", out)
	}
	if len(f) != 1 || f[0].Start != 2 || f[0].End != 2+len(key) {
		t.Fatalf("unexpected findings %v", f)
	}
}

// TestRedactChunkBoundary puts a secret across the seam between two chunks:
// it must be found exactly once and never skipped.
func TestRedactChunkBoundary(t *testing.T) {
	key := awsLikeKey(2)
	for _, offset := range []int{tr().limits.ChunkSize - len(key)/2, tr().limits.ChunkSize - len(key), tr().limits.ChunkSize - 1, tr().limits.ChunkSize, 2*tr().limits.ChunkSize - 5} {
		text := strings.Repeat("x", offset-1) + " " + key + strings.Repeat(" z", 50)
		out, f := tr().Redact(text)
		if strings.Contains(out, key) {
			t.Fatalf("offset %d: secret survived", offset)
		}
		if len(f) != 1 {
			t.Fatalf("offset %d: %d findings, want 1", offset, len(f))
		}
	}
}

// TestRedactLargeInputIsScannedFully checks the documented cap strategy for
// 1 MiB input: all secrets anywhere in it are found, none skipped.
func TestRedactLargeInputIsScannedFully(t *testing.T) {
	var b strings.Builder
	var keys []string
	filler := strings.Repeat("lorem ipsum dolor sit amet\n", 1000)
	for i := 0; b.Len() < 1<<20; i++ {
		b.WriteString(filler)
		k := cat("gh", "p_", rnd(uint64(1000+i), alphaAlnum, 36))
		keys = append(keys, k)
		b.WriteString("token " + k + "\n")
	}
	out, f := tr().Redact(b.String())
	for i, k := range keys {
		if strings.Contains(out, k) {
			t.Fatalf("secret %d of %d survived", i, len(keys))
		}
	}
	if len(f) != len(keys) {
		t.Fatalf("%d findings for %d secrets", len(f), len(keys))
	}
}

func TestRedactOversizeIsVisible(t *testing.T) {
	text := strings.Repeat("a", MaxInput+100)
	out, f := tr().Redact(text)
	if len(f) != 1 || f[0].Rule != RuleOversize || f[0].Start != MaxInput || f[0].End != len(text) {
		t.Fatalf("unexpected findings %v", f)
	}
	if !strings.HasSuffix(out, "[REDACTED:"+RuleOversize+"]") {
		t.Fatal("the unscanned tail must be replaced by a visible placeholder")
	}
}

// TestRedactMatchCap checks the per-rule cap: past it the rest of the chunk is
// redacted wholesale instead of being skipped.
func TestRedactMatchCap(t *testing.T) {
	var b strings.Builder
	var keys []string
	for i := 0; i < tr().limits.MaxMatchesPerRule+500; i++ {
		k := awsLikeKey(uint64(5000 + i))
		keys = append(keys, k)
		b.WriteString(k + " ")
	}
	out, f := tr().Redact(b.String())
	for i, k := range keys {
		if strings.Contains(out, k) {
			t.Fatalf("secret %d survived the match cap", i)
		}
	}
	if f[len(f)-1].Rule != RuleScanLimit {
		t.Fatalf("last finding is %q, want %q", f[len(f)-1].Rule, RuleScanLimit)
	}
}

// TestRedactRepeatedSecrets checks that a value identified once is redacted
// everywhere, also where no context names it.
func TestRedactRepeatedSecrets(t *testing.T) {
	v := rnd(7, alphaAlnum, 32)
	text := "API_KEY=" + v + "\nsome output\necho " + v + "\n"
	out, f := tr().Redact(text)
	if strings.Contains(out, v) {
		t.Fatal("repeated secret survived")
	}
	if len(f) != 2 {
		t.Fatalf("%d findings, want 2: %v", len(f), f)
	}
	short := "PASSWORD=abc123\necho abc123\n"
	if out, _ := tr().Redact(short); !strings.Contains(out, "echo abc123") {
		t.Fatal("short values must not be hunted elsewhere")
	}
}

func TestRedactIsDeterministicAndConcurrencySafe(t *testing.T) {
	input := "token " + cat("gh", "p_", rnd(9, alphaAlnum, 36)) + "\nDB_PASSWORD=hunter22\n"
	want, wantF := tr().Redact(input)
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				got, f := tr().Redact(input)
				if got != want || !reflect.DeepEqual(f, wantF) {
					t.Error("result differs between runs")
					return
				}
			}
		}()
	}
	wg.Wait()
}

func TestMergeHits(t *testing.T) {
	hits := []hit{
		{Finding{"generic", 0, 10}, tr().limits.Priorities.Generic},
		{Finding{"specific", 5, 12}, tr().limits.Priorities.Specific},
		{Finding{"other", 20, 25}, tr().limits.Priorities.Context},
		{Finding{"bad-empty", 30, 30}, tr().limits.Priorities.Specific},
		{Finding{"bad-range", 90, 120}, tr().limits.Priorities.Specific},
		{Finding{"touching", 25, 28}, tr().limits.Priorities.Context},
	}
	got := mergeHits(hits, 100)
	want := []Finding{{"specific", 0, 12}, {"other", 20, 25}, {"touching", 25, 28}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if len(hits) != 6 {
		t.Fatal("mergeHits must not shrink its input")
	}
}

func TestSecretSpan(t *testing.T) {
	tests := []struct {
		name       string
		loc        []int
		group      int
		start, end int
	}{
		{"whole match without groups", []int{3, 9}, 0, 3, 9},
		{"first group", []int{0, 20, 5, 10}, 0, 5, 10},
		{"skips a group that did not take part", []int{0, 20, -1, -1, 6, 8}, 0, 6, 8},
		{"explicit group", []int{0, 20, 1, 2, 6, 8}, 2, 6, 8},
		{"explicit group that did not match falls back", []int{0, 20, 1, 2, -1, -1}, 2, 1, 2},
	}
	for _, tc := range tests {
		s, e := secretSpan(tc.loc, tc.group)
		if s != tc.start || e != tc.end {
			t.Errorf("%s: got [%d,%d), want [%d,%d)", tc.name, s, e, tc.start, tc.end)
		}
	}
}

func TestShannon(t *testing.T) {
	if shannon("") != 0 || shannon("aaaa") != 0 {
		t.Fatal("constant strings have zero entropy")
	}
	if got := shannon("abcd"); got < 1.99 || got > 2.01 {
		t.Fatalf("shannon(abcd) = %v, want 2", got)
	}
}

func TestAsciiLower(t *testing.T) {
	if got := asciiLower("MiXeD-İ_ok"); got != "mixed-İ_ok" {
		t.Fatalf("got %q", got)
	}
	// Offsets must survive: strings.ToLower would change the length of this one.
	in := "İİİ AKIA"
	if len(asciiLower(in)) != len(in) {
		t.Fatal("asciiLower changed the byte length")
	}
	if asciiLower("already lower") != "already lower" {
		t.Fatal("lower case input must come back unchanged")
	}
}

func TestClassifyName(t *testing.T) {
	tests := []struct {
		name string
		want nameKind
	}{
		{"API_KEY", nameToken},
		{"apiKey", nameToken},
		{"x-api-key", nameToken},
		{"GITHUB_TOKEN", nameToken},
		{"AWS_SECRET_ACCESS_KEY", nameToken},
		{"client_secret", nameToken},
		{"clientSecret", nameToken},
		{"auth", nameToken},
		{"Authorization", nameToken},
		{"private_key", nameToken},
		{"client-key-data", nameToken},
		{"DB_PASSWORD", namePassword},
		{"passwd", namePassword},
		{"db_PWD", namePassword},
		{"passphrase", namePassword},
		{"max_tokens", nameOther},
		{"tokenizer", nameOther},
		{"author", nameOther},
		{"key", nameOther},
		{"token_type", nameOther},
		{"TOKEN_FILE", nameOther},
		{"SSH_AUTH_SOCK", nameOther},
		{"password_required", nameOther},
		{"secret_name", nameOther},
		{"certificate-authority-data", nameOther},
		{"HOME", nameOther},
		{"", nameOther},
	}
	for _, tc := range tests {
		if got := tr().cls.classify(tc.name); got != tc.want {
			t.Errorf("tr().cls.classify(%q) = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestPlausibleValue(t *testing.T) {
	tok := rnd(1, alphaB64URL, 40)
	tests := []struct {
		name     string
		kind     nameKind
		v        string
		quoted   bool
		envShape bool
		want     bool
	}{
		{"random token", nameToken, tok, false, false, true},
		{"identifier is not a token", nameToken, "someFunctionName", false, false, false},
		{"quoted word is a label", nameToken, "plainlongwordvalue", true, false, false},
		{"long random letters pass without digits", nameToken, rnd(3, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ", 48), true, false, true},
		{"token with blanks", nameToken, "token with 123 blanks inside", true, false, false},
		{"dotted identifier", nameToken, "modadvapi32.NewProc", false, false, false},
		{"hex literal", namePassword, "0x216abc", false, false, false},
		{"too short token", nameToken, "abc123", false, false, false},
		{"password with digit", namePassword, "hunter22", false, false, true},
		{"unquoted lower word password", namePassword, "hunter", false, false, false},
		{"unquoted dotted words password", namePassword, "GID:user_list", false, false, false},
		{"quoted word password", namePassword, "hunter", true, false, true},
		{"env short password", namePassword, "abc", false, true, true},
		{"type word", namePassword, "string", true, false, false},
		{"placeholder part", nameToken, "your_token_here_please", true, false, false},
		{"env reference", nameToken, "${SOME_TOKEN_VALUE}", true, false, false},
		{"function call", nameToken, "getToken(ctx)xx12", false, false, false},
		{"repeated char", nameToken, strings.Repeat("a", 20), true, false, false},
		{"path", nameToken, "/var/run/secrets/token1", false, false, false},
		{"other name", nameOther, tok, true, true, false},
		{"empty", nameToken, "", true, false, false},
	}
	for _, tc := range tests {
		if got := tr().cls.plausible(tc.kind, tc.v, tc.quoted, tc.envShape); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestAllowed(t *testing.T) {
	text := "first line\nname = valueXYZ and more\nlast line"
	ms, me := strings.Index(text, "name"), strings.Index(text, " and")
	ss, se := strings.Index(text, "valueXYZ"), strings.Index(text, " and")
	sum := sha256.Sum256([]byte("valueXYZ"))
	tests := []struct {
		name string
		def  spec.Allow
		want bool
	}{
		{"regex on secret", spec.Allow{Regexes: []string{"^valueX"}}, true},
		{"regex on secret misses", spec.Allow{Regexes: []string{"^name"}}, false},
		{"regex on match", spec.Allow{Regexes: []string{"^name ="}, Target: "match"}, true},
		{"regex on line", spec.Allow{Regexes: []string{"and more$"}, Target: "line"}, true},
		{"regex on line does not leak into other lines", spec.Allow{Regexes: []string{"first line"}, Target: "line"}, false},
		{"stopword", spec.Allow{Stopwords: []string{"valuexyz"}}, true},
		{"stopword misses", spec.Allow{Stopwords: []string{"other"}}, false},
		{"digest", spec.Allow{SecretSHA256: []string{hex.EncodeToString(sum[:])}}, true},
		{"digest misses", spec.Allow{SecretSHA256: []string{strings.Repeat("0", 64)}}, false},
	}
	for _, tc := range tests {
		compiled, err := compileAllows([]spec.Allow{tc.def})
		if err != nil {
			t.Fatal(err)
		}
		got := allowed(compiled, allowCheck{text: text, ms: ms, me: me, secretStart: ss, secretEnd: se})
		if got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestCompileAllowsRejectsBrokenRegex(t *testing.T) {
	if _, err := compileAllows([]spec.Allow{{Regexes: []string{"("}}}); err == nil {
		t.Fatal("a broken allowlist regex must be an error, not silently dropped")
	}
}

// TestRedactDockerInspectEnv pins the promise behind the plain `docker inspect`
// allow: the Env array of the usual inspect JSON loses its secret values while
// the harmless entries stay readable.
func TestRedactDockerInspectEnv(t *testing.T) {
	const token = "ghp_abcdefghijklmnopqrstuvwxyz0123456789"
	in := `[{"Id":"abc","Config":{"Env":["PATH=/usr/bin","DB_PASSWORD=hunter2hunter2xyz","GITHUB_TOKEN=` + token + `"]}}]`
	out, f := tr().Redact(in)
	if len(f) == 0 {
		t.Fatal("no finding in an inspect Env array")
	}
	for _, leak := range []string{token, "hunter2hunter2xyz"} {
		if strings.Contains(out, leak) {
			t.Errorf("secret value survived: %q", out)
		}
	}
	if !strings.Contains(out, "PATH=/usr/bin") {
		t.Errorf("harmless entry was lost: %q", out)
	}
}
