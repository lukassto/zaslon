package shell

import (
	"fmt"
	"strings"
	"testing"
)

// script50 is a 50 line script that mixes plain commands, pipelines,
// substitutions, a function, a loop and a wrapper.
func script50() string {
	var sb strings.Builder
	sb.WriteString("set -e\nVERSION=1.2.3\nf() { echo \"$1\"; }\n")
	for i := range 46 {
		switch i % 4 {
		case 0:
			fmt.Fprintf(&sb, "git -C repo%d status --short | grep -v '^??' | wc -l\n", i)
		case 1:
			fmt.Fprintf(&sb, "sudo -u build make -j4 TARGET=t%d && echo \"done $(date)\"\n", i)
		case 2:
			fmt.Fprintf(&sb, "for f in a%d b c; do cp \"$f\" /tmp/out/$VERSION/; done\n", i)
		default:
			fmt.Fprintf(&sb, "bash -c 'rm -rf build%d && mkdir build%d' # step %d\n", i, i, i)
		}
	}
	sb.WriteString("f done\n")
	return sb.String()
}

func BenchmarkAnalyze(b *testing.B) {
	for _, bc := range []struct{ name, src string }{
		{"one-line", "sudo -u root env FOO=1 rm -rf ./build && echo \"$(date)\" | tee out.log # reason: clean build"},
		{"50-lines", script50()},
	} {
		b.Run(bc.name, func(b *testing.B) {
			az := sharedAnalyzer()
			b.ReportAllocs()
			b.SetBytes(int64(len(bc.src)))
			for range b.N {
				az.Analyze(bc.src)
			}
		})
	}
}

// BenchmarkNew measures loading and validating the embedded data. The hook
// starts a fresh process per call, so this is paid once per call.
func BenchmarkNew(b *testing.B) {
	b.ReportAllocs()
	for range b.N {
		if _, err := New(Options{}); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkAnalyzeCold measures the package-level Analyze, which builds an
// Analyzer for every call: what a fresh hook process pays for one command.
func BenchmarkAnalyzeCold(b *testing.B) {
	b.ReportAllocs()
	for range b.N {
		Analyze("sudo -u root env FOO=1 rm -rf ./build && echo \"$(date)\" | tee out.log # reason: clean build")
	}
}

func TestScript50IsPlausible(t *testing.T) {
	src := script50()
	if n := strings.Count(src, "\n"); n < 49 || n > 51 {
		t.Fatalf("the benchmark script has %d lines", n)
	}
	a := analyze(src)
	checkInvariants(t, src, a)
	if a.Unparseable || len(a.Commands) < 100 {
		t.Fatalf("the benchmark script must analyse cleanly, got %d commands, notes %q", len(a.Commands), a.Notes)
	}
}
