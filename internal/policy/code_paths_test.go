package policy

import (
	"slices"
	"testing"
)

func testCodeCalls() *codeCalls {
	f := generatedAccess()
	return newCodeCalls(f.CodeFileCalls, f.CodeExecCalls)
}

func TestCodeCallPaths(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		code string
		want []string
	}{
		{"open", `print(open('/home/u/.aws/credentials').read())`, []string{"/home/u/.aws/credentials"}},
		{"qualified open", `io.open("/home/u/.netrc", "r")`, []string{"/home/u/.netrc", "r"}},
		{"Path", `Path("~/.ssh/id_rsa").expanduser().read_text()`, []string{"~/.ssh/id_rsa"}},
		{"node", "fs.readFileSync(`/home/u/.kube/config`, 'utf8')", []string{"/home/u/.kube/config", "utf8"}},
		{"perl without parentheses", `open F, "<$ENV{HOME}/.aws/credentials";`, []string{"$ENV{HOME}/.aws/credentials"}},
		{"variable holding a literal", "p = '/home/u/.aws/credentials'\nprint(open(p).read())", []string{"/home/u/.aws/credentials"}},
		{"nested call", `open(os.path.expanduser("~/.aws/credentials"))`, []string{"~/.aws/credentials"}},
		{"exec words", `subprocess.run("cat ~/.ssh/id_rsa", shell=True)`, []string{"cat", "~/.ssh/id_rsa"}},
		{"exec list", `subprocess.run(["cat", "/home/u/.netrc"])`, []string{"cat", "/home/u/.netrc"}},
		{"regex is no path", `re.compile(r'client_secret.*\.json')`, nil},
		{"glob is no path", `glob.glob('**/client_secret*.json')`, nil},
		{"print is no path", `print("cat ~/.aws/credentials")`, nil},
		{"comparison is no assignment", `if p == '/home/u/.netrc': open(q)`, nil},
		{"markdown word is no file", `Path('d.md').write_text("**Secrets**")`, []string{"d.md"}},
		{"glob word without directory", `open("secrets.*")`, nil},
		{"glob with extension stays", `open("*.secrets")`, []string{"*.secrets"}},
		{"glob with directory stays", `open("config/secrets*")`, []string{"config/secrets*"}},
		{"lone exec word glob", `subprocess.run(["cat", "*secrets*"])`, []string{"cat"}},
		{"exec words with glob stay", `subprocess.run("cat *secrets*", shell=True)`, []string{"cat", "*secrets*"}},
		{"flag in a string is no call", `x = "find . -exec cat {}"; y = ".env"`, nil},
		{"unterminated", `open('/home/u/.netrc`, nil},
		{"escaped quote", `open('/home/u/it\'s/.netrc')`, []string{`/home/u/it\'s/.netrc`}},
	}
	c := testCodeCalls()
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := c.paths(tc.code); !slices.Equal(got, tc.want) {
				t.Errorf("paths(%q) = %q, want %q", tc.code, got, tc.want)
			}
		})
	}
}

func FuzzCodeCallPaths(f *testing.F) {
	for _, s := range []string{
		`open('/home/u/.netrc')`, `p = "x"; open(p`, "run(`a b`)", `open(`, `"`, `x = '`, `open ((((`, `Path('a') / 'b'`,
	} {
		f.Add(s)
	}
	c := testCodeCalls()
	f.Fuzz(func(t *testing.T, code string) {
		for _, p := range c.paths(code) {
			if p == "" || len(p) > len(code) {
				t.Fatalf("path %q is empty or longer than the code %q", p, code)
			}
		}
		if got := c.paths(code); !slices.Equal(got, c.paths(code)) {
			t.Fatalf("not deterministic for %q", code)
		}
	})
}
