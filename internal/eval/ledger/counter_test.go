package ledger

import "testing"

func TestImportCounter(t *testing.T) {
	es, err := ImportCounter([]byte(`{"schema":1,"entries":[{"sha256":"a","commit":"c","runs":2}]}`))
	if err != nil || len(es) != 1 || es[0].Runs != 2 || es[0].Kind != KindImport || es[0].CorpusSHA != "a" {
		t.Fatalf("%+v %v", es, err)
	}
	if _, err := ImportCounter([]byte("{")); err == nil {
		t.Fatal("corrupt counter")
	}
}
