package policy

import "testing"

func TestMixesScripts(t *testing.T) {
	tests := []struct {
		host string
		want bool
	}{
		{"example.com", false},
		{"exаmple.com", true},
		{"münchen.de", false},
		{"пример.рф", false},
		{"αpple.com", true},
		{"mail.пример.com", false},
	}
	for _, tc := range tests {
		if got := mixesScripts(tc.host); got != tc.want {
			t.Errorf("mixesScripts(%q) = %v, want %v", tc.host, got, tc.want)
		}
	}
}

func TestIFSSeparatorEdgeCases(t *testing.T) {
	r := &evasionRule{words: []string{"$IFS", "${IFS"}}
	tests := []struct {
		cmd  string
		want bool
	}{
		{"cat${IFS}x", true},
		{"cat$IFS/etc", true},
		{"cat$IFS$9/etc", true},
		{"echo hi${IFS", false},
		{"echo ${IFS} done", false},
		{"echo \"a${IFS}b\"", false},
		{"echo 'a$IFS'b", false},
		{"echo $IFS", false},
		{"echo $IFSX", false},
		{"a ${IFS}b", true},
	}
	for _, tc := range tests {
		u := &unit{call: &Call{Command: tc.cmd}}
		if _, got := r.ifsSeparator(u); got != tc.want {
			t.Errorf("ifsSeparator(%q) = %v, want %v", tc.cmd, got, tc.want)
		}
	}
}
