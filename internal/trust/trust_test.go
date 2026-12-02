package trust

import (
	"errors"
	"io/fs"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/migrate"
)

type memFS struct {
	files map[string][]byte
	werr  error
	rerr  error
}

func (m *memFS) ReadFile(n string) ([]byte, error) {
	if m.rerr != nil {
		return nil, m.rerr
	}
	d, ok := m.files[n]
	if !ok {
		return nil, fs.ErrNotExist
	}
	return d, nil
}

func (m *memFS) WriteFile(n string, d []byte, _ fs.FileMode) error {
	if m.werr != nil {
		return m.werr
	}
	m.files[n] = d
	return nil
}

func TestPinAndCheck(t *testing.T) {
	m := &memFS{files: map[string][]byte{}}
	s := Open(m, "/state/trust.json")
	if st, err := s.Check("/p/policy.yml", []byte("a")); err != nil || st != Unpinned {
		t.Fatalf("fresh: %v %v", st, err)
	}
	h, err := s.Pin("/p/policy.yml", []byte("a"))
	if err != nil || h != Hash([]byte("a")) || len(h) != 64 {
		t.Fatalf("pin: %q %v", h, err)
	}
	if st, _ := s.Check("/p/policy.yml", []byte("a")); st != Pinned {
		t.Errorf("same content: %v", st)
	}
	if st, _ := s.Check("/p/policy.yml", []byte("b")); st != Changed {
		t.Errorf("changed content: %v", st)
	}
	if st, _ := s.Check("/p/other.yml", []byte("a")); st != Unpinned {
		t.Errorf("other file: %v", st)
	}
	if _, err := s.Pin("/p/second.yml", []byte("c")); err != nil {
		t.Fatal(err)
	}
	if st, _ := s.Check("/p/policy.yml", []byte("a")); st != Pinned {
		t.Error("the second pin dropped the first")
	}
}

func TestCorruptPinFileIsNeverPinned(t *testing.T) {
	for _, bad := range []string{"not json", `{"v":2,"files":{}}`, `{"v":1}`} {
		m := &memFS{files: map[string][]byte{"/t": []byte(bad)}}
		s := Open(m, "/t")
		if st, err := s.Check("/f", nil); !errors.Is(err, ErrCorrupt) || st != Unpinned {
			t.Errorf("%q: %v %v", bad, st, err)
		}
		if _, err := s.Pin("/f", nil); !errors.Is(err, ErrCorrupt) {
			t.Errorf("%q: pin overwrote a corrupt file: %v", bad, err)
		}
		if string(m.files["/t"]) != bad {
			t.Errorf("%q: the corrupt file was modified", bad)
		}
	}
}

func TestIOErrors(t *testing.T) {
	m := &memFS{files: map[string][]byte{}, rerr: errors.New("boom")}
	if _, err := Open(m, "/t").Check("/f", nil); err == nil || !strings.Contains(err.Error(), "boom") {
		t.Errorf("read error: %v", err)
	}
	m = &memFS{files: map[string][]byte{}, werr: errors.New("disk full")}
	if _, err := Open(m, "/t").Pin("/f", nil); err == nil || !strings.Contains(err.Error(), "disk full") {
		t.Errorf("write error: %v", err)
	}
}

func TestPinnedByHash(t *testing.T) {
	m := &memFS{files: map[string][]byte{}}
	s := Open(m, "/t")
	h, _ := s.Pin("/p/a.yml", []byte("a"))
	if !s.Pinned(h) || s.Pinned(Hash([]byte("b"))) {
		t.Error("Pinned does not follow the pins")
	}
	m.files["/t"] = []byte("garbage")
	if s.Pinned(h) {
		t.Error("a corrupt pin file pinned something")
	}
}

func FuzzPinFile(f *testing.F) {
	f.Add([]byte(`{"v":1,"files":{"/a":"abc"}}`))
	f.Add([]byte(`{"v":1,"files":null}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		m := &memFS{files: map[string][]byte{"/t": data}}
		s := Open(m, "/t")
		st, err := s.Check("/a", []byte("x"))
		if err != nil && st != Unpinned {
			t.Fatalf("status %v with an error", st)
		}
		if err != nil && s.Pinned(Hash([]byte("x"))) {
			t.Fatal("a pin file with an error pinned something")
		}
	})
}

func TestNewerPinFileNamesTheFileAndVersion(t *testing.T) {
	m := &memFS{files: map[string][]byte{"/t": []byte(`{"v":2,"files":{}}`)}}
	_, err := Open(m, "/t").Check("/f", nil)
	var ne *migrate.NewerError
	if !errors.As(err, &ne) || ne.File != "/t" || ne.Found != 2 || ne.Known != FormatVersion {
		t.Fatalf("err = %v", err)
	}
	if Open(m, "/t").Pinned(Hash(nil)) {
		t.Error("a pin file of a newer format pinned something")
	}
}
