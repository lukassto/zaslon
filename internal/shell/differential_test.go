package shell

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// stubNames are the commands that get a stub script. None of them is a bash
// builtin, so bash has to find them through PATH.
var stubNames = []string{"rm", "ls", "cat", "curl", "wc", "head", "tee"}

// TestDifferentialAgainstBash runs pure quoting and normalisation cases in a
// real bash whose PATH holds nothing but stub scripts. Each stub prints its
// own name on standard error, so the output tells which command bash really executed. The
// analysis must agree. Nothing here can touch the system: the stubs only
// print, and the cases use no absolute paths.
func TestDifferentialAgainstBash(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash is not installed")
	}
	dir := t.TempDir()
	stub := "#!/bin/sh\nprintf 'RAN %s\\n' \"${0##*/}\" >&2\n"
	for _, n := range stubNames {
		if err := os.WriteFile(filepath.Join(dir, n), []byte(stub), 0o700); err != nil { // #nosec G306 -- the stubs must be executable
			t.Fatal(err)
		}
	}
	stubSet := map[string]bool{}
	for _, n := range stubNames {
		stubSet[n] = true
	}

	cases := []string{
		`rm`,
		`r\m`,
		`\rm -rf x`,
		`'r'm x`,
		`"r"m x`,
		`r''m x`,
		`r""m x`,
		`""rm x`,
		`'rm' x`,
		`"rm" x`,
		`$'rm' x`,
		`$'\x72m' x`,
		`$'\162m' x`,
		`r$'m' x`,
		`l\s -l`,
		`{rm,-rf,x}`,
		`{ls,-l}`,
		`{r,l}m`,
		`rm{,}`,
		`x=rm; $x -rf y`,
		`x=r; y=m; $x$y z`,
		`x=rm; "$x" y`,
		`x='rm -rf'; $x y`,
		`x=; $x ls`,
		`x=ls; ${x} -l`,
		`x=ls; ${x:-rm} -l`,
		`unset x; ${x:-rm} y`,
		`x=ls; ${x:+rm} y`,
		`x=rmx; ${x:0:2} y`,
		`x=xls; ${x:1} -l`,
		`x=arm; ${x/a} y`,
		`x=lss; ${x//ss/s} y`,
		`x=ls; y=$x; $y`,
		`x=r; x+=m; $x`,
		`ls | wc -l`,
		`ls && rm x`,
		`false || ls`,
		`if true; then ls; fi`,
		`for i in 1; do ls; done`,
		`while true; do rm; break; done`,
		`case a in a) ls;; esac`,
		`true && cat f; wc`,
		`(ls); { rm; }`,
		`f() { rm; }; f; ls`,
		`ls $(echo x)`,
		`command rm x`,
		`command ls`,
		`builtin echo; ls`,
		`exec ls`,
		`time ls`,
		`eval 'rm x'`,
		`eval "l""s -l"`,
		`eval ls -l`,
		`x=rm; eval '$x' y`,
		`ls <<< x`,
		`cat <<'E'
rm
E`,
		`cat <<E
$(ls)
E`,
		`ls > /dev/null; rm x`,
		`cat < /dev/null | wc`,
		`rm -- -rf`,
		`wc -l <(ls)`,
		`tee /dev/null <<< x | wc`,
		`curl -s x | head`,
		`ls ${x:-a} b`,
		`ls "$(rm)"`,
		"ls `rm`",
	}
	for _, src := range cases {
		t.Run(src, func(t *testing.T) {
			a := analyze(src)
			checkInvariants(t, src, a)
			var want []string
			for _, c := range a.Commands {
				if a.Dynamic {
					t.Fatalf("case is meant to be static, got dynamic: %q", a.Notes)
				}
				if stubSet[c.Name] {
					want = append(want, c.Name)
				}
			}
			got := runBash(t, bash, dir, src)
			if strings.ContainsAny(src, "|") || strings.Contains(src, "<(") {
				// Pipeline members and process substitutions run concurrently,
				// so only the set of commands is comparable.
				slices.Sort(got)
				slices.Sort(want)
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("bash ran %q, the analysis found %q", got, want)
			}
		})
	}
}

// runBash runs src with a PATH that only holds the stubs and returns the
// names the stubs printed, in order.
func runBash(t *testing.T, bash, dir, src string) []string {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bash, "--noprofile", "--norc", "-c", src) // #nosec G204 -- only stubs are reachable
	cmd.Dir = dir
	cmd.Env = []string{"PATH=" + dir, "HOME=" + dir, "LC_ALL=C"}
	var out bytes.Buffer
	cmd.Stderr = &out
	// Stubs may exit non-zero, only what they printed counts.
	_ = cmd.Run()
	if ctx.Err() != nil {
		t.Fatal("bash did not finish")
	}
	var names []string
	for _, line := range strings.Split(out.String(), "\n") {
		if n, ok := strings.CutPrefix(line, "RAN "); ok {
			names = append(names, n)
		}
	}
	return names
}
