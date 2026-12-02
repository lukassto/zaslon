package policy

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"sort"
	"strings"

	"github.com/lukassto/zaslon/internal/semver"
)

// Errors of reading and applying a bundle. They are wrapped with a detail, so
// callers match them with errors.Is and print their own wording.
var (
	// ErrBundleInvalid is a damaged or malformed bundle: bad archive, a hash
	// that does not match, a file that is not listed, a pack that does not parse.
	ErrBundleInvalid = errors.New("rules bundle is invalid")
	// ErrBundleSchema is a bundle whose rule format is newer than this binary reads.
	ErrBundleSchema = errors.New("rules bundle has a newer schema than this binary understands")
	// ErrBundleBinary is a bundle for other binary versions than this one.
	ErrBundleBinary = errors.New("rules bundle does not fit this binary version")
	// ErrBundleWeakensGuard is a bundle that makes a guard pack weaker than the built-in one.
	ErrBundleWeakensGuard = errors.New("rules bundle weakens a guard pack")
)

// Manifest describes a bundle. It is the one file that is not hashed, the
// signature of the release covers the whole archive.
type Manifest struct {
	// BundleVersion is the release the rules come from, like 1.4.0.
	BundleVersion string `json:"bundle_version"`
	// Schema is the rule format version, see BundleSettings.Schema.
	Schema int `json:"schema"`
	// MinBinary and MaxBinary bound the binary versions that may use the
	// bundle. MaxBinary is optional.
	MinBinary string `json:"min_binary"`
	MaxBinary string `json:"max_binary,omitempty"`
	// Files maps an archive path to the lower-case hex SHA-256 of its content.
	Files map[string]string `json:"files"`
}

// Bundle is a parsed rules bundle: text that was read as data, never code.
type Bundle struct {
	Manifest Manifest
	// SHA256 is the hash of the archive the bundle was read from.
	SHA256 string

	lists  *ListsFile
	access *AccessFile
	packs  map[string]PackFile
	// guard is the guard pack list of the settings it was read with.
	guard []string
}

// Version returns the bundle version.
func (b *Bundle) Version() string { return b.Manifest.BundleVersion }

// PackNames lists the packs the bundle replaces, sorted.
func (b *Bundle) PackNames() []string {
	out := make([]string, 0, len(b.packs))
	for n := range b.packs {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// ReadBundle reads a gzip compressed tar archive and checks everything that
// can be checked without the engine: the limits, the manifest, every hash, the
// schema and the compatibility with the running binary. A binary version that
// cannot be parsed (a development build) is refused too, because the bounds of
// the manifest cannot be checked against it.
func ReadBundle(raw []byte, binaryVersion string) (*Bundle, error) {
	set, err := LoadBundleSettings()
	if err != nil {
		return nil, err
	}
	if int64(len(raw)) > set.Limits.ArchiveBytes {
		return nil, fmt.Errorf("%w: the archive is larger than %d bytes", ErrBundleInvalid, set.Limits.ArchiveBytes)
	}
	files, err := unpackBundle(raw, set)
	if err != nil {
		return nil, err
	}
	m, err := readManifest(files, set)
	if err != nil {
		return nil, err
	}
	if err := checkCompat(m, set, binaryVersion); err != nil {
		return nil, err
	}
	if err := checkHashes(m, files, set.Manifest); err != nil {
		return nil, err
	}
	sum := sha256.Sum256(raw)
	b := &Bundle{Manifest: m, SHA256: hex.EncodeToString(sum[:]), packs: map[string]PackFile{}, guard: set.GuardPacks}
	if err := b.parse(files, set); err != nil {
		return nil, err
	}
	return b, nil
}

// unpackBundle reads the regular files of the archive. Anything else, a path
// that leaves the archive and a repeated name is an error.
func unpackBundle(raw []byte, set BundleSettings) (map[string][]byte, error) {
	gz, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrBundleInvalid, err)
	}
	defer func() { _ = gz.Close() }()
	budget := set.Limits.UnpackedBytes
	tr := tar.NewReader(io.LimitReader(gz, budget+1))
	files := map[string][]byte{}
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return files, nil
		}
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrBundleInvalid, err)
		}
		if h.Typeflag == tar.TypeDir {
			continue
		}
		name, data, err := readEntry(tr, h, set, files, budget)
		if err != nil {
			return nil, err
		}
		budget -= int64(len(data))
		files[name] = data
	}
}

// readEntry reads one file of the archive within the size limits. budget is
// what is left of the unpacked bytes.
func readEntry(tr *tar.Reader, h *tar.Header, set BundleSettings, have map[string][]byte, budget int64) (string, []byte, error) {
	name, err := entryName(h, set, len(have))
	if err != nil {
		return "", nil, err
	}
	if _, dup := have[name]; dup {
		return "", nil, fmt.Errorf("%w: %s appears twice", ErrBundleInvalid, name)
	}
	data, err := io.ReadAll(io.LimitReader(tr, set.Limits.FileBytes+1))
	if err != nil || int64(len(data)) > set.Limits.FileBytes || int64(len(data)) > budget {
		return "", nil, fmt.Errorf("%w: %s is larger than the limit", ErrBundleInvalid, name)
	}
	return name, data, nil
}

func entryName(h *tar.Header, set BundleSettings, have int) (string, error) {
	name := strings.TrimPrefix(h.Name, "./")
	switch {
	case h.Typeflag != tar.TypeReg:
		return "", fmt.Errorf("%w: %s is not a regular file", ErrBundleInvalid, h.Name)
	case name == "" || path.Clean(name) != name || path.IsAbs(name) || strings.HasPrefix(name, "../"):
		return "", fmt.Errorf("%w: %q is not a plain relative path", ErrBundleInvalid, h.Name)
	case have >= set.Limits.Files:
		return "", fmt.Errorf("%w: more than %d files", ErrBundleInvalid, set.Limits.Files)
	}
	return name, nil
}

func readManifest(files map[string][]byte, set BundleSettings) (Manifest, error) {
	raw, ok := files[set.Manifest]
	if !ok {
		return Manifest{}, fmt.Errorf("%w: %s is missing", ErrBundleInvalid, set.Manifest)
	}
	var m Manifest
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&m); err != nil {
		return Manifest{}, fmt.Errorf("%w: %s: %w", ErrBundleInvalid, set.Manifest, err)
	}
	if _, err := semver.Parse(m.BundleVersion); err != nil {
		return Manifest{}, fmt.Errorf("%w: bundle_version: %w", ErrBundleInvalid, err)
	}
	return m, nil
}

// checkCompat compares the schema and the version bounds with this binary.
func checkCompat(m Manifest, set BundleSettings, binaryVersion string) error {
	if m.Schema > set.Schema {
		return fmt.Errorf("%w: bundle schema %d, this binary reads up to %d", ErrBundleSchema, m.Schema, set.Schema)
	}
	if m.Schema < 1 {
		return fmt.Errorf("%w: schema %d", ErrBundleInvalid, m.Schema)
	}
	bin, err := semver.Parse(binaryVersion)
	if err != nil {
		return fmt.Errorf("%w: this binary reports no release version (%q)", ErrBundleBinary, binaryVersion)
	}
	lo, err := semver.Parse(m.MinBinary)
	if err != nil {
		return fmt.Errorf("%w: min_binary: %w", ErrBundleInvalid, err)
	}
	if bin.Compare(lo) < 0 {
		return fmt.Errorf("%w: needs binary %s or newer, this is %s", ErrBundleBinary, lo, bin)
	}
	if m.MaxBinary == "" {
		return nil
	}
	hi, err := semver.Parse(m.MaxBinary)
	if err != nil {
		return fmt.Errorf("%w: max_binary: %w", ErrBundleInvalid, err)
	}
	if bin.Compare(hi) > 0 {
		return fmt.Errorf("%w: needs binary %s or older, this is %s", ErrBundleBinary, hi, bin)
	}
	return nil
}

// checkHashes requires the listed files and the unpacked ones to be the same
// set with the same content.
func checkHashes(m Manifest, files map[string][]byte, manifest string) error {
	for name, data := range files {
		if name == manifest {
			continue
		}
		want, ok := m.Files[name]
		if !ok {
			return fmt.Errorf("%w: %s is not listed in the manifest", ErrBundleInvalid, name)
		}
		sum := sha256.Sum256(data)
		if hex.EncodeToString(sum[:]) != want {
			return fmt.Errorf("%w: the hash of %s does not match the manifest", ErrBundleInvalid, name)
		}
	}
	for name := range m.Files {
		if _, ok := files[name]; !ok {
			return fmt.Errorf("%w: %s is listed but missing", ErrBundleInvalid, name)
		}
	}
	return nil
}
