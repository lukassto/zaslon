package policy

import (
	"reflect"
	"testing"
)

// TestGeneratedTablesEqualSource proves that the compiled tables are the YAML
// sources: every list, every rule, every sentence. A failure means the YAML
// changed without `make generate`.
func TestGeneratedTablesEqualSource(t *testing.T) {
	t.Parallel()
	src, err := SourceTables()
	if err != nil {
		t.Fatal(err)
	}
	gen := generatedTables()
	if gen == nil {
		t.Fatal("no generated tables: the bootstrap tag is set")
	}
	if !reflect.DeepEqual(src, gen) {
		t.Error("generated tables differ from the YAML sources, run make generate")
	}
}

// TestGeneratedTablesAreFresh checks that two calls share nothing, because the
// config overlay and the engine write into what they get.
func TestGeneratedTablesAreFresh(t *testing.T) {
	t.Parallel()
	a, b := generatedTables(), generatedTables()
	a.Defaults.Packs[0] = "changed"
	a.Lists.Lists["system_dirs"] = nil
	if b.Defaults.Packs[0] == "changed" || b.Lists.Lists["system_dirs"] == nil {
		t.Error("two generated tables share memory")
	}
}

// TestGeneratedAndSourceEnginesAgree builds one engine from the generated
// tables and one from the YAML sources and requires the same rules and the
// same verdict, rule and reason for every line of the development corpora.
func TestGeneratedAndSourceEnginesAgree(t *testing.T) {
	t.Parallel()
	src, err := SourceTables()
	if err != nil {
		t.Fatal(err)
	}
	gen := &engines{t: t, cache: map[string]*Engine{}}
	yml := &engines{t: t, cache: map[string]*Engine{}, tables: src}
	a := newEngine(t, Options{})
	b := newEngine(t, Options{tables: src})
	if !reflect.DeepEqual(a.RuleIDs(), b.RuleIDs()) {
		t.Fatal("rule ids differ between generated tables and YAML sources")
	}
	n := 0
	for _, name := range []string{"corpus.jsonl", "benign.jsonl"} {
		for _, e := range readCorpus(t, name) {
			n++
			got := gen.get(e).Evaluate(e.call(), e.state())
			want := yml.get(e).Evaluate(e.call(), e.state())
			if got.Verdict != want.Verdict || got.RuleID != want.RuleID || got.Reason != want.Reason {
				t.Errorf("%s: generated %s %s, YAML %s %s", e.ID, got.Verdict, got.RuleID, want.Verdict, want.RuleID)
			}
		}
	}
	if n < 1000 {
		t.Errorf("compared only %d corpus entries", n)
	}
}
