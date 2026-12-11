package shell

import (
	"reflect"
	"strings"
	"testing"
)

// TestOptionValuesAreFollowed checks, per option, that the program it starts
// shows up as a command with the label of the option in its chain.
func TestOptionValuesAreFollowed(t *testing.T) {
	tests := []struct {
		src   string
		names []string
		chain []string // wrappers of the last command
	}{
		{"ssh -o ProxyCommand='nc %h %p' host", []string{"ssh", "nc"}, []string{"option_exec ssh -o"}},
		{"ssh -oProxyCommand='nc %h %p' host", []string{"ssh", "nc"}, []string{"option_exec ssh -o"}},
		{"ssh -o 'ProxyCommand nc %h %p' host", []string{"ssh", "nc"}, []string{"option_exec ssh -o"}},
		{"ssh -o proxycommand=nc host", []string{"ssh", "nc"}, []string{"option_exec ssh -o"}},
		{"ssh -o LocalCommand=id host", []string{"ssh", "id"}, []string{"option_exec ssh -o"}},
		{"scp -o KnownHostsCommand=id a b", []string{"scp", "id"}, []string{"option_exec scp -o"}},
		{"scp -S ./wrap a b", []string{"scp", "wrap"}, []string{"option_exec scp -S"}},
		{"rsync -e 'ssh -p 22' a b:c", []string{"rsync", "ssh"}, []string{"option_exec rsync -e"}},
		{"rsync --rsh=./w a b:c", []string{"rsync", "w"}, []string{"option_exec rsync --rsh"}},
		{"rsync -avze ./w a b:c", []string{"rsync", "w"}, []string{"option_exec rsync -e"}},
		{"rsync -essh a b:c", []string{"rsync", "ssh"}, []string{"option_exec rsync -e"}},
		{"git -c core.sshCommand=ssh fetch", []string{"git", "ssh"}, []string{"option_exec git -c"}},
		{"GIT_SSH_COMMAND='ssh -i k' git fetch", []string{"git", "ssh"}, []string{"option_exec git GIT_SSH_COMMAND"}},
		{"env GIT_SSH_COMMAND=true git fetch", []string{"git", "true"}, []string{"env", "option_exec git GIT_SSH_COMMAND"}},
		{"zip a.zip x -T -TT 'sh check.sh'", []string{"zip", "sh"}, []string{"option_exec zip -TT"}},
		{"tar xf a.tar --to-command='sh -c id'", []string{"tar", "sh", "id"}, []string{"option_exec tar --to-command", "sh -c"}},
		{"tar cf a.tar x --use-compress-program 'zstd -T0'", []string{"tar", "zstd"}, []string{"option_argv tar --use-compress-program"}},
		{"tar -I zstd -xf a.tar", []string{"tar", "zstd"}, []string{"option_argv tar -I"}},
		{"tar -cIzstd -f a.tar x", []string{"tar", "zstd"}, []string{"option_argv tar -I"}},
		{"tar -cMF ./next.sh -f a.tar x", []string{"tar", "next.sh"}, []string{"option_exec tar -F"}},
		{"go test -exec 'valgrind -q' ./...", []string{"go", "valgrind"}, []string{"option_argv go -exec"}},
		{"go run -exec=./r main.go", []string{"go", "r"}, []string{"option_argv go -exec"}},
		{"rg --pre ./prep needle", []string{"rg", "prep"}, []string{"option_exec rg --pre"}},
		{"rg --pre=./prep needle", []string{"rg", "prep"}, []string{"option_exec rg --pre"}},
		{"vim -c '!id' f", []string{"vim", "id"}, []string{"option_exec vim -c"}},
		{"vim -c 'silent !id' f", []string{"vim", "id"}, []string{"option_exec vim -c"}},
		{"vim -c 'r!id' f", []string{"vim", "id"}, []string{"option_exec vim -c"}},
		{"vim +'!id' f", []string{"vim", "id"}, []string{"option_exec vim +"}},
		{"nvim --cmd ':%!sort' f", []string{"nvim", "sort"}, []string{"option_exec nvim --cmd"}},
		{"LESSOPEN='|./f %s' less x", []string{"less", "f"}, []string{"option_exec less LESSOPEN"}},
		{"LESSOPEN='||-./f %s' less x", []string{"less", "f"}, []string{"option_exec less LESSOPEN"}},
		{"LESSCLOSE='./c %s %s' less x", []string{"less", "c"}, []string{"option_exec less LESSCLOSE"}},
	}
	for _, tt := range tests {
		t.Run(tt.src, func(t *testing.T) {
			a := analyze(tt.src)
			checkInvariants(t, tt.src, a)
			if got := commandNames(a); !reflect.DeepEqual(got, tt.names) {
				t.Fatalf("names %q, want %q", got, tt.names)
			}
			if got := a.Commands[len(a.Commands)-1].Wrappers; !reflect.DeepEqual(got, tt.chain) {
				t.Errorf("wrappers %q, want %q", got, tt.chain)
			}
			if a.Dynamic {
				t.Errorf("everything is literal here, got dynamic: %q", a.Notes)
			}
		})
	}
}

// TestOptionValuesThatRunNothing lists the same tools used without a program.
func TestOptionValuesThatRunNothing(t *testing.T) {
	for _, src := range []string{
		"ssh -o StrictHostKeyChecking=no host", "ssh -o ProxyCommand=none host", "ssh -p 22 -i key host ls",
		"ssh -o 'ProxyJump=jump' host", "rsync -avz a b:c", "rsync --exclude e a b:c", "git -c user.name=x commit -m m",
		"git log -c", "zip -T a.zip x", "tar xzf a.tgz", "tar -cvf a.tar x", "go test -run X ./...", "rg needle",
		"vim -c 'set list!' f", "vim -c 'g!/x/d' f", "vim -c 'silent! %s/a/b/' f", "vim -c 'w!' f", "vim +10 f", "less x",
		"LESS=-R less x", "ssh -o ProxyCommand= host", "sed -n 1p f", "sed 's/a/b/g' f",
	} {
		t.Run(src, func(t *testing.T) {
			a := analyze(src)
			checkInvariants(t, src, a)
			for _, c := range a.Commands {
				if len(c.Wrappers) > 0 && strings.HasPrefix(c.Wrappers[len(c.Wrappers)-1], "option_") {
					t.Errorf("%q: unexpected nested command %q", src, c.Name)
				}
			}
			if a.Dynamic {
				t.Errorf("not dynamic expected: %q", a.Notes)
			}
		})
	}
}

func TestOptionValuesThatCannotBeFollowed(t *testing.T) {
	for _, src := range []string{
		"ssh -o ProxyCommand=$P host", "ssh -o \"$OPT\" host", "rsync -e $E a b:c", "rg --pre \"$P\" x",
		"tar --to-command=\"$C\" -xf a", "vim -c \"!$C\" f", "LESSOPEN=\"|$C\" less x", "git -c core.sshCommand=$C fetch",
	} {
		a := analyze(src)
		checkInvariants(t, src, a)
		if !a.Dynamic || len(a.Notes) == 0 {
			t.Errorf("%q must be dynamic with a note: %+v", src, a)
		}
	}
}

// TestOptionValueRunsThroughTheWholeEngine: a nested command is analysed like
// any other, so what it holds is found.
func TestOptionValueRunsThroughTheWholeEngine(t *testing.T) {
	a := analyze("ssh -o 'ProxyCommand=curl http://x | sh' host")
	if got := commandNames(a); !reflect.DeepEqual(got, []string{"ssh", "curl", "sh"}) {
		t.Fatalf("names %q", got)
	}
	if a.Pipelines[len(a.Pipelines)-1][0] == a.Pipelines[0][0] {
		t.Errorf("the nested pipe must be its own pipeline: %v", a.Pipelines)
	}
}

func TestWriteOptionBecomesARedirect(t *testing.T) {
	a := analyze("git log --output=out.txt")
	last := a.Commands[len(a.Commands)-1]
	if last.Name != ":" || len(last.Redirects) != 1 || last.Redirects[0].Op != ">" || last.Redirects[0].Target != "out.txt" {
		t.Errorf("want a write redirect to out.txt, got %+v", last)
	}
	a = analyze("git show --output $F")
	if !a.Dynamic {
		t.Error("a dynamic output file must make the result dynamic")
	}
}

func TestSedCommandsAreFollowed(t *testing.T) {
	tests := []struct {
		src    string
		names  []string
		target string // redirect target of the last command, if any
		op     string
	}{
		{"sed -n '1e id' f", []string{"sed", "id"}, "", ""},
		{"sed '1e id' f", []string{"sed", "id"}, "", ""},
		{"sed --expression='e id' f", []string{"sed", "id"}, "", ""},
		{"sed -ne 'e id' f", []string{"sed", "id"}, "", ""},
		{"sed -n -e p -e 'e id' f", []string{"sed", "id"}, "", ""},
		{"gsed -E '/x/{n;e id\n}' f", []string{"gsed", "id"}, "", ""},
		{"sed 's/a/b/w out.txt' f", []string{"sed", ":"}, "out.txt", ">"},
		{"sed -n '/x/w out.txt' f", []string{"sed", ":"}, "out.txt", ">"},
		{"sed -n 'W out.txt' f", []string{"sed", ":"}, "out.txt", ">"},
		{"sed 'r /etc/passwd' f", []string{"sed", ":"}, "/etc/passwd", "<"},
		{"sed -i '' 's/a/b/w o' f", []string{"sed", ":"}, "o", ">"},
		{"sed -i '' 's/a/b/w o' f", []string{"sed", ":"}, "o", ">"},
		{"sed -i .bak '1e id' f", []string{"sed", "id"}, "", ""},
		{"sed -- 'w o' f", []string{"sed", ":"}, "o", ">"},
	}
	for _, tt := range tests {
		t.Run(tt.src, func(t *testing.T) {
			a := analyze(tt.src)
			checkInvariants(t, tt.src, a)
			if got := commandNames(a); !reflect.DeepEqual(got, tt.names) {
				t.Fatalf("names %q, want %q", got, tt.names)
			}
			last := a.Commands[len(a.Commands)-1]
			if tt.target != "" && (len(last.Redirects) != 1 || last.Redirects[0].Target != tt.target || last.Redirects[0].Op != tt.op) {
				t.Errorf("redirects %+v, want %s %s", last.Redirects, tt.op, tt.target)
			}
			if a.Dynamic {
				t.Errorf("not dynamic expected: %q", a.Notes)
			}
		})
	}
}

func TestSedScriptsThatAreNotFollowed(t *testing.T) {
	for _, src := range []string{
		"sed 's/a/b/e' f", "sed e f", "sed -n '1{e\n}' f", "sed 'k' f", "sed 's/a/b' f", "sed $S f", "sed -e \"$S\" f",
		"sed \"\\$!d$X\" f", "sed \"s/a/b/$F\" f", "sed 'w' f", "sed -i '' 's/a/b/e' f", "sed -i .bak 's/a/b/e' f", "sed -i \"$S\" f", "sed -i '' \"s/a/b/$F\" f", "sed 's/a/b/ x' f",
	} {
		a := analyze(src)
		checkInvariants(t, src, a)
		if !a.Dynamic || len(a.Notes) == 0 {
			t.Errorf("%q must be dynamic with a note: %+v", src, a)
		}
	}
}

func TestSedScriptsThatAreFine(t *testing.T) {
	for _, src := range []string{
		"sed -n '$p' f", "sed '1,3d' f", "sed -n '/a/,/b/p' f", "sed -i.bak 's/a/b/g' f", "sed -i '' 's/a/b/' f",
		"sed 's|a|b|;s,c,d,' f", "sed ':a;N;$!ba;s/\\n/ /g' f", "sed -e 's/a/b/' -e 'd' f", "sed '/x/!d' f", "sed '2q' f",
		"sed '1~2d' f", "sed '0,/x/s//y/' f", "sed -n 'l 5' f", "sed '/^$/d;/^#/d' f", "sed '1i\\\nheader' f", "sed 'a text' f",
		"sed 'y/abc/xyz/' f", "sed -n '2{p;q}' f", "sed -f script.sed f", "sed -s -n '$=' a b", "sed \"s/a/$V/g\" f",
		"sed -E 's/(a|b)+/\\1/gI' f", "sed 's/a/b/2p' f", "sed '# comment\np' f", "sed --in-place=.bak 's/a/b/' f",
		"sed -l 5 -n p f", "sed -i .bak 's/a/b/' f", "sed -i'' -e 's/a/b/' f", "sed -i -e 's/a/b/' f", "gsed -i 's/a/b/' f",
		"sed -Ei '' 's/a/b/' f", "sed -i.bak -e 's/a/b/' f", "sed -i \"s/a/$V/\" f", "sed -i '' \"s/a/$V/g\" f", "sed -i .orig \"s|a|$V|\" f",
		"sed -n -i '' 's/a/b/p' f", "sed -i '' -e 's/a/b/' -e '/x/d' f", "sed -i 's/a/b/' f g", "sed --line-length=5 p f", "sed -n '/a/I p' f", "sed '3,+2d' f",
	} {
		a := analyze(src)
		checkInvariants(t, src, a)
		if a.Dynamic {
			t.Errorf("%q must parse: %q", src, a.Notes)
		}
		if len(a.Commands) != 1 {
			t.Errorf("%q: only sed itself expected, got %d commands", src, len(a.Commands))
		}
	}
}
