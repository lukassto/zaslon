package secrets

import (
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/lukassto/zaslon/internal/secrets/data"
	"github.com/lukassto/zaslon/internal/secrets/internal/spec"
)

// genVersion is the gitleaks tag the vendored rules were taken from. It must
// match the -version flag of the go:generate line in doc.go.
const genVersion = "v8.30.1"

// patchedData returns a copy of the embedded data in which the named files are
// rewritten by the given functions.
func patchedData(t *testing.T, patch map[string]func(string) string) fs.FS {
	t.Helper()
	out := fstest.MapFS{}
	err := fs.WalkDir(data.FS(), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(data.FS(), p)
		if err != nil {
			return err
		}
		if f, ok := patch[p]; ok {
			b = []byte(f(string(b)))
		}
		out[p] = &fstest.MapFile{Data: b}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func replaceOnce(old, repl string) func(string) string {
	return func(s string) string {
		if !strings.Contains(s, old) {
			panic("patch target not found: " + old)
		}
		return strings.Replace(s, old, repl, 1)
	}
}

func TestEmbeddedDataIsValidAndCompiles(t *testing.T) {
	r, err := New(Options{Strict: true})
	if err != nil {
		t.Fatal(err)
	}
	gen, extra, err := r.RuleCounts()
	if err != nil {
		t.Fatal(err)
	}
	if gen < 200 || extra < 20 {
		t.Errorf("rule counts look wrong: generated %d, extra %d", gen, extra)
	}
	if g, e := RuleCounts(); g != gen || e != extra {
		t.Errorf("package-level RuleCounts = %d, %d, want %d, %d", g, e, gen, extra)
	}
}

func TestConstantsMirrorTheData(t *testing.T) {
	limits, err := spec.LoadLimits(data.FS())
	if err != nil {
		t.Fatal(err)
	}
	if limits.MaxInput != MaxInput {
		t.Errorf("MaxInput = %d, data says %d", MaxInput, limits.MaxInput)
	}
	if limits.SystemRules.Oversize != RuleOversize || limits.SystemRules.ScanLimit != RuleScanLimit || limits.SystemRules.EnvDumpValue != RuleEnvDumpValue {
		t.Errorf("system rule ids %q, %q differ from the constants", limits.SystemRules.Oversize, limits.SystemRules.ScanLimit)
	}
	ph := limits.Placeholder
	if ph.Prefix != fallbackPlaceholderPrefix || ph.Suffix != fallbackPlaceholderSuffix {
		t.Errorf("fallback placeholder %q %q differs from the data", fallbackPlaceholderPrefix, fallbackPlaceholderSuffix)
	}
	if v := limits.Unavailable; v.Rule != fallbackRule || v.Category != fallbackCategory || v.Why != fallbackWhy {
		t.Errorf("fallback verdict differs from the data: %+v", v)
	}
}

func TestGeneratedRulesSource(t *testing.T) {
	gen, _, err := spec.LoadRules(data.FS())
	if err != nil {
		t.Fatal(err)
	}
	if gen.Source != "gitleaks "+genVersion {
		t.Errorf("source = %q, test expects gitleaks %s", gen.Source, genVersion)
	}
	if len(gen.Excluded) == 0 || gen.InputSHA256 == "" {
		t.Error("the generated file must record exclusions and the input digest")
	}
}

func TestEveryPostNameResolves(t *testing.T) {
	for _, name := range spec.PostNames() {
		f, err := tr().posts.lookup(name)
		if err != nil || f == nil {
			t.Errorf("post check %q does not resolve: %v", name, err)
		}
	}
	if len(tr().posts.byName) != len(spec.PostNames()) {
		t.Error("the engine and the schema disagree on the set of post checks")
	}
}

func TestBadDataIsRejected(t *testing.T) {
	tests := []struct {
		name  string
		patch map[string]func(string) string
	}{
		{"unknown key in limits", map[string]func(string) string{spec.FileLimits: replaceOnce("chunk_size:", "chunk_sizee:")}},
		{"negative chunk", map[string]func(string) string{spec.FileLimits: replaceOnce("chunk_size: 262144", "chunk_size: -1")}},
		{"placeholder without colon", map[string]func(string) string{spec.FileLimits: replaceOnce("prefix: '[REDACTED:'", "prefix: '[REDACTED'")}},
		{"duplicate rule id", map[string]func(string) string{spec.FileRulesExtra: replaceOnce("id: openai-legacy-key", "id: anthropic-token")}},
		{"unknown post check", map[string]func(string) string{spec.FileRulesExtra: replaceOnce("post: cookie", "post: nothing")}},
		{"ill-formed rule id", map[string]func(string) string{spec.FileRulesExtra: replaceOnce("id: groq-api-key", "id: Groq_API")}},
		{"duplicate command name", map[string]func(string) string{spec.FileCommands: replaceOnce("names: [env]", "names: [printenv]")}},
		{"unknown names key", map[string]func(string) string{spec.FileNames: replaceOnce("needs_company:", "needs_companyy:")}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r, err := New(Options{Data: patchedData(t, tc.patch), Strict: true})
			if err == nil {
				t.Fatalf("bad data was accepted: %v", r)
			}
		})
	}
}

func TestBrokenRegexFailsStrictAndClosed(t *testing.T) {
	patch := map[string]func(string) string{spec.FileRulesExtra: replaceOnce(`\b(gsk_[A-Za-z0-9]{52})\b`, `\b(gsk_[A-Za-z0-9]{52}\b`)}
	if _, err := New(Options{Data: patchedData(t, patch), Strict: true}); err == nil {
		t.Fatal("strict start-up accepted a regex that does not compile")
	}
	// Lazy mode starts, and a rule that cannot run redacts the chunk instead of
	// silently protecting less.
	r, err := New(Options{Data: patchedData(t, patch)})
	if err != nil {
		t.Fatal(err)
	}
	out, f := r.Redact("some text with gsk_ in it")
	if len(f) != 1 || f[0].Rule != RuleScanLimit || !strings.HasPrefix(out, "[REDACTED:") {
		t.Fatalf("got %q, %v, want the chunk redacted with %s", out, f, RuleScanLimit)
	}
}

func TestMissingDataFailsClosed(t *testing.T) {
	missing := fstest.MapFS{}
	for _, name := range []string{spec.FileLimits, spec.FileNames} {
		b, err := fs.ReadFile(data.FS(), name)
		if err != nil {
			t.Fatal(err)
		}
		missing[name] = &fstest.MapFile{Data: b}
	}
	r, err := New(Options{Data: missing})
	if err != nil {
		t.Fatal(err)
	}
	out, f := r.Redact("anything")
	if out == "anything" || len(f) != 1 || f[0].Start != 0 || f[0].End != len("anything") {
		t.Fatalf("unreadable rules must redact the whole input, got %q, %v", out, f)
	}
	if m, ok := r.CredentialPath("/tmp/x", "/home/dev"); !ok || m.Rule == "" {
		t.Fatalf("an unavailable catalogue must match, got %+v %v", m, ok)
	}
	if m, ok := r.SecretCommand("ls", nil); !ok || m.Rule == "" {
		t.Fatalf("an unavailable command table must match, got %+v %v", m, ok)
	}
	if _, err := New(Options{Data: fstest.MapFS{}}); err == nil {
		t.Fatal("New must fail without limits")
	}
}

func TestPackageLevelFunctionsMatchARedactor(t *testing.T) {
	in := "token " + cat("gh", "p_", rnd(9, alphaAlnum, 36)) + "\n"
	want, wantF := tr().Redact(in)
	got, gotF := Redact(in)
	if got != want || len(gotF) != len(wantF) {
		t.Fatalf("package-level Redact differs: %q vs %q", got, want)
	}
	if m, ok := CredentialPath("~/.aws/credentials", "/home/dev"); !ok || m.Rule != "aws-credentials" {
		t.Fatalf("CredentialPath = %+v %v", m, ok)
	}
	if m, ok := SecretCommand("printenv", nil); !ok || m.Rule != "env-dump" {
		t.Fatalf("SecretCommand = %+v %v", m, ok)
	}
}

func TestFallbackTexts(t *testing.T) {
	out, f := failClosedText("secret")
	if out != "[REDACTED:"+RuleScanLimit+"]" || len(f) != 1 || f[0].End != 6 {
		t.Fatalf("failClosedText = %q %v", out, f)
	}
	if out, f := failClosedText(""); out != "" || f != nil {
		t.Fatal("empty input stays empty")
	}
	if m := unavailableMatch(); m.Rule == "" || m.Category == "" || m.Why == "" {
		t.Fatalf("unavailableMatch = %+v", m)
	}
}
