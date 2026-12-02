package update

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"io"
)

type tarGzExtractor struct {
	name string
	lim  ExtractLimits
}

// Extract implements Extractor. Only regular files and directories are
// allowed. Symlinks, hard links, devices and FIFOs are refused wherever they
// appear, because an archive that holds them is not one we built.
func (x tarGzExtractor) Extract(dst io.Writer, src io.ReaderAt, size int64) error {
	gz, err := gzip.NewReader(io.NewSectionReader(src, 0, size))
	if err != nil {
		return unsafeArchive("not a gzip stream")
	}
	defer func() { _ = gz.Close() }()
	tr := tar.NewReader(&capReader{r: gz, left: x.lim.BinaryBytes})
	found, err := x.scan(dst, tr)
	if err != nil {
		return err
	}
	if !found {
		return newErr(ErrBinaryMissing, "error.binary_missing", "name", x.name)
	}
	return nil
}

// scan walks every entry, so an unsafe entry after the binary is still caught.
func (x tarGzExtractor) scan(dst io.Writer, tr *tar.Reader) (bool, error) {
	found := false
	for entries := 1; ; entries++ {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return found, nil
		}
		if err != nil {
			return false, unsafeArchiveErr(err)
		}
		if entries > x.lim.Entries {
			return false, unsafeArchive("too many entries")
		}
		isBin, err := x.classify(hdr)
		if err != nil {
			return false, err
		}
		if !isBin {
			continue
		}
		if found {
			return false, unsafeArchive("binary appears twice")
		}
		found = true
		if err := copyBinary(dst, tr, x.lim.BinaryBytes); err != nil {
			return false, err
		}
	}
}

// classify checks one header and reports whether it is the wanted binary.
func (x tarGzExtractor) classify(h *tar.Header) (bool, error) {
	name, ok := cleanEntryName(h.Name)
	if !ok {
		return false, unsafeArchive("entry name is not a plain relative path")
	}
	switch h.Typeflag {
	case tar.TypeDir, tar.TypeXGlobalHeader:
		return false, nil
	case tar.TypeReg:
		if h.Size > x.lim.BinaryBytes {
			return false, newErr(ErrTooLarge, "error.archive_too_large")
		}
		return name == x.name, nil
	}
	return false, unsafeArchive("entry is not a regular file or directory")
}
