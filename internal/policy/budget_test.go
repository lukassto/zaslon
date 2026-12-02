package policy

import (
	"testing"
)

// nsPerOp is the best of a few runs of f, which keeps a noisy machine from
// failing a ratio test.
func nsPerOp(f func(b *testing.B)) float64 {
	best := 0.0
	for range 3 {
		r := testing.Benchmark(f)
		if v := float64(r.NsPerOp()); best == 0 || v < best {
			best = v
		}
	}
	return best
}

// TestStartBudgetIsARatio keeps the gain of the generated tables: building an
// engine from them must cost clearly less than building it from the YAML
// sources. A ratio holds on slow and fast machines alike, an absolute time does not.
func TestStartBudgetIsARatio(t *testing.T) {
	if testing.Short() {
		t.Skip("benchmark")
	}
	decode := nsPerOp(func(b *testing.B) {
		b.Helper()
		for range b.N {
			if _, err := SourceTables(); err != nil {
				b.Fatal(err)
			}
		}
	})
	compiled := nsPerOp(func(b *testing.B) {
		b.Helper()
		for range b.N {
			if _, err := builtinTables(); err != nil {
				b.Fatal(err)
			}
		}
	})
	if ratio := compiled / decode; ratio > 0.25 {
		t.Errorf("compiled tables cost %.0f%% of decoding the YAML, budget is 25%%", 100*ratio)
	}
}

// TestQuickRejectBudgetIsARatio keeps the quick reject far cheaper than the analysis it saves.
func TestQuickRejectBudgetIsARatio(t *testing.T) {
	if raceEnabled || testing.Short() {
		t.Skip("benchmark")
	}
	e := newEngine(t, Options{})
	const cmd = "pwd && date; sleep 1"
	scan := nsPerOp(func(b *testing.B) {
		b.Helper()
		for range b.N {
			e.quick.skip(cmd)
		}
	})
	analyse := nsPerOp(func(b *testing.B) {
		b.Helper()
		for range b.N {
			e.shell.Analyze(cmd)
		}
	})
	if ratio := scan / analyse; ratio > 0.1 {
		t.Errorf("quick reject costs %.0f%% of the analysis, budget is 10%%", 100*ratio)
	}
}
