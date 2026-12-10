package mcphost

import (
	"strings"
	"testing"
)

const testProject = "/work/proj"

var testKey = []byte(strings.Repeat("k", 32))

func testLimits(t testing.TB) Limits {
	t.Helper()
	lim, err := DefaultLimits()
	if err != nil {
		t.Fatal(err)
	}
	return lim
}

func mustParse(t testing.TB, kind FileKind, text, project string) []Definition {
	t.Helper()
	defs, err := Parse(kind, []byte(text), project, testLimits(t))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return defs
}

func digestOf(t testing.TB, d Definition) string {
	t.Helper()
	e, err := Identify(d, testKey, testLimits(t))
	if err != nil {
		t.Fatal(err)
	}
	return e.Digest
}
