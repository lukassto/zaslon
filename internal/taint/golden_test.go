package taint

import (
	"fmt"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"
)

// TestStateMatchesGolden pins the bytes of the state file and the classification
// results the hard coded implementation produced.
func TestStateMatchesGolden(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	s := newStore(t)
	s.deps.Clock = clockFunc(func() time.Time { return time.Date(2026, 1, 1, 2, 3, 4, 5, time.UTC) })
	_ = s.Mark("sess", Source{Kind: "web", Ref: "example.invalid", Tier: TierUntrusted})
	_ = s.Mark("sess", Source{Kind: "file", Ref: strings.Repeat("ä", 200), Tier: TierSemi})
	b, _ := os.ReadFile(s.path("sess"))
	var sb strings.Builder
	sb.WriteString(string(b) + "\n")
	for _, n := range []string{"WebFetch", "WebSearch", "mcp__x__y", "mcp_", "Bash", "Read", "webfetch", ""} {
		src, ok := ClassifyTool(n)
		fmt.Fprintf(&sb, "tool %q -> %+v %v\n", n, src, ok)
	}
	for _, c := range [][2]string{{"/p/a", "/p"}, {"/q/a", "/p"}, {"rel", "/p"}, {"/p/../q", "/p"}, {"/p", ""}, {"/p/..x/a", "/p"}} {
		src, ok := ClassifyRead(c[0], c[1])
		fmt.Fprintf(&sb, "read %v -> %+v %v\n", c, src, ok)
	}
	want, err := os.ReadFile("testdata/state.golden.txt")
	if err != nil {
		t.Fatal(err)
	}
	if sb.String() != string(want) {
		t.Errorf("output differs from golden:\n%s", sb.String())
	}
}
