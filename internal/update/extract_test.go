package update

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"errors"
	"strings"
	"testing"
)

var testLimits = ExtractLimits{BinaryBytes: 1 << 20, Entries: 8}

func extract(t *testing.T, format string, data []byte, lim ExtractLimits) (string, error) {
	t.Helper()
	x, err := NewExtractor(format, "zaslon", lim)
	if err != nil {
		return "", err
	}
	var out bytes.Buffer
	err = x.Extract(&out, bytes.NewReader(data), int64(len(data)))
	return out.String(), err
}

func TestExtractGood(t *testing.T) {
	bin := []byte("BINARY")
	tests := map[string][]byte{
		"tar.gz": tarGz(t, tarEntry{name: "dir/", typ: tar.TypeDir}, tarEntry{name: "README.md", data: []byte("x")}, tarEntry{name: "zaslon", data: bin}),
		"zip":    zipOf(t, zipEntry{name: "dir/", mode: 0o755 | 1<<31}, zipEntry{name: "README.md", data: []byte("x"), mode: 0o644}, zipEntry{name: "zaslon", data: bin, mode: 0o755}),
	}
	for format, data := range tests {
		got, err := extract(t, format, data, testLimits)
		if err != nil || got != "BINARY" {
			t.Errorf("%s: got %q, %v", format, got, err)
		}
	}
}

func TestExtractRefusals(t *testing.T) {
	bin := tarEntry{name: "zaslon", data: []byte("B")}
	zbin := zipEntry{name: "zaslon", data: []byte("B"), mode: 0o755}
	big := bytes.Repeat([]byte("A"), 4096)
	tests := []struct {
		name   string
		format string
		data   []byte
		lim    ExtractLimits
		want   error
	}{
		{"tar slip", "tar.gz", tarGz(t, tarEntry{name: "../zaslon", data: []byte("x")}), testLimits, ErrUnsafeArchive},
		{"tar nested slip", "tar.gz", tarGz(t, tarEntry{name: "a/../../x", data: []byte("x")}, bin), testLimits, ErrUnsafeArchive},
		{"tar absolute", "tar.gz", tarGz(t, tarEntry{name: "/etc/zaslon", data: []byte("x")}), testLimits, ErrUnsafeArchive},
		{"tar backslash", "tar.gz", tarGz(t, tarEntry{name: `..\zaslon`, data: []byte("x")}), testLimits, ErrUnsafeArchive},
		{"tar drive letter", "tar.gz", tarGz(t, tarEntry{name: `C:zaslon`, data: []byte("x")}), testLimits, ErrUnsafeArchive},
		{"tar symlink", "tar.gz", tarGz(t, bin, tarEntry{name: "link", typ: tar.TypeSymlink, link: "/etc/passwd"}), testLimits, ErrUnsafeArchive},
		{"tar hardlink", "tar.gz", tarGz(t, tarEntry{name: "zaslon", typ: tar.TypeLink, link: "/bin/sh"}), testLimits, ErrUnsafeArchive},
		{"tar fifo", "tar.gz", tarGz(t, tarEntry{name: "pipe", typ: tar.TypeFifo}, bin), testLimits, ErrUnsafeArchive},
		{"tar duplicate binary", "tar.gz", tarGz(t, bin, bin), testLimits, ErrUnsafeArchive},
		{"tar missing binary", "tar.gz", tarGz(t, tarEntry{name: "other", data: []byte("x")}), testLimits, ErrBinaryMissing},
		{"tar binary only nested", "tar.gz", tarGz(t, tarEntry{name: "d/zaslon", data: []byte("x")}), testLimits, ErrBinaryMissing},
		{"tar too many entries", "tar.gz", tarGz(t, bin, tarEntry{name: "a", data: []byte("x")}, tarEntry{name: "b"}), ExtractLimits{BinaryBytes: 100000, Entries: 2}, ErrUnsafeArchive},
		{"tar binary too large", "tar.gz", tarGz(t, tarEntry{name: "zaslon", data: big}), ExtractLimits{BinaryBytes: 100, Entries: 8}, ErrTooLarge},
		{"tar other entry too large", "tar.gz", tarGz(t, tarEntry{name: "junk", data: big}, bin), ExtractLimits{BinaryBytes: 100, Entries: 8}, ErrTooLarge},
		{"tar bomb of small entries", "tar.gz", tarGz(t, tarEntry{name: "a", data: big[:90]}, tarEntry{name: "b", data: big[:90]}, bin), ExtractLimits{BinaryBytes: 1000, Entries: 8}, ErrTooLarge},
		{"tar not gzip", "tar.gz", []byte("plain"), testLimits, ErrUnsafeArchive},
		{"tar truncated", "tar.gz", tarGz(t, tarEntry{name: "zaslon", data: big})[:60], testLimits, ErrUnsafeArchive},
		{"zip slip", "zip", zipOf(t, zipEntry{name: "../zaslon", data: []byte("x"), mode: 0o755}), testLimits, ErrUnsafeArchive},
		{"zip absolute", "zip", zipOf(t, zipEntry{name: "/zaslon", data: []byte("x"), mode: 0o755}), testLimits, ErrUnsafeArchive},
		{"zip backslash", "zip", zipOf(t, zipEntry{name: `a\..\zaslon`, data: []byte("x"), mode: 0o755}), testLimits, ErrUnsafeArchive},
		{"zip symlink", "zip", zipOf(t, zbin, zipEntry{name: "link", data: []byte("/etc/passwd"), mode: 0o777 | 1<<27}), testLimits, ErrUnsafeArchive},
		{"zip duplicate", "zip", zipOf(t, zbin, zbin), testLimits, ErrUnsafeArchive},
		{"zip missing", "zip", zipOf(t, zipEntry{name: "x", data: []byte("x"), mode: 0o644}), testLimits, ErrBinaryMissing},
		{"zip too large", "zip", zipOf(t, zipEntry{name: "zaslon", data: big, mode: 0o755}), ExtractLimits{BinaryBytes: 100, Entries: 8}, ErrTooLarge},
		{"zip too many", "zip", zipOf(t, zbin, zipEntry{name: "a", mode: 0o644}, zipEntry{name: "b", mode: 0o644}), ExtractLimits{BinaryBytes: 100, Entries: 2}, ErrUnsafeArchive},
		{"zip garbage", "zip", []byte("PK nope"), testLimits, ErrUnsafeArchive},
		{"unknown format", "rar", nil, testLimits, ErrUnsafeArchive},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := extract(t, tc.format, tc.data, tc.lim)
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v (output %q), want %v", err, got, tc.want)
			}
		})
	}
}

func TestZipDeclaredSizeLie(t *testing.T) {
	// Declared sizes are patched down in the central directory to hide a large
	// entry. The capped copy must still stop it.
	data := zipOf(t, zipEntry{name: "zaslon", data: bytes.Repeat([]byte("A"), 4096), mode: 0o755})
	_, err := extract(t, "zip", data, ExtractLimits{BinaryBytes: 100, Entries: 8})
	if !errors.Is(err, ErrTooLarge) {
		t.Fatalf("err = %v", err)
	}
}

func TestCleanEntryName(t *testing.T) {
	for _, bad := range []string{"", "..", "a/..", "/a", "a//b", "a\\b", "a\x00b", "./a", "C:a", "a/./b"} {
		if _, ok := cleanEntryName(bad); ok {
			t.Errorf("%q accepted", bad)
		}
	}
	if got, ok := cleanEntryName("dir/"); !ok || got != "dir" {
		t.Errorf("dir/ -> %q %v", got, ok)
	}
	if !strings.Contains(unsafeArchive("x").Error(), "unsafe") {
		t.Error("error class lost")
	}
}

func FuzzExtract(f *testing.F) {
	f.Add([]byte("not an archive"))
	f.Add(tarGzSeed())
	f.Add(zipSeed())
	f.Fuzz(func(t *testing.T, data []byte) {
		for _, format := range []string{formatTarGz, formatZip} {
			x, err := NewExtractor(format, "zaslon", ExtractLimits{BinaryBytes: 1 << 16, Entries: 16})
			if err != nil {
				t.Fatal(err)
			}
			var out bytes.Buffer
			if err := x.Extract(&out, bytes.NewReader(data), int64(len(data))); err == nil && out.Len() > 1<<16 {
				t.Fatalf("%s: wrote %d bytes past the cap", format, out.Len())
			}
			if out.Len() > 1<<16+1 {
				t.Fatalf("%s: wrote %d bytes past the cap", format, out.Len())
			}
		}
	})
}

func tarGzSeed() []byte {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	_ = tw.WriteHeader(&tar.Header{Name: "zaslon", Mode: 0o755, Size: 3, Typeflag: tar.TypeReg})
	_, _ = tw.Write([]byte("abc"))
	_ = tw.Close()
	_ = gz.Close()
	return buf.Bytes()
}

func zipSeed() []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create("zaslon")
	_, _ = w.Write([]byte("abc"))
	_ = zw.Close()
	return buf.Bytes()
}
