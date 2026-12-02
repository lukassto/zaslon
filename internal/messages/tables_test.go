package messages

import (
	"reflect"
	"testing"
)

// TestGeneratedCatalogEqualsSource proves that the compiled catalog is en.yml.
// A failure means en.yml changed without `make generate`.
func TestGeneratedCatalogEqualsSource(t *testing.T) {
	src, err := SourceTemplates()
	if err != nil {
		t.Fatal(err)
	}
	gen := generatedTemplates()
	if gen == nil {
		t.Fatal("no generated catalog: the bootstrap tag is set")
	}
	if !reflect.DeepEqual(src, gen) {
		t.Error("generated catalog differs from en.yml, run make generate")
	}
}
