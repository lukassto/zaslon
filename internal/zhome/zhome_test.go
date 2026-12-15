package zhome

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

type fakeFS map[string]Info

func (f fakeFS) Lstat(p string) (Info, error) {
	i, ok := f[p]
	if !ok {
		return Info{}, fs.ErrNotExist
	}
	return i, nil
}
func (fakeFS) EvalSymlinks(p string) (string, error) { return p, nil }

func TestValidate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Validate refuses every directory on Windows by design, see os_other.go")
	}
	good := Info{Dir: true, Perm: 0o700, Owner: 501}
	tests := []struct {
		name, value, code string
		fsys              fakeFS
	}{
		{"ok", "/z/home", "", fakeFS{"/z/home": good}},
		{"ok with trailing slash", "/z/home/", "", fakeFS{"/z/home": good}},
		{"ok 0755 is group readable only", "/z/home", "", fakeFS{"/z/home": {Dir: true, Perm: 0o755, Owner: 501}}},
		{"relative", "z/home", CodeRelative, fakeFS{}},
		{"dot dot", "/z/../home", CodeDotDot, fakeFS{}},
		{"missing", "/z/home", CodeMissing, fakeFS{}},
		{"file", "/z/home", CodeNotDir, fakeFS{"/z/home": {Perm: 0o600, Owner: 501}}},
		{"symlink", "/z/home", CodeLink, fakeFS{"/z/home": {Dir: true, Symlink: true, Perm: 0o700, Owner: 501}}},
		{"other owner", "/z/home", CodeOwner, fakeFS{"/z/home": {Dir: true, Perm: 0o700, Owner: 0}}},
		{"group writable", "/z/home", CodeWritable, fakeFS{"/z/home": {Dir: true, Perm: 0o770, Owner: 501}}},
		{"world writable", "/z/home", CodeWritable, fakeFS{"/z/home": {Dir: true, Perm: 0o707, Owner: 501}}},
		{"unknown owner", "/z/home", CodeUnknown, fakeFS{"/z/home": {Dir: true, Perm: 0o700, Owner: -1}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Validate(tt.value, tt.fsys, 501)
			if tt.code == "" {
				if err != nil || got != "/z/home" {
					t.Fatalf("got %q, %v", got, err)
				}
				return
			}
			var ze *Error
			if !asError(err, &ze) || ze.Code != tt.code {
				t.Fatalf("got %v, want code %s", err, tt.code)
			}
		})
	}
}

func asError(err error, target **Error) bool {
	e, ok := err.(*Error) //nolint:errorlint // the test builds the concrete type itself
	if ok {
		*target = e
	}
	return ok
}

func TestResolveUnset(t *testing.T) {
	got, err := Resolve(func(string) string { return "" }, fakeFS{}, 1)
	if got != "" || err != nil {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestResolveSetInvalidFailsClosed(t *testing.T) {
	_, err := Resolve(func(string) string { return "relative" }, fakeFS{}, 1)
	if err == nil {
		t.Fatal("a set but invalid value must be an error")
	}
}

func TestOSReal(t *testing.T) {
	if os.Geteuid() < 0 {
		t.Skip("no user ids")
	}
	dir := filepath.Join(t.TempDir(), "h")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := Validate(dir, OS{}, os.Geteuid()); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o777); err != nil { //nolint:gosec // the test needs a writable directory
		t.Fatal(err)
	}
	if _, err := Validate(dir, OS{}, os.Geteuid()); err == nil {
		t.Fatal("world writable directory accepted")
	}
	link := filepath.Join(t.TempDir(), "l")
	if err := os.Symlink(dir, link); err != nil {
		t.Fatal(err)
	}
	if _, err := Validate(link, OS{}, os.Geteuid()); err == nil {
		t.Fatal("link accepted")
	}
}
