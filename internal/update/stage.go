package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"path/filepath"
)

// stage is a private directory next to the target where downloads and the
// new binary live until they are verified and moved.
type stage struct {
	fs  FS
	src Downloader
	dir string
}

// newStage creates the private directory. Failing here is also the writability
// probe of the target directory.
func newStage(fsys FS, src Downloader, targetDir, pattern string) (*stage, error) {
	dir, err := fsys.MkdirTemp(targetDir, pattern)
	if err != nil {
		return nil, newErr(ErrTargetNotWritable, "error.target_not_writable", "dir", targetDir)
	}
	return &stage{fs: fsys, src: src, dir: dir}, nil
}

func (s *stage) path(name string) string { return filepath.Join(s.dir, name) }

func (s *stage) cleanup() { _ = s.fs.RemoveAll(s.dir) }

// download stores the asset under its own name and returns the SHA-256 of the
// bytes that were stored, computed while they were written.
// A non-nil progress also receives every byte, for the progress bar.
func (s *stage) download(ctx context.Context, a Asset, limit int64, progress io.Writer) (string, error) {
	w, err := s.fs.Create(s.path(a.Name), stagedPerm)
	if err != nil {
		return "", newErr(err, "error.stage_failed")
	}
	h := sha256.New()
	sinks := []io.Writer{w, h}
	if progress != nil {
		sinks = append(sinks, progress)
	}
	derr := s.src.Download(ctx, a.URL, io.MultiWriter(sinks...), limit)
	cerr := w.Close()
	if derr != nil {
		return "", derr
	}
	if cerr != nil {
		return "", newErr(cerr, "error.stage_failed")
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// extract writes the binary of the archive to a new file in the stage.
func (s *stage) extract(x Extractor, archive, binaryName string) (string, error) {
	info, err := s.fs.Stat(s.path(archive))
	if err != nil {
		return "", newErr(err, "error.stage_failed")
	}
	src, err := s.fs.Open(s.path(archive))
	if err != nil {
		return "", newErr(err, "error.stage_failed")
	}
	defer func() { _ = src.Close() }()
	out := s.path(binaryName)
	w, err := s.fs.Create(out, stagedPerm)
	if err != nil {
		return "", newErr(err, "error.stage_failed")
	}
	xerr := x.Extract(w, src, info.Size())
	cerr := w.Close()
	if xerr != nil {
		return "", xerr
	}
	if cerr != nil {
		return "", newErr(cerr, "error.stage_failed")
	}
	return out, nil
}
