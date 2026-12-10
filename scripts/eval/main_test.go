package main

import "testing"

func TestParseDefects(t *testing.T) {
	got, err := parseDefects("parse=2,schema=1")
	if err != nil || got["parse"] != 2 || got["schema"] != 1 {
		t.Fatalf("%v %v", got, err)
	}
	if got, err := parseDefects(""); err != nil || got != nil {
		t.Fatal("empty is no defects")
	}
	for _, bad := range []string{"parse", "parse=x", "=1", "parse=-1"} {
		if _, err := parseDefects(bad); err == nil {
			t.Errorf("%q must fail", bad)
		}
	}
}
