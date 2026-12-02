package policy

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"time"

	"github.com/lukassto/zaslon/internal/semver"
)

// BundleFiles returns the files of a rules bundle made from the YAML sources
// compiled into this binary, keyed by archive path, with the manifest. The
// release script writes them into the archive. The sources are read as bytes,
// so the bundle carries exactly the text that `make generate` compiled.
// minBinary and maxBinary may be empty: the settings then give the minimum and
// there is no maximum.
func BundleFiles(version, minBinary, maxBinary string) (map[string][]byte, error) {
	set, err := LoadBundleSettings()
	if err != nil {
		return nil, err
	}
	if _, err := semver.Parse(version); err != nil {
		return nil, fmt.Errorf("policy: bundle version: %w", err)
	}
	if minBinary == "" {
		minBinary = set.MinBinary
	}
	tb, err := SourceTables()
	if err != nil {
		return nil, err
	}
	files, err := embeddedFiles(set, tb.Defaults.Packs)
	if err != nil {
		return nil, err
	}
	m := Manifest{BundleVersion: version, Schema: set.Schema, MinBinary: minBinary, MaxBinary: maxBinary, Files: map[string]string{}}
	for name, raw := range files {
		sum := sha256.Sum256(raw)
		m.Files[name] = hex.EncodeToString(sum[:])
	}
	enc, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("policy: encode manifest: %w", err)
	}
	files[set.Manifest] = append(enc, '\n')
	return files, nil
}

// bundleFileMode is the mode of the files in a bundle archive.
const bundleFileMode = 0o644

// embeddedFiles reads the embedded YAML of the lists, the access data and the
// named packs, keyed by their archive path.
func embeddedFiles(set BundleSettings, packs []string) (map[string][]byte, error) {
	files := map[string][]byte{}
	for _, name := range []string{set.ListsFile, set.AccessFile} {
		raw, err := dataFiles.ReadFile(name)
		if err != nil {
			return nil, fmt.Errorf("policy: read %s: %w", name, err)
		}
		files[name] = raw
	}
	for _, p := range packs {
		raw, err := dataFiles.ReadFile("packs/" + p + ".yaml")
		if err != nil {
			return nil, fmt.Errorf("policy: read pack %s: %w", p, err)
		}
		files[set.PackPath(p)] = raw
	}
	return files, nil
}

// BundleArchive packs bundle files as a reproducible gzip compressed tar
// archive: entries in name order, fixed modification time, no owner, no gzip
// header time. The same files and time give the same bytes.
func BundleArchive(files map[string][]byte, mtime time.Time) ([]byte, error) {
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf) // no name and a zero time in the header: reproducible
	tw := tar.NewWriter(gz)
	for _, n := range names {
		h := &tar.Header{Name: n, Mode: bundleFileMode, Size: int64(len(files[n])), ModTime: mtime, Typeflag: tar.TypeReg, Format: tar.FormatUSTAR}
		if err := tw.WriteHeader(h); err != nil {
			return nil, fmt.Errorf("write header of %s: %w", n, err)
		}
		if _, err := tw.Write(files[n]); err != nil {
			return nil, fmt.Errorf("write %s: %w", n, err)
		}
	}
	if err := tw.Close(); err != nil {
		return nil, fmt.Errorf("close tar: %w", err)
	}
	if err := gz.Close(); err != nil {
		return nil, fmt.Errorf("close gzip: %w", err)
	}
	return buf.Bytes(), nil
}
