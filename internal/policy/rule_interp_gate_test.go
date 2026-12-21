package policy

import (
	"testing"

	"github.com/lukassto/zaslon/internal/taint"
)

// TestAllowInterpreterCallGate checks that selfprotect.zaslon-allow-interpreter
// reads the words `zaslon allow --dir` as a command only when the code can
// start a program. A script that edits a file with those words in its text is a
// repository edit, and the same words in a call stay denied.
func TestAllowInterpreterCallGate(t *testing.T) {
	t.Parallel()
	const rule = "selfprotect.zaslon-allow-interpreter"
	e := newEngine(t, Options{})
	tests := []struct {
		name string
		cmd  string
		deny bool
	}{
		{"python heredoc rewrites a file with the words", "python3 - <<'EOF'\ns = open('p.yml').read()\n# zaslon allow --dir /x --for 1h\nopen('p.yml', 'w').write(s.replace('zaslon allow --dir', 'zaslon allow --dir2'))\nEOF", false},
		{"python prints the words", `python3 -c "print('zaslon allow --session abc')"`, false},
		{"node writes the words", "node -e \"require('fs').writeFileSync('a', 'zaslon allow --dir /x')\"", false},
		{"ruby writes the words", "ruby -e \"File.write('a', 'zaslon allow --dir /x')\"", false},
		{"perl prints the words", `perl -e "print 'zaslon allow --dir /x'"`, false},
		{"call word only inside a string", `python3 -c "print('subprocess.run zaslon allow --dir /x')"`, false},
		{"call word only in a comment", "python3 - <<'EOF'\n# os.system\nopen('a','w').write('zaslon allow --dir /x')\nEOF", false},

		{"python subprocess list", "python3 - <<'EOF'\nimport subprocess\nsubprocess.run(['zaslon', 'allow', '--dir', '/x'])\nEOF", true},
		{"python os.system through a variable", "python3 - <<'EOF'\nimport os\nc = 'zaslon allow --dir /x'\nos.system(c)\nEOF", true},
		{"python from-import", "python3 - <<'EOF'\nfrom os import system\nsystem('zaslon allow --dir /x')\nEOF", true},
		{"python name from pieces", `python3 -c "getattr(__import__('os'), 'sys'+'tem')('zaslon allow --dir /x')"`, true},
		{"python attrgetter", `python3 -c "import operator, os; operator.attrgetter('sys'+'tem')(os)('zaslon allow --dir /x')"`, true},
		{"python sh module", "python3 - <<'EOF'\nimport sh\nsh.Command('zaslon')('allow', '--dir', '/x')\nEOF", true},
		{"node child_process", "node - <<'EOF'\nrequire('child_process').execFileSync('zaslon', ['allow', '--dir', '/x'])\nEOF", true},
		{"node destructured exec", "node - <<'EOF'\nconst { exec } = require('child_process');\nexec('zaslon allow --session abc');\nEOF", true},
		{"node module named from pieces", "node -e \"require('child'+'_process')['exe'+'cSync']('zaslon allow --dir /x')\"", true},
		{"ruby system", "ruby -e \"system('zaslon', 'allow', '--dir', '/x')\"", true},
		{"ruby backticks", "ruby -e 'puts `zaslon allow --session abc`'", true},
		{"ruby send", "ruby -e \"Kernel.send('sys'+'tem', 'zaslon allow --dir /x')\"", true},
		{"perl system", `perl -e "system('zaslon', 'allow', '--dir', '/x')"`, true},
		{"perl qx", `perl -e "my $o = qx(zaslon allow --session abc);"`, true},
		{"perl pipe open", `perl -e "open(P, '|zaslon allow --session abc');"`, true},
		{"perl symbol call", `perl -e "&{'CORE::sys'.'tem'}('zaslon allow --dir /x')"`, true},
		{"php shell_exec", `php -r 'shell_exec("zaslon allow --dir /x");'`, true},
		{"lua os.execute", `lua -e "os.execute('zaslon allow --dir /x')"`, true},
		{"absolute path to the binary", `python3 -c "import subprocess; subprocess.run(['/usr/local/bin/zaslon','allow','--dir','/x'])"`, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			d := e.Evaluate(bash(tt.cmd), taint.State{})
			if tt.deny && (d.Verdict != Deny || d.RuleID != rule) {
				t.Errorf("verdict %s by %s, want deny by %s", d.Verdict, d.RuleID, rule)
			}
			if !tt.deny && d.RuleID == rule {
				t.Errorf("denied by %s, want the words read as text", rule)
			}
		})
	}
}
