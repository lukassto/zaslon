package shell

import "testing"

func TestCaptures(t *testing.T) {
	tests := []struct {
		name, src string
		want      []Capture
	}{
		{"plain", "tmp=$(mktemp -d)\nrm -rf $tmp", []Capture{{Name: "tmp", Index: 0, Sole: true}}},
		{"quoted", `tmp="$(mktemp -d)"`, []Capture{{Name: "tmp", Index: 0, Sole: true}}},
		{"backticks", "tmp=`mktemp -d`", []Capture{{Name: "tmp", Index: 0, Sole: true}}},
		{"reassigned", "tmp=$(mktemp -d)\ntmp=/", []Capture{{Name: "tmp", Index: 0, Sole: false}}},
		{"loop variable", "tmp=$(mktemp -d)\nfor tmp in a b; do :; done", []Capture{{Name: "tmp", Index: 0, Sole: false}}},
		{"read", "tmp=$(mktemp -d)\nread tmp", []Capture{{Name: "tmp", Index: 0, Sole: false}}},
		{"unset", "tmp=$(mktemp -d)\nunset tmp", []Capture{{Name: "tmp", Index: 0, Sole: false}}},
		{"eval may write anything", "tmp=$(mktemp -d)\neval \"$x\"", []Capture{{Name: "tmp", Index: 0, Sole: false}}},
		{"nameref", "tmp=$(mktemp -d)\ndeclare -n r=tmp; r=/", []Capture{{Name: "tmp", Index: 0, Sole: false}}},
		{"word around the substitution", "tmp=/x/$(mktemp -d)", nil},
		{"two commands inside", "tmp=$(cd /; mktemp -d)", nil},
		{"append", "tmp+=$(mktemp -d)", nil},
		{"prefix assignment of one command", "tmp=$(mktemp -d) env", nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			an := analyze(tc.src)
			if len(an.Captures) != len(tc.want) {
				t.Fatalf("Captures = %+v, want %+v", an.Captures, tc.want)
			}
			for i, w := range tc.want {
				if an.Captures[i] != w {
					t.Errorf("Captures[%d] = %+v, want %+v", i, an.Captures[i], w)
				}
			}
		})
	}
}
