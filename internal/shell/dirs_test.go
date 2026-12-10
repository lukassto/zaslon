package shell

import (
	"reflect"
	"testing"
)

func TestWrapperDirFlagsAreReported(t *testing.T) {
	tests := []struct {
		name, src string
		dirs      []string
		dynamic   bool
	}{
		{"env -C", "env -C /srv/app make deploy", []string{"/srv/app"}, false},
		{"env --chdir", "env --chdir /srv/app make deploy", []string{"/srv/app"}, false},
		{"env --chdir=", "env --chdir=/srv/app make deploy", []string{"/srv/app"}, false},
		{"env -C attached", "env -C/srv/app make deploy", []string{"/srv/app"}, false},
		{"sudo -D", "sudo -D /srv/app make deploy", []string{"/srv/app"}, false},
		{"nested", "sudo env -C /srv/app make deploy", []string{"/srv/app"}, false},
		{"variable", "env -C $WHERE make deploy", nil, true},
		{"benign twin: env without a directory", "env A=1 make deploy", nil, false},
		{"benign twin: another env flag", "env -u A make deploy", nil, false},
		{"benign twin: nice", "nice -n 5 make deploy", nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			an := analyze(tt.src)
			last := an.Commands[len(an.Commands)-1]
			if last.Name != "make" || !reflect.DeepEqual(last.Dirs, tt.dirs) || last.DirDynamic != tt.dynamic {
				t.Errorf("got %q dirs %q dynamic %v, want make dirs %q dynamic %v", last.Name, last.Dirs, last.DirDynamic, tt.dirs, tt.dynamic)
			}
		})
	}
}

func TestOverlayDirFlagsAreReported(t *testing.T) {
	a := overlayAnalyzer(t, "wrappers:\n  runner:\n    separator: true\n    dir_flags: [--workdir]\n  lane:\n    with_arg: [--as]\n    dir_flags: [-w]\n")
	tests := []struct {
		src  string
		dirs []string
	}{
		{"runner --workdir /srv/app -- make deploy", []string{"/srv/app"}},
		{"runner --workdir=/srv/app -- make deploy", []string{"/srv/app"}},
		{"runner --other x -- make deploy", nil},
		{"lane -w /srv/app make deploy", []string{"/srv/app"}},
		{"lane --as x make deploy", nil},
	}
	for _, tt := range tests {
		an := a.Analyze(tt.src)
		last := an.Commands[len(an.Commands)-1]
		if last.Name != "make" || !reflect.DeepEqual(last.Dirs, tt.dirs) {
			t.Errorf("%s: got %q dirs %q, want make dirs %q", tt.src, last.Name, last.Dirs, tt.dirs)
		}
	}
	if _, err := New(Options{Wrappers: []byte("wrappers:\n  x:\n    dir_flags: [nodash]\n")}); err == nil {
		t.Error("a directory flag without a dash was accepted")
	}
}
