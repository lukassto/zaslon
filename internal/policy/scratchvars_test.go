package policy

import "testing"

func TestScratchNames(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, src string
		index     int
		want      int
	}{
		{"after a plain mktemp", "tmp=$(mktemp -d)\nrm -rf \"$tmp\"", 1, 1},
		{"prefix form", "tmp=$(mktemp -d -t build)\nrm -rf $tmp", 1, 1},
		{"before the assignment", "rm -rf $tmp\ntmp=$(mktemp -d)", 0, 0},
		{"template names a directory", "tmp=$(mktemp -d /srv/x.XXXX)\nrm -rf $tmp", 1, 0},
		{"template without prefix flag", "tmp=$(mktemp -d x.XXXX)\nrm -rf $tmp", 1, 0},
		{"explicit directory", "tmp=$(mktemp -d -p /srv)\nrm -rf $tmp", 1, 0},
		{"long directory flag", "tmp=$(mktemp -d --tmpdir=/srv)\nrm -rf $tmp", 1, 0},
		{"other command", "tmp=$(readlink x)\nrm -rf $tmp", 1, 0},
		{"assigned twice", "tmp=$(mktemp -d)\ntmp=/\nrm -rf $tmp", 2, 0},
	}
	e := newEngine(t, Options{})
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			an := e.shell.Analyze(tc.src)
			idx := tc.index
			for i := range an.Commands {
				if an.Commands[i].Name == "rm" {
					idx = i
				}
			}
			if got := scratchNames(&an, idx); len(got) != tc.want {
				t.Errorf("scratchNames = %v, want %d names", got, tc.want)
			}
		})
	}
}

func TestScratchVarOperand(t *testing.T) {
	t.Parallel()
	env := &pathEnv{scratchVars: []string{"tmp"}}
	for val, want := range map[string]bool{
		"$tmp": true, `"$tmp"`: true, "${tmp}": true, `"${tmp}"`: true,
		`"$tmp"/*`: false, "$tmp/x": false, "$other": false, "tmp": false,
	} {
		if got := env.isScratchVar(val); got != want {
			t.Errorf("isScratchVar(%q) = %v, want %v", val, got, want)
		}
	}
}
