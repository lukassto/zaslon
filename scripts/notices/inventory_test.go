package main

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
)

type fakeLister struct {
	byPlatform map[string][]listedPackage
	err        error
	calls      int
}

func (f *fakeLister) list(_ context.Context, _ string, p platform) ([]listedPackage, error) {
	f.calls++
	return f.byPlatform[p.goos], f.err
}

func mod(path, version string) *listedModule {
	return &listedModule{Path: path, Version: version, Dir: "/m/" + path}
}

func basePackages() []listedPackage {
	mainMod := &listedModule{Path: "ex.test/zaslon", Main: true}
	a, b := mod("ex.test/a", "v1.0.0"), mod("ex.test/b", "v2.0.0")
	return []listedPackage{
		{ImportPath: "fmt", Standard: true},
		{ImportPath: "ex.test/b/sub", Module: b},
		{ImportPath: "ex.test/a", Module: a, Imports: []string{"fmt", "ex.test/b/sub", "ex.test/a/same"}},
		{ImportPath: "ex.test/a/same", Module: a},
		{ImportPath: "ex.test/zaslon/internal/shell", Module: mainMod, Imports: []string{"ex.test/a", "fmt", "ex.test/zaslon"}},
		{ImportPath: "ex.test/zaslon", Module: mainMod, Imports: []string{"ex.test/a"}},
		{ImportPath: "command-line-arguments"},
	}
}

func testConfig() *config {
	return &config{targets: []string{"./cmd/x"}, platforms: []platform{{"linux", "amd64"}, {"windows", "amd64"}}}
}

func TestInventoryUnionAndUsage(t *testing.T) {
	win := append(basePackages(), listedPackage{ImportPath: "ex.test/c", Module: mod("ex.test/c", "v3.0.0")})
	l := &fakeLister{byPlatform: map[string][]listedPackage{"linux": basePackages(), "windows": win}}
	got, err := inventory(context.Background(), l, testConfig())
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(got))
	for _, m := range got {
		names = append(names, m.path+" "+m.version+" "+strings.Join(m.usedBy, "+"))
	}
	want := []string{
		"ex.test/a v1.0.0 .+internal/shell",
		"ex.test/b v2.0.0 via ex.test/a",
		"ex.test/c v3.0.0 ",
	}
	if !reflect.DeepEqual(names, want) {
		t.Fatalf("got %q, want %q", names, want)
	}
	if l.calls != 2 {
		t.Fatalf("calls = %d", l.calls)
	}
}

func TestInventoryListError(t *testing.T) {
	l := &fakeLister{err: errors.New("boom")}
	if _, err := inventory(context.Background(), l, testConfig()); err == nil {
		t.Fatal("expected an error")
	}
}

func TestDecodePackages(t *testing.T) {
	in := `{"ImportPath":"a","Standard":true}
{"ImportPath":"b","Module":{"Path":"m","Version":"v1.0.0","Dir":"/d","Main":false}}`
	got, err := decodePackages(strings.NewReader(in))
	if err != nil || len(got) != 2 || got[1].Module.Path != "m" {
		t.Fatalf("got %+v, %v", got, err)
	}
	if _, err := decodePackages(strings.NewReader("{")); err == nil {
		t.Fatal("expected a decode error")
	}
}

func TestGoListerReportsFailure(t *testing.T) {
	g := goLister{dir: t.TempDir()}
	_, err := g.list(context.Background(), "./does/not/exist", platform{"linux", "amd64"})
	if err == nil {
		t.Fatal("expected go list to fail outside a module")
	}
}
