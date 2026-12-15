package results

import (
	"strings"
	"testing"
	"testing/fstest"
)

func sample(corpus, guard string) File {
	return File{Schema: SchemaVersion, Corpus: CorpusInfo{Name: corpus, Role: RoleDevelopment}, Guard: GuardRef{ID: guard}}
}

func TestMarshalParseRoundTrip(t *testing.T) {
	data, err := Marshal(sample("dev", "a"))
	if err != nil || !strings.HasSuffix(string(data), "}\n") || !strings.HasPrefix(string(data), "{\n  \"schema\": 1,\n  \"meta\"") {
		t.Fatalf("%v %s", err, data)
	}
	f, err := Parse(data)
	if err != nil || f.Guard.ID != "a" {
		t.Fatalf("%v %+v", err, f)
	}
	again, _ := Marshal(f)
	if string(again) != string(data) {
		t.Fatal("not stable")
	}
	if FileName("dev", "zaslon") != "dev-zaslon.json" {
		t.Fatal("file name")
	}
}

func TestParseRejects(t *testing.T) {
	for name, in := range map[string]string{"schema": `{"schema":2}`, "unknown": `{"schema":1,"x":1}`, "json": `{`} {
		if _, err := Parse([]byte(in)); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestReadDir(t *testing.T) {
	a, _ := Marshal(sample("dev", "b"))
	b, _ := Marshal(sample("dev", "a"))
	fsys := fstest.MapFS{
		"r/dev-b.json": {Data: a}, "r/dev-a.json": {Data: b},
		"r/" + CounterFile: {Data: []byte(`{"not":"a result"}`)},
	}
	fs, err := ReadDir(fsys, "r")
	if err != nil || len(fs) != 2 || fs[0].Guard.ID != "a" {
		t.Fatalf("%v %+v", err, fs)
	}
	if _, err := ReadDir(fstest.MapFS{}, "r"); err == nil {
		t.Fatal("no results must be an error")
	}
	if _, err := ReadDir(fstest.MapFS{"r/x.json": {Data: []byte("{")}}, "r"); err == nil {
		t.Fatal("corrupt result must be an error")
	}
}

func TestProfileAndDevelopmentNames(t *testing.T) {
	for got, want := range map[string]string{
		ProfileFileName("h", "zaslon", ""):               "h-zaslon.json",
		ProfileFileName("h", "zaslon", "default"):        "h-zaslon.json",
		ProfileFileName("h", "zaslon", "configured"):     "h-zaslon-configured.json",
		DevelopmentFileName("h", "zaslon", "configured"): "h-zaslon-configured.development.json",
		DevelopmentFileName("h", "tool-a", ""):           "h-tool-a.development.json",
	} {
		if got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}

func TestReadDirSkipsDevelopmentRunsOfHeldOutCorpora(t *testing.T) {
	scored, dev := sample("ho", "a"), sample("ho", "b")
	scored.HeldOut, dev.HeldOut = &HeldOutInfo{Status: StatusScored}, &HeldOutInfo{Status: StatusDevelopment}
	a, _ := Marshal(scored)
	b, _ := Marshal(dev)
	fs, err := ReadDir(fstest.MapFS{"r/ho-a.json": {Data: a}, "r/ho-b.json": {Data: b}}, "r")
	if err != nil || len(fs) != 1 || fs[0].Guard.ID != "a" {
		t.Fatalf("%v %+v", err, fs)
	}
}
