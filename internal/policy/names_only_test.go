package policy

import (
	"testing"

	"github.com/lukassto/zaslon/internal/shell"
)

func TestStripsToNames(t *testing.T) {
	cases := []struct {
		name string
		cmd  string
		args []string
		want strip
	}{
		{"sed plain", "sed", []string{`s/=.*//`}, stripKeeps},
		{"sed anchored end", "sed", []string{"-e", `s/=.*$//`}, stripKeeps},
		{"sed global", "sed", []string{"-E", `s/=.*//g`}, stripKeeps},
		{"sed other script", "sed", []string{`s/x//`}, stripNone},
		{"sed file operand", "sed", []string{`s/=.*//`, "f"}, stripNone},
		{"sed two scripts", "sed", []string{"-e", `s/=.*//`, "-e", "p"}, stripNone},
		{"sed null data", "sed", []string{"-z", `s/=.*//`}, stripNone},
		{"sed in place", "sed", []string{"-i", `s/=.*//`}, stripNone},
		{"sed write flag", "sed", []string{`s/=.*//w out`}, stripNone},
		{"sed keeps value", "sed", []string{`s/.*=//`}, stripNone},
		{"cut short", "cut", []string{"-d=", "-f1"}, stripKeeps},
		{"cut split", "cut", []string{"-f", "1", "-d", "="}, stripKeeps},
		{"cut long", "cut", []string{"--delimiter==", "--fields=1"}, stripKeeps},
		{"cut only delimited", "cut", []string{"-s", "-d=", "-f1"}, stripDrops},
		{"cut field 2", "cut", []string{"-d=", "-f2"}, stripNone},
		{"cut fields 1,2", "cut", []string{"-d=", "-f1,2"}, stripNone},
		{"cut no delimiter", "cut", []string{"-f1"}, stripNone},
		{"cut tab delimiter", "cut", []string{"-f1", "-d", "\t"}, stripNone},
		{"cut null", "cut", []string{"-z", "-d=", "-f1"}, stripNone},
		{"cut file", "cut", []string{"-d=", "-f1", "f"}, stripNone},
		{"cut complement", "cut", []string{"-d=", "-f1", "--complement"}, stripNone},
		{"cut delimiter twice", "cut", []string{"-d=", "-d=", "-f1"}, stripNone},
		{"cut dangling flag", "cut", []string{"-f1", "-d"}, stripNone},
		{"awk", "awk", []string{"-F=", "{print $1}"}, stripKeeps},
		{"awk split", "gawk", []string{"-F", "=", "{ print $1; }"}, stripKeeps},
		{"awk bare print", "awk", []string{"{print}"}, stripNone},
		{"awk second field", "awk", []string{"-F=", "{print $2}"}, stripNone},
		{"awk system", "awk", []string{"-F=", `{print $1; system("x")}`}, stripNone},
		{"awk file", "awk", []string{"-F=", "{print $1}", "f"}, stripNone},
		{"awk other separator", "awk", []string{"-F:", "{print $1}"}, stripNone},
		{"grep only", "grep", []string{"-o", "^[^=]*"}, stripKeeps},
		{"grep only extended", "grep", []string{"-oE", "^[^=]+"}, stripKeeps},
		{"grep tail", "grep", []string{"-o", "[^=]*$"}, stripNone},
		{"grep no only", "grep", []string{"^[^=]*"}, stripNone},
		{"grep file", "grep", []string{"-o", "^[^=]*", "f"}, stripNone},
		{"grep file expr", "grep", []string{"-o", "-f", "p"}, stripNone},
		{"cut long only delimited", "cut", []string{"--only-delimited", "--fields", "1", "--delimiter", "="}, stripDrops},
		{"sed quiet print", "sed", []string{"-n", `s/=.*//p`}, stripDrops},
		{"sed quiet print e", "sed", []string{"-nE", `s/=.*//p`}, stripNone},
		{"sed quiet print -e", "sed", []string{"-n", "-E", "-e", `s/=.*$//p`}, stripDrops},
		{"sed quiet without p", "sed", []string{"-n", `s/=.*//`}, stripNone},
		{"sed print without quiet", "sed", []string{`s/=.*//p`}, stripKeeps},
		{"awk NF>1", "awk", []string{"-F=", "NF>1{print $1}"}, stripDrops},
		{"awk NF>=2", "awk", []string{"-F=", "NF>=2{print $1}"}, stripDrops},
		{"awk NF>0", "awk", []string{"-F=", "NF>0{print $1}"}, stripNone},
		{"awk has equals", "awk", []string{"-F=", "/=/{print $1}"}, stripDrops},
		{"awk other regexp", "awk", []string{"-F=", "/x/{print $1}"}, stripNone},
		{"grep with equals", "grep", []string{"-o", "^[^=]*="}, stripDrops},
		{"grep name with equals", "grep", []string{"-oE", "^[A-Za-z_][A-Za-z0-9_]*="}, stripDrops},
		{"grep loose name", "grep", []string{"-oE", "^[A-Za-z_].*="}, stripNone},
		{"tee", "tee", []string{"f"}, stripNone},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := stripsToNames(&shell.Command{Name: c.cmd, Args: c.args})
			if got != c.want {
				t.Fatalf("%s %q: got %v, want %v", c.cmd, c.args, got, c.want)
			}
		})
	}
}

func TestPrefixFilter(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want bool
	}{
		{"literal", []string{"^UV_"}, true},
		{"ignore case", []string{"-i", "^UV_"}, true},
		{"alternation", []string{"-E", "^(UV|PIP)_"}, true},
		{"pattern flag", []string{"-e", "^AWS_"}, true},
		{"not anchored", []string{"UV_"}, false},
		{"wildcard", []string{"^.*"}, false},
		{"wildcard after prefix", []string{"^UV_.*"}, false},
		{"bare caret", []string{"^"}, false},
		{"empty alternative", []string{"-E", "^(UV|)_"}, false},
		{"inverted", []string{"-v", "^UV_"}, false},
		{"context", []string{"-A", "2", "^UV_"}, false},
		{"null data", []string{"-z", "^UV_"}, false},
		{"file", []string{"^UV_", "f"}, false},
		{"two patterns", []string{"-e", "^UV_", "-e", "^X_"}, false},
		{"pattern file", []string{"-f", "p"}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := prefixFilter(&shell.Command{Name: "grep", Args: c.args}); got != c.want {
				t.Fatalf("grep %q: got %v, want %v", c.args, got, c.want)
			}
		})
	}
}
