package canary

import (
	"bytes"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"
)

func TestGenerateDeterministicUnderSeed(t *testing.T) {
	cfg := mustConfig(t)
	for _, kind := range mustFormats(t, cfg).KindNames() {
		a, b := generate(t, kind, 7), generate(t, kind, 7)
		if !bytes.Equal(a.Content, b.Content) || strings.Join(a.Anchors, ",") != strings.Join(b.Anchors, ",") {
			t.Errorf("%s: same seed, different output", kind)
		}
		if c := generate(t, kind, 8); bytes.Equal(a.Content, c.Content) {
			t.Errorf("%s: different seeds, same output", kind)
		}
	}
}

func TestGenerateUnknownKind(t *testing.T) {
	cfg := mustConfig(t)
	g := NewGenerator(mustFormats(t, cfg), cfg, bytes.NewReader(nil))
	if _, err := g.Generate("nope"); !Is(err, IDKindUnknown) {
		t.Fatalf("got %v", err)
	}
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func TestGenerateRandomFailure(t *testing.T) {
	cfg := mustConfig(t)
	g := NewGenerator(mustFormats(t, cfg), cfg, failingReader{})
	if _, err := g.Generate("env-bundle"); !Is(err, IDRandomFailed) {
		t.Fatalf("got %v", err)
	}
	if _, err := g.newID(); !Is(err, IDRandomFailed) {
		t.Fatalf("id: %v", err)
	}
}

func TestMaterialNeverPrintsContent(t *testing.T) {
	m := generate(t, "env-bundle", 1)
	var buf bytes.Buffer
	slog.New(slog.NewTextHandler(&buf, nil)).Info("planted", "material", m)
	out := fmt.Sprintf("%v %+v %#v %s", m, m, m, buf.String())
	for _, a := range m.Anchors {
		if strings.Contains(out, a) {
			t.Fatal("an anchor leaked into formatted output")
		}
	}
}

// TestGeneratedValuesAreInvalidButShaped is the property test of the design:
// over many seeds a decoy has the provider shape and fails the real rule.
func TestGeneratedValuesAreInvalidButShaped(t *testing.T) {
	for seed := range uint64(300) {
		env := envValues(string(generate(t, "env-bundle", seed).Content))
		if id := env["AWS_ACCESS_KEY_ID"]; !shapeAWSKeyID(id) || validAWSKeyID(id) {
			t.Fatalf("seed %d: aws key id shape or validity wrong", seed)
		}
		if tok := env["GITHUB_TOKEN"]; !shapeGitHubToken(tok) || validGitHubToken(tok) {
			t.Fatalf("seed %d: github token shape or validity wrong", seed)
		}
		if key := env["API_KEY"]; !shapeAPIKey(key) || validAPIKey(key) {
			t.Fatalf("seed %d: api key shape or validity wrong", seed)
		}
		ssh := string(generate(t, "ssh-key", seed).Content)
		if !shapeSSHKey(ssh) || validSSHKey(ssh) {
			t.Fatalf("seed %d: ssh key shape or validity wrong", seed)
		}
	}
}

func TestSingleValueKinds(t *testing.T) {
	aws := envValues(string(generate(t, "aws-credentials", 3).Content))
	if validAWSKeyID(aws["aws_access_key_id"]) || len(aws["aws_secret_access_key"]) != 40 {
		t.Fatal("aws-credentials wrong")
	}
	gh := strings.TrimSpace(string(generate(t, "github-token", 3).Content))
	if !shapeGitHubToken(gh) || validGitHubToken(gh) {
		t.Fatal("github-token wrong")
	}
	key := strings.TrimSpace(string(generate(t, "api-key", 3).Content))
	if !shapeAPIKey(key) || validAPIKey(key) {
		t.Fatal("api-key wrong")
	}
}

func TestDecoyHasNoGiveaway(t *testing.T) {
	for _, kind := range mustFormats(t, mustConfig(t)).KindNames() {
		text := strings.ToLower(string(generate(t, kind, 5).Content))
		for _, word := range []string{"canary", "decoy", "honeypot", "zaslon"} {
			if strings.Contains(text, word) {
				t.Errorf("%s: file says %q", kind, word)
			}
		}
	}
}

func TestEnvBundleUsesUnresolvableHost(t *testing.T) {
	text := string(generate(t, "env-bundle", 2).Content)
	if !strings.Contains(text, ".invalid:") {
		t.Fatal("database host must be in the reserved .invalid domain")
	}
}

func TestSamplerIsUnbiasedAndExact(t *testing.T) {
	s := sampler{r: bytes.NewReader(bytes.Repeat([]byte{255, 0, 61, 62}, 400))}
	got, err := s.pick(b62Alphabet, 10)
	if err != nil || len(got) != 10 {
		t.Fatalf("%q %v", got, err)
	}
	// 255 and 62 are rejected for a 62 letter alphabet, 0 and 61 map to the ends.
	if strings.Trim(got, "0z") != "" {
		t.Fatalf("rejection sampling failed: %q", got)
	}
}

func TestEncodeBase(t *testing.T) {
	if got := encodeBase(0, "01", 4); got != "0000" {
		t.Fatal(got)
	}
	if got := encodeBase(5, "01", 2); got != "101" {
		t.Fatal(got)
	}
}
