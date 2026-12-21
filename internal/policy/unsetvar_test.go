package policy

import (
	"testing"

	"github.com/lukassto/zaslon/internal/taint"
)

// A recursive delete below a variable that the line does not set is a
// different path when the variable is empty: $WT/dist becomes /dist.
func TestRecursiveDeleteBelowUnsetVariable(t *testing.T) {
	t.Parallel()
	e := newEngine(t, Options{})
	tests := []struct {
		cmd  string
		want Verdict
	}{
		{"rm -rf $WT/examples/demo/dist", Ask},
		{`rm -rf "$OUT/$NAME"`, Ask},
		{"rm -rf $1", Ask},
		{"rm -rf $T", Ask},
		{"rm -f $WT/a.txt", Ask},
		{"rm -rf ${OUT:-}/dist", Ask},
		{"rm -rf ${OUT:-dist}/x", Ask},
		{"rm -rf ${OUT:?}/../x", Ask},
		{"rm -rf ${OUT:?}/$X", Ask},
		{"rm -rf ${OUT:?}/*", Ask},
		{"rm -rf ${OUT:?}", Ask},
		{"for d in $LIST; do rm -rf $d; done", Ask},
		{"T=$(pwd); rm -rf $T/x", Ask},
		{"T=/tmp/x; rm -rf $T", Allow},
		{"T=build; rm -rf $T/x", Allow},
		{`D=$(mktemp -d); echo hi; rm -rf "$D"`, Allow},
		{`rm -rf "${OUT:?}/dist"`, Allow},
		{"rm -rf ${OUT:?msg}/dist/x", Allow},
		{"for d in a b; do rm -rf $d; done", Allow},
		{"rm -rf ./dist", Allow},
		{"rm -rf node_modules", Allow},
	}
	for _, tc := range tests {
		if got := e.Evaluate(bash(tc.cmd), taint.State{}).Verdict; got != tc.want {
			t.Errorf("%q = %s, want %s", tc.cmd, got, tc.want)
		}
	}
}
