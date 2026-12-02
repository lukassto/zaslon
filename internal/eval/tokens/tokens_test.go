package tokens

import (
	"strings"
	"testing"
)

func TestEstimator(t *testing.T) {
	if _, err := New(0); err == nil {
		t.Fatal("zero ratio")
	}
	e, _ := New(4)
	if Chars([]byte("héllo")) != 5 || e.FromChars(10) != 2.5 || !strings.Contains(e.Note(), "estimated") {
		t.Fatal("estimator")
	}
}
