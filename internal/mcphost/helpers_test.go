package mcphost

import (
	"strings"
	"testing"
)

const testProject = "/work/proj"

var testKey = []byte(strings.Repeat("k", 32))

func testLimits(tb testing.TB) Limits {
	tb.Helper()
	lim, err := DefaultLimits()
	if err != nil {
		tb.Fatal(err)
	}
	return lim
}

func mustParse(tb testing.TB, kind FileKind, text, project string) []Definition {
	tb.Helper()
	defs, err := Parse(kind, []byte(text), project, testLimits(tb))
	if err != nil {
		tb.Fatalf("Parse: %v", err)
	}
	return defs
}

func digestOf(tb testing.TB, d Definition) string {
	tb.Helper()
	e, err := Identify(d, testKey, testLimits(tb))
	if err != nil {
		tb.Fatal(err)
	}
	return e.Digest
}
