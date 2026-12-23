package shell

import (
	"reflect"
	"testing"
)

// TestAbbreviatedOptionValuesAreFollowed checks that a long option written
// short, as the tool accepts it, starts the same program as its full spelling.
func TestAbbreviatedOptionValuesAreFollowed(t *testing.T) {
	tests := []struct {
		src   string
		names []string
		chain []string
	}{
		{"rsync --rs=./w a b:c", []string{"rsync", "w"}, []string{"option_exec rsync --rsh"}},
		{"rsync --rs ./w a b:c", []string{"rsync", "w"}, []string{"option_exec rsync --rsh"}},
		{"tar xf a.tar --to-comm='sh -c id'", []string{"tar", "sh", "id"}, []string{"option_exec tar --to-command", "sh -c"}},
		{"tar cf a.tar x --use-compress-pro 'zstd -T0'", []string{"tar", "zstd"}, []string{"option_argv tar --use-compress-program"}},
		{"git fetch --upload=./u origin", []string{"git", "u"}, []string{"option_exec git --upload-pack"}},
		{"git push --receive './r' origin x", []string{"git", "r"}, []string{"option_exec git --receive-pack"}},
		{"git rebase --ex ./t main", []string{"git", "t"}, []string{"option_exec git --exec"}},
		{"git -C x push --exec=./r origin x", []string{"git", "r"}, []string{"option_exec git --exec"}},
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
		})
	}
}

// TestAbbreviatedOptionLeavesOtherWordsAlone checks that a spelling that is
// not a prefix of an option of the entry starts nothing.
func TestAbbreviatedOptionLeavesOtherWordsAlone(t *testing.T) {
	for _, src := range []string{
		"git fetch --prun origin",
		"git push --dry-r origin x",
		"rsync --verbos a b:c",
		"tar xf a.tar --verbos",
		"git --exec-pa=x status",
	} {
		a := analyze(src)
		checkInvariants(t, src, a)
		if len(a.Commands) != 1 {
			t.Errorf("%s: %d commands, want 1", src, len(a.Commands))
		}
	}
}
