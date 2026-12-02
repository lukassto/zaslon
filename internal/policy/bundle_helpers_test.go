package policy

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
	"testing"
)

const testBinary = "1.0.0"

// bundleArchive packs files as a bundle archive. Entries use the typeflag of
// the map in kinds when one is given.
func bundleArchive(tb testing.TB, files map[string][]byte, kinds map[string]byte) []byte {
	tb.Helper()
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, n := range names {
		typ := byte(tar.TypeReg)
		if k, ok := kinds[n]; ok {
			typ = k
		}
		h := &tar.Header{Name: n, Mode: 0o644, Typeflag: typ}
		if typ == tar.TypeReg {
			h.Size = int64(len(files[n]))
		} else {
			h.Linkname = "/etc/passwd"
		}
		if err := tw.WriteHeader(h); err != nil {
			tb.Fatal(err)
		}
		if typ == tar.TypeReg {
			if _, err := tw.Write(files[n]); err != nil {
				tb.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		tb.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		tb.Fatal(err)
	}
	return buf.Bytes()
}

// sourceFiles returns the files of a bundle of the built-in sources.
func sourceFiles(t *testing.T) map[string][]byte {
	t.Helper()
	files, err := BundleFiles("1.2.0", "", "")
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// rehash makes the manifest agree with the files again, so a test can change a
// pack without tripping the hash check.
func rehash(t *testing.T, files map[string][]byte, mutate func(*Manifest)) {
	t.Helper()
	var m Manifest
	if err := json.Unmarshal(files["manifest.json"], &m); err != nil {
		t.Fatal(err)
	}
	m.Files = map[string]string{}
	for n, d := range files {
		if n == "manifest.json" {
			continue
		}
		sum := sha256.Sum256(d)
		m.Files[n] = hex.EncodeToString(sum[:])
	}
	if mutate != nil {
		mutate(&m)
	}
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	files["manifest.json"] = raw
}

// readFiles builds and reads a bundle.
func readFiles(t *testing.T, files map[string][]byte) (*Bundle, error) {
	t.Helper()
	return ReadBundle(bundleArchive(t, files, nil), testBinary)
}

// replaceFirst changes the first occurrence of old in a file.
func replaceFirst(t *testing.T, files map[string][]byte, name, old, repl string) {
	t.Helper()
	i := bytes.Index(files[name], []byte(old))
	if i < 0 {
		t.Fatalf("%s has no %q", name, old)
	}
	files[name] = append(append(append([]byte(nil), files[name][:i]...), repl...), files[name][i+len(old):]...)
}
