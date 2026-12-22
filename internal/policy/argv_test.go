package policy

import "testing"

func parse(t *testing.T, line string, st argvStyle) *parsedArgv {
	t.Helper()
	an := testShell(t).Analyze(line)
	return parseArgv(&an.Commands[0], st)
}

func TestParseArgv(t *testing.T) {
	t.Parallel()
	st := argvStyle{valueFlags: toSet([]string{"-d", "--data", "-C"})}
	av := parse(t, "curl -sS -d@file --data x -C /tmp -rf url -- -notflag", st)
	for _, f := range []string{"-s", "-S", "-d", "--data", "-C", "-r", "-f", "--"} {
		if _, ok := av.flags[f]; !ok {
			t.Errorf("flag %s missing in %v", f, av.flags)
		}
	}
	if av.flags["-d"] != "@file" || av.flags["--data"] != "x" || av.flags["-C"] != "/tmp" {
		t.Errorf("flag values wrong: %v", av.flags)
	}
	pos := make([]string, 0, len(av.pos))
	for _, p := range av.pos {
		pos = append(pos, p.val)
	}
	if len(pos) != 2 || pos[0] != "url" || pos[1] != "-notflag" {
		t.Errorf("positionals = %v", pos)
	}
}

func TestParseArgvSingleDashLongAndStdin(t *testing.T) {
	t.Parallel()
	av := parse(t, "terraform apply -auto-approve -var=x=1", argvStyle{singleDashLong: true})
	if _, ok := av.flags["-auto-approve"]; !ok || av.flags["-var"] != "x=1" {
		t.Errorf("flags = %v", av.flags)
	}
	if _, ok := av.flags["-a"]; ok {
		t.Error("single dash long flag was split into letters")
	}
	x := parse(t, "xargs rm -f", argvStyle{})
	if last := x.pos[len(x.pos)-1]; !last.dynamic || last.val != stdinOperand {
		t.Errorf("xargs should add a dynamic stdin operand, got %+v", x.pos)
	}
	if got := x.operandsAfter(99); got != nil {
		t.Errorf("operandsAfter past the end = %v", got)
	}
}

func TestParseArgvLongValueFlag(t *testing.T) {
	t.Parallel()
	av := parse(t, "gh api --method DELETE --jq .x /repos", argvStyle{valueFlags: toSet([]string{"--method"})})
	if av.flags["--method"] != "DELETE" {
		t.Errorf("flags = %v", av.flags)
	}
}
