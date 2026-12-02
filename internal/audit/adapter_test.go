package audit

import (
	"os"
	"path/filepath"
	"testing"
)

// TestEndWriterAppendsWithoutAppendMode covers the Windows case, where the log
// is opened without O_APPEND so that it can be truncated: a write must still
// land at the end, even after the file was read from the start.
func TestEndWriterAppendsWithoutAppendMode(t *testing.T) {
	name := filepath.Join(t.TempDir(), "log")
	f, err := os.OpenFile(name, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	w := endWriter{f}
	if _, err := w.Write([]byte("one\n")); err != nil {
		t.Fatal(err)
	}
	if _, err := f.ReadAt(make([]byte, 2), 0); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Seek(0, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("two\n")); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(name); string(got) != "one\ntwo\n" {
		t.Fatalf("file = %q", got)
	}
	if err := f.Truncate(4); err != nil {
		t.Fatal(err)
	}
}
