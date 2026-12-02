package update

import (
	"archive/zip"
	"io"
)

type zipExtractor struct {
	name string
	lim  ExtractLimits
}

// Extract implements Extractor. Directory entries are ignored, symlinks and
// any other non-regular entry are refused. Declared sizes are only a first
// check, the real read is capped again.
func (x zipExtractor) Extract(dst io.Writer, src io.ReaderAt, size int64) error {
	zr, err := zip.NewReader(src, size)
	if err != nil {
		return unsafeArchive("not a zip archive")
	}
	if len(zr.File) > x.lim.Entries {
		return unsafeArchive("too many entries")
	}
	var bin *zip.File
	for _, f := range zr.File {
		isBin, err := x.classify(f)
		if err != nil {
			return err
		}
		if !isBin {
			continue
		}
		if bin != nil {
			return unsafeArchive("binary appears twice")
		}
		bin = f
	}
	if bin == nil {
		return newErr(ErrBinaryMissing, "error.binary_missing", "name", x.name)
	}
	rc, err := bin.Open()
	if err != nil {
		return unsafeArchive("entry cannot be opened")
	}
	defer func() { _ = rc.Close() }()
	return copyBinary(dst, rc, x.lim.BinaryBytes)
}

func (x zipExtractor) classify(f *zip.File) (bool, error) {
	name, ok := cleanEntryName(f.Name)
	if !ok {
		return false, unsafeArchive("entry name is not a plain relative path")
	}
	mode := f.Mode()
	switch {
	case mode.IsDir():
		return false, nil
	case !mode.IsRegular():
		return false, unsafeArchive("entry is not a regular file or directory")
	case f.UncompressedSize64 > uint64(x.lim.BinaryBytes): //nolint:gosec // BinaryBytes is validated positive.
		return false, newErr(ErrTooLarge, "error.archive_too_large")
	}
	return name == x.name, nil
}
