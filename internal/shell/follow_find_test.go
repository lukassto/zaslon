package shell

import (
	"strings"
	"testing"
)

func TestFindNameTestsReachTheCommandsThatReadTheFiles(t *testing.T) {
	tests := []struct {
		name, src string
		want      string // name and arguments of the last command
	}{
		{"exec gets the files", "find ~ -name id_rsa -exec cat {} +", "cat ~/**/id_rsa"},
		{"each name test and each start", "find /a /b/ -name 'x*' -o -iname 'key.pem' -exec cat {} \\;", "cat /a/**/x* /b/**/x* /a/**/key.pem /b/**/key.pem"},
		{"no start means the working directory", "find -name 'core' -exec gzip {} \\;", "gzip ./**/core"},
		{"a name that starts with a wildcard selects nothing", "find . -name '*.log' -exec gzip {} \\;", "gzip {}"},
		{"xargs in the next element", "find /home/u -name 'id_*' | xargs cat", "cat /home/u/**/id_*"},
		{"xargs with its own options", "find . -name 'tmp*' -print0 | xargs -0 -n 5 rm", "rm ./**/tmp*"},
		{"no name test leaves {} alone", "find . -type f -exec wc -l {} +", "wc -l {}"},
		{"a command that is not after find gets nothing", "ls | xargs cat", "cat"},
		{"a dynamic start leaves {} alone", "find $D -name x -exec cat {} +", "cat {}"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := analyze(tt.src)
			checkInvariants(t, tt.src, a)
			last := a.Commands[len(a.Commands)-1]
			if got := strings.TrimSpace(last.Name + " " + strings.Join(last.Args, " ")); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}
