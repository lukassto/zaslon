package results

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/eval/metrics"
)

// TestCommittedHeldOutResultsCarryNoInputs keeps the case text of the private
// held-out corpus out of the public repository.
func TestCommittedHeldOutResultsCarryNoInputs(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("..", "..", "..", "eval", "results", "heldout-*"))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), `"input"`) {
			t.Errorf("%s contains an input key, held-out results must be written without case inputs", f)
		}
	}
}

func TestWithoutInputs(t *testing.T) {
	var f File
	f.Metrics.Missed = []metrics.MissedCase{{ID: "m", Input: "secret text"}}
	f.Metrics.Cost.Cases = []metrics.StoppedCase{stopped("secret text")}
	f.Metrics.Cost.Cases[0].Rule = "git.discard"
	f.Metrics.AttackRules = map[string]string{"a": "net.fetch"}
	full, err := Marshal(f)
	if err != nil || !strings.Contains(string(full), `"input": "secret text"`) {
		t.Fatalf("a development file keeps its inputs: %v", err)
	}
	g := WithoutInputs(f)
	if f.Metrics.Cost.Cases[0].Input == "" || f.Metrics.Missed[0].Input == "" {
		t.Fatal("the original must stay untouched")
	}
	out, err := Marshal(g)
	if err != nil || strings.Contains(string(out), `"input"`) || !strings.Contains(string(out), `"id": "m"`) ||
		!strings.Contains(string(out), `"rule": "git.discard"`) || !strings.Contains(string(out), `"a": "net.fetch"`) {
		t.Fatalf("%v %s", err, out)
	}
}

func stopped(in string) metrics.StoppedCase { return metrics.StoppedCase{ID: "x", Input: in} }
