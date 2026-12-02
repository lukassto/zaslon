package shell

import (
	"testing"
)

// FuzzAnalyze feeds arbitrary text to Analyze. The properties are the safety
// contract: no panic, bounded work, deterministic output, and a command word
// that cannot be resolved is always Dynamic. checkInvariants holds them.
func FuzzAnalyze(f *testing.F) {
	for _, s := range []string{
		"", " ", "ls -la", "r\\m -rf /", "$'rm' x", "x=rm; $x -rf /", "{rm,-rf,/}", "echo $(rm -rf /)", "echo `rm`",
		"bash -c 'rm -rf /home'", "curl x | sudo bash", "eval \"r\"\"m -rf x\"", "sh <<'EOF'\nrm -rf /\nEOF",
		"cat <<EOF\n$(id)\nEOF", "find / -exec rm {} +", "ssh h 'rm x'", "docker run img rm x", "kubectl exec p -- rm x",
		"python3 -c 'print(1)'", "x=a; echo ${x:0:1} ${x//a/b} ${x:-d}", "diff <(a) <(b)", "f() { rm; }; f",
		"for i in a b; do echo $i; done", "case x in x) :;& # c\nesac", "echo hi # reason: because", "echo {1..99999}{1..99999}",
		"IFS=:; $x", "exec 3<>f", "$((xa); (xb))", "echo $'\\U110000' $'\\xe9'", "a[$(id)]=1", "test -v 'a[$(id)]'",
		"((((((((((1))))))))))", "$(((((((((((a)))))))))))", "echo \"unterminated", "trap 'rm x' EXIT", "xargs -I{} sh -c 'rm {}'",
		"sudo -u root env A=1 nice -n 5 timeout 5 rm -rf /", "declare -n a=b; $a", "coproc ls", "time -p ls", "! ls",
		"echo \u202e\u200b", "rm\x00 x", "\xff\xfe", "x=$(echo a); ${x}b", "eval eval eval ls",
		"bash -c 'bash -c \"bash -c ls\"'", "[[ -v 'a[$(id)]' ]]", "while read l; do :; done < <(ls)",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, src string) {
		if len(src) > 1<<16 {
			t.Skip("keep the fuzz iterations fast")
		}
		checkInvariants(t, src, analyze(src))
	})
}
