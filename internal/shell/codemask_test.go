package shell

import (
	"strings"
	"testing"
)

func maskOf(t *testing.T, lang string) *maskLang {
	t.Helper()
	l := sharedAnalyzer().cfg.interps.specs[lang].mask
	return &l
}

// TestMaskCode covers, per language, a string and a comment that are masked, a
// call that stays visible, and the constructs that make the tokenizer give up.
func TestMaskCode(t *testing.T) {
	cases := []struct {
		name, lang, code string
		want             string // "" with ok false
		ok               bool
	}{
		{"py string", "python", `s.replace("subprocess", 'x')`, `s.replace("          ", ' ')`, true},
		{"py call stays", "python", `os.system(x)`, `os.system(x)`, true},
		{"py comment", "python", "x = 1 # os.system\ny = 2", "x = 1            \ny = 2", true},
		{"py triple", "python", "d = '''a\nsubprocess'''; f()", "d = ''' \n          '''; f()", true},
		{"py raw escape", "python", `r"\"subprocess" + g()`, `r"            " + g()`, true},
		{"py fstring braces kept", "python", `f"{os.system(x)}"`, `f"{os.system(x)}"`, true},
		{"py fstring plain masked", "python", `f"subprocess"`, `f"          "`, true},
		{"py unterminated", "python", `x = "abc`, "", false},
		{"py newline in string", "python", "x = 'a\nb'", "", false},
		{"js string comment", "node", "a('child_process') // exec(\nb()", "a('             ')         \nb()", true},
		{"js block comment", "node", "/* fetch( */ x()", "             x()", true},
		{"js template kept", "node", "`child_process`", "`child_process`", true},
		{"js template substitution", "node", "`${a}`", "", false},
		{"js regex after paren", "node", `s.replace(/"/g, "")`, "", false},
		{"js regex after return", "node", `return /'/.test(x)`, "", false},
		{"js division", "node", `a / b + "x"`, `a / b + " "`, true},
		{"ruby string", "ruby", `puts 'popen'`, `puts '     '`, true},
		{"ruby interpolation kept", "ruby", `"#{system('id')}"`, `"#{system('id')}"`, true},
		{"ruby slash", "ruby", `x = /a/`, "", false},
		{"ruby heredoc", "ruby", "x = <<~EOS\nhi\nEOS", "", false},
		{"ruby percent literal", "ruby", `%w[a b]`, "", false},
		{"perl string", "perl", `print "system"; # popen`, `print "      ";        `, true},
		{"perl regex op", "perl", `s/a/b/`, "", false},
		{"perl interpolation kept", "perl", `"@{[system 1]}"`, `"@{[system 1]}"`, true},
		{"perl pod", "perl", "=head1 x\n=cut", "", false},
		{"php string", "php", `$a = 'exec('; echo 1;`, `$a = '     '; echo 1;`, true},
		{"php hash comment", "php", "echo 1; # system(x)", "echo 1;            ", true},
		{"php heredoc", "php", "$a = <<<EOT\nx\nEOT;", "", false},
		{"php interpolation kept", "php", `"{$o->run()}"`, `"{$o->run()}"`, true},
		{"unknown language", "lua", `print("x")`, "", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, ok := maskOf(t, c.lang).mask(c.code)
			if ok != c.ok || got != c.want {
				t.Fatalf("mask(%q) = %q, %v; want %q, %v", c.code, got, ok, c.want, c.ok)
			}
		})
	}
}

// TestCommandCarriesMaskedCode checks what the analysis records for a heredoc
// and for -c: the masked text and whether the code is a block.
func TestCommandCarriesMaskedCode(t *testing.T) {
	cases := []struct {
		name, src   string
		block       bool
		masked      string
		wantNoMasks bool
	}{
		{"-c", `python3 -c 'x("subprocess")'`, false, `x("          ")`, false},
		{"heredoc", "python3 - <<'EOF'\nx(\"os.system\")\nEOF", true, "x(\"         \")\n", false},
		{"here-string", `python3 <<< 'x("a")'`, false, `x(" ")`, false},
		{"awk not masked", `awk 'BEGIN{print "x"}'`, false, "", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			cmd := analyze(c.src).Commands[0]
			if cmd.CodeBlock != c.block || c.wantNoMasks != (cmd.CodeMasked == "") || !c.wantNoMasks && strings.TrimSpace(cmd.CodeMasked) != strings.TrimSpace(c.masked) {
				t.Fatalf("block=%v masked=%q for %q", cmd.CodeBlock, cmd.CodeMasked, c.src)
			}
		})
	}
}

// FuzzMaskCode checks the properties that make the masking safe: no panic, the
// same length and newlines as the input, and every byte either kept or a space,
// so masking can hide text but never invent any.
func FuzzMaskCode(f *testing.F) {
	for _, s := range []string{
		"", `print("a")`, "x = '''a\nb'''", `f"{x}"`, "a('b') // c", "/* x */", "`${a}`", `s/a/b/`, "=begin\n=end",
		"<<~EOS\nx\nEOS", `"#{x}"`, `"@{[x]}"`, "<<<EOT\nx\nEOT;", `"\`, `'`, "\"\\\n\"", "a / b / c", "return /x/",
	} {
		f.Add(s)
	}
	langs := []string{"python", "node", "ruby", "perl", "php"}
	f.Fuzz(func(t *testing.T, code string) {
		if len(code) > 1<<14 {
			t.Skip("keep the fuzz iterations fast")
		}
		for _, lang := range langs {
			got, ok := maskOf(t, lang).mask(code)
			if !ok {
				continue
			}
			if len(got) != len(code) {
				t.Fatalf("%s: length %d != %d for %q", lang, len(got), len(code), code)
			}
			for i := 0; i < len(code); i++ {
				if got[i] != code[i] && got[i] != ' ' || code[i] == '\n' && got[i] != '\n' {
					t.Fatalf("%s: byte %d of %q changed to %q", lang, i, code, got)
				}
			}
		}
	})
}
