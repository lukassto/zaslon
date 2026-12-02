package migrate

import (
	"embed"
	"errors"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

//go:embed testdata
var fixtures embed.FS

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := fixtures.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func configFormat() Format {
	return Format{Name: "config", Key: "version", Oldest: 0, Current: 1, Steps: ConfigSteps()}
}

// chainFormat is a synthetic two step chain: 0 renames a key, 1 adds a default.
func chainFormat() Format {
	return Format{Name: "chain", Key: "version", Oldest: 0, Current: 2, Steps: []Step{
		{From: 0, Apply: func(root *yaml.Node) error {
			for i := 0; i+1 < len(root.Content); i += 2 {
				if root.Content[i].Value == "colour" {
					root.Content[i].Value = "color"
				}
			}
			return nil
		}},
		{From: 1, Apply: func(root *yaml.Node) error {
			root.Content = append(root.Content,
				&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "size"},
				&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: "10"})
			return nil
		}},
	}}
}

func TestRealChainsAreComplete(t *testing.T) {
	if err := configFormat().Validate(); err != nil {
		t.Error(err)
	}
	policy := Format{Name: "policy", Key: "version", Oldest: 1, Current: 1, Steps: PolicySteps()}
	if err := policy.Validate(); err != nil {
		t.Error(err)
	}
}

func TestConfigV0ToV1KeepsComments(t *testing.T) {
	got, rep, err := configFormat().UpgradeBytes("config.yml", fixture(t, "config_v0.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if rep != (Report{From: 0, To: 1}) || !rep.Changed() {
		t.Errorf("report = %+v", rep)
	}
	if want := string(fixture(t, "config_v1.golden.yml")); string(got) != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestChainRunsEveryStepInOrder(t *testing.T) {
	got, rep, err := chainFormat().UpgradeBytes("c.yml", fixture(t, "chain_v0.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if rep != (Report{From: 0, To: 2}) {
		t.Errorf("report = %+v", rep)
	}
	if want := string(fixture(t, "chain_v2.golden.yml")); string(got) != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestChainStartsAtTheDeclaredVersion(t *testing.T) {
	got, rep, err := chainFormat().UpgradeBytes("c.yml", []byte("version: 1\ncolor: red\n"))
	if err != nil {
		t.Fatal(err)
	}
	if rep != (Report{From: 1, To: 2}) || !strings.Contains(string(got), "size: 10") || strings.Contains(string(got), "colour") {
		t.Errorf("rep %+v got:\n%s", rep, got)
	}
}

func TestCurrentDocumentIsReturnedByteForByte(t *testing.T) {
	in := []byte("version: 1\n\n\npreset:    strict   # odd spacing\n")
	got, rep, err := configFormat().UpgradeBytes("c.yml", in)
	if err != nil || rep.Changed() || string(got) != string(in) {
		t.Errorf("got %q %+v %v", got, rep, err)
	}
}

func TestUpgradeIsIdempotent(t *testing.T) {
	first, _, err := chainFormat().UpgradeBytes("c.yml", fixture(t, "chain_v0.yml"))
	if err != nil {
		t.Fatal(err)
	}
	second, rep, err := chainFormat().UpgradeBytes("c.yml", first)
	if err != nil || rep.Changed() || string(second) != string(first) {
		t.Errorf("second run changed the document: %+v %v", rep, err)
	}
}

func TestUpgradeDoesNotChangeItsInput(t *testing.T) {
	var doc yaml.Node
	if err := yaml.Unmarshal(fixture(t, "chain_v0.yml"), &doc); err != nil {
		t.Fatal(err)
	}
	before, _ := Encode(&doc)
	if _, _, err := chainFormat().Upgrade("c.yml", &doc); err != nil {
		t.Fatal(err)
	}
	after, _ := Encode(&doc)
	if string(before) != string(after) {
		t.Errorf("input changed:\n%s\n%s", before, after)
	}
}

func TestEmptyDocumentIsVersionZero(t *testing.T) {
	for _, in := range []string{"", "# only a comment\n", "\n"} {
		got, rep, err := configFormat().UpgradeBytes("c.yml", []byte(in))
		if err != nil || rep != (Report{From: 0, To: 1}) || !strings.Contains(string(got), "version: 1") {
			t.Errorf("%q: got %q %+v %v", in, got, rep, err)
		}
	}
}

func TestNewerVersionIsRefusedWithDetails(t *testing.T) {
	_, _, err := configFormat().UpgradeBytes("/home/u/config.yml", []byte("version: 7\npreset: strict\n"))
	var ne *NewerError
	if !errors.As(err, &ne) {
		t.Fatalf("err = %v", err)
	}
	if ne.File != "/home/u/config.yml" || ne.Found != 7 || ne.Known != 1 || ne.Format != "config" {
		t.Errorf("error = %+v", ne)
	}
	for _, want := range []string{"/home/u/config.yml", "version 7", "up to version 1"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("%q missing from %q", want, err)
		}
	}
}

func TestOlderThanOldestIsRefused(t *testing.T) {
	f := Format{Name: "policy", Key: "version", Oldest: 1, Current: 1, Steps: PolicySteps()}
	for _, in := range []string{"rules: []\n", "version: 0\n", ""} {
		_, _, err := f.UpgradeBytes("p.yml", []byte(in))
		var ve *VersionError
		if !errors.As(err, &ve) {
			t.Errorf("%q: err = %v", in, err)
		}
	}
}

func TestBadVersionFields(t *testing.T) {
	for _, in := range []string{"version: one\n", "version: 1.5\n", "version: -1\n", "version: [1]\n", "- a\n", "just text\n", "version: 1: x\n"} {
		_, _, err := configFormat().UpgradeBytes("c.yml", []byte(in))
		if err == nil {
			t.Errorf("%q was accepted", in)
		}
	}
}

func TestStepFailureIsReported(t *testing.T) {
	f := chainFormat()
	f.Steps[0].Apply = func(*yaml.Node) error { return errors.New("boom") }
	_, _, err := f.UpgradeBytes("c.yml", []byte("a: b\n"))
	if err == nil || !strings.Contains(err.Error(), "version 0") || !strings.Contains(err.Error(), "boom") {
		t.Errorf("err = %v", err)
	}
}

func TestValidateRejectsBrokenChains(t *testing.T) {
	ok := func(*yaml.Node) error { return nil }
	cases := map[string]Format{
		"no name":      {Key: "version", Current: 0},
		"no key":       {Name: "x", Current: 0},
		"inverted":     {Name: "x", Key: "version", Oldest: 2, Current: 1},
		"negative":     {Name: "x", Key: "version", Oldest: -1, Current: 1},
		"missing step": {Name: "x", Key: "version", Current: 2, Steps: []Step{{From: 0, Apply: ok}}},
		"wrong order":  {Name: "x", Key: "version", Current: 2, Steps: []Step{{From: 1, Apply: ok}, {From: 0, Apply: ok}}},
		"nil apply":    {Name: "x", Key: "version", Current: 1, Steps: []Step{{From: 0}}},
	}
	for name, f := range cases {
		if f.Validate() == nil {
			t.Errorf("%s: accepted", name)
		}
		if _, _, err := f.Upgrade("f", &yaml.Node{}); err == nil {
			t.Errorf("%s: Upgrade ran a broken chain", name)
		}
	}
}

func TestCheckKnown(t *testing.T) {
	if err := CheckKnown("trust", "t.json", 1, 1); err != nil {
		t.Error(err)
	}
	var ne *NewerError
	if err := CheckKnown("trust", "t.json", 2, 1); !errors.As(err, &ne) || ne.Found != 2 {
		t.Errorf("err = %v", err)
	}
}

func TestErrorTextWithoutFile(t *testing.T) {
	if got := (&NewerError{Format: "audit", Found: 3, Known: 1}).Error(); !strings.HasPrefix(got, "the document is audit") {
		t.Errorf("text = %q", got)
	}
	if got := (&VersionError{Format: "audit", Detail: "x"}).Error(); !strings.Contains(got, "the document (audit format): x") {
		t.Errorf("text = %q", got)
	}
}

func TestAliasesSurviveTheCopy(t *testing.T) {
	in := "base: &b {x: 1}\nother: *b\n"
	got, _, err := configFormat().UpgradeBytes("c.yml", []byte(in))
	if err != nil || !strings.Contains(string(got), "*b") || !strings.Contains(string(got), "&b") {
		t.Errorf("got %q %v", got, err)
	}
}

func TestRecursiveAnchorDoesNotHang(t *testing.T) {
	if _, _, err := configFormat().UpgradeBytes("c.yml", []byte("a: &a [*a]\n")); err != nil {
		t.Log(err) // refusing is fine, hanging is not
	}
}

func TestUpgradeKeepsBlankLinesAndComments(t *testing.T) {
	in := []byte("version: 1\ncolor: red\n\n# group two\nname: x\n\nnested:\n  a: 1\n\n  b: 2\n")
	got, rep, err := chainFormat().UpgradeBytes("c.yml", in)
	if err != nil || !rep.Changed() {
		t.Fatalf("rep %+v err %v", rep, err)
	}
	s := string(got)
	for _, want := range []string{"\n\n# group two\n", "x\n\nnested:", "a: 1\n\n  b: 2"} {
		if !strings.Contains(s, want) {
			t.Errorf("lost %q in:\n%s", want, s)
		}
	}
}

func TestUpgradeLeavesBlockScalarsIntact(t *testing.T) {
	in := []byte("version: 1\ncolor: red\ntext: |\n  one\n\n  two\n")
	got, _, err := chainFormat().UpgradeBytes("c.yml", in)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(got), "zaslon-blank") || !strings.Contains(string(got), "one\n\n  two") {
		t.Errorf("block scalar changed:\n%s", got)
	}
}

func TestMarkBlankLinesRefusesAMarkerInTheInput(t *testing.T) {
	if _, ok := markBlankLines([]byte("a: 1\n" + blankMarker + "\n")); ok {
		t.Error("marked a document that already holds the marker")
	}
}
