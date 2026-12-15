//go:build unix

package osfs

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// realTempDir is a temporary directory whose name holds no link, so that the
// check of the directories above a fact file has nothing to object to.
func realTempDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestReadFactFile(t *testing.T) {
	dir := realTempDir(t)
	write := func(name, body string, perm os.FileMode) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), perm); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(p, perm); err != nil {
			t.Fatal(err)
		}
		return p
	}
	plain := write("plain.json", `{"a":1}`, 0o600)
	shared := write("shared.json", `{"a":1}`, 0o664)
	huge := write("huge.json", strings.Repeat("x", 5000), 0o600)
	link := filepath.Join(dir, "link.json")
	if err := os.Symlink(plain, link); err != nil {
		t.Fatal(err)
	}
	fifo := filepath.Join(dir, "fifo")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	uid := os.Geteuid()

	tests := []struct {
		name    string
		path    string
		limit   int64
		want    FactFileInfo
		data    string
		wantErr error
	}{
		{"a plain file", plain, 100, FactFileInfo{Regular: true, Size: 7, Perm: 0o600, Owner: uid}, `{"a":1}`, nil},
		{"permissions are reported as they are", shared, 100, FactFileInfo{Regular: true, Size: 7, Perm: 0o664, Owner: uid}, `{"a":1}`, nil},
		{"a file over the limit is not read", huge, 100, FactFileInfo{Regular: true, Size: 5000, Perm: 0o600, Owner: uid}, "", nil},
		{"a link is refused by the open", link, 100, FactFileInfo{}, "", syscall.ELOOP},
		{"a pipe is reported and not read", fifo, 100, FactFileInfo{Regular: false, Perm: 0o600, Owner: uid}, "", nil},
		{"a missing file", filepath.Join(dir, "none.json"), 100, FactFileInfo{}, "", fs.ErrNotExist},
		{"a directory", dir, 100, FactFileInfo{Regular: false}, "", nil},
	}
	for _, tc := range tests {
		data, info, err := ReadFactFile(tc.path, tc.limit)
		if tc.wantErr != nil {
			if !errors.Is(err, tc.wantErr) {
				t.Errorf("%s: err = %v, want %v", tc.name, err, tc.wantErr)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		if string(data) != tc.data {
			t.Errorf("%s: data %q, want %q", tc.name, data, tc.data)
		}
		if tc.name == "a directory" {
			if info.Regular {
				t.Errorf("%s: a directory is regular", tc.name)
			}
			continue
		}
		if info != tc.want {
			t.Errorf("%s: info %+v, want %+v", tc.name, info, tc.want)
		}
	}
}

func TestReadFactFileOverTheLimitReadsNothing(t *testing.T) {
	// The size comes from the open file, so a file over the limit is refused
	// before any of it is held in memory.
	p := filepath.Join(t.TempDir(), "g.json")
	if err := os.WriteFile(p, []byte(strings.Repeat("y", 50)), 0o600); err != nil {
		t.Fatal(err)
	}
	data, info, err := ReadFactFile(p, 10)
	if err != nil || len(data) > 0 || info.Size != 50 {
		t.Errorf("data %d bytes, info %+v, err %v", len(data), info, err)
	}
}

func TestReadFactFileRefusesAnUntrustedDirectoryChain(t *testing.T) {
	root := realTempDir(t)
	good := filepath.Join(root, "good")
	if err := os.MkdirAll(good, 0o700); err != nil {
		t.Fatal(err)
	}
	put := func(dir string) string {
		p := filepath.Join(dir, "f.json")
		if err := os.WriteFile(p, []byte(`{}`), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	goodFile := put(good)

	linked := filepath.Join(root, "linked")
	if err := os.Symlink(good, linked); err != nil {
		t.Fatal(err)
	}
	groupDir := filepath.Join(root, "group", "inner")
	if err := os.MkdirAll(groupDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Dir(groupDir), 0o770); err != nil {
		t.Fatal(err)
	}
	worldDir := filepath.Join(root, "world")
	if err := os.MkdirAll(worldDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(worldDir, 0o707); err != nil {
		t.Fatal(err)
	}
	stickyDir := filepath.Join(root, "sticky")
	if err := os.MkdirAll(stickyDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(stickyDir, os.ModeSticky|0o777); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name    string
		path    string
		defect  string
		missing bool
	}{
		{"benign twin: a sound chain", goodFile, "", false},
		{"a link as the directory", filepath.Join(linked, "f.json"), "is a link", false},
		{"a directory writable by the group", put(groupDir), "writable by its group or by others", false},
		{"a directory writable by others", put(worldDir), "writable by its group or by others", false},
		{"benign twin: a sticky directory", put(stickyDir), "", false},
	}
	for _, tc := range tests {
		_, info, err := ReadFactFile(tc.path, 100)
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		if tc.defect == "" && info.ParentDefect != "" || tc.defect != "" && !strings.Contains(info.ParentDefect, tc.defect) {
			t.Errorf("%s: ParentDefect = %q, want it to hold %q", tc.name, info.ParentDefect, tc.defect)
		}
	}
	// A directory of another user is refused, here a user id that is not ours.
	if got := parentDefect(goodFile, os.Geteuid()+1); !strings.Contains(got, "another user") {
		t.Errorf("foreign owner: %q", got)
	}
	// A file below a file is no directory chain at all.
	if got := parentDefect(filepath.Join(goodFile, "x"), os.Geteuid()); !strings.Contains(got, "not a directory") {
		t.Errorf("file as directory: %q", got)
	}
}
