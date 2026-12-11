package audit

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"path/filepath"
	"strconv"
)

// ErrDiverged means a log is no longer the one a [Resume] position was taken
// from: it is shorter, or its next entry does not continue the last one read.
// A reader that keeps a cache starts over from the whole chain.
var ErrDiverged = errors.New("audit: the log does not continue the saved position")

// Resume is a position in one log file. Offset counts the bytes of complete
// lines that were read, and LastHash is the hash of the entry that ends there.
// The zero value is the start of the file.
type Resume struct {
	Offset   int64  `json:"offset"`
	LastHash string `json:"last_hash"`
}

// ScanFrom reads the log file at path from the position at, checks each line
// like [Config.ScanFile] does, and hands every new entry to fn. It does not
// read rotated files. The first entry has to continue at.LastHash, so a log
// that was replaced, truncated or rewritten gives [ErrDiverged] and never a
// partly wrong answer. A final line without a newline is left for the next
// call, because the writer may not be done with it.
func (c Config) ScanFrom(fsys FS, path string, at Resume, fn func(Entry)) (Resume, error) {
	rc, err := fsys.Open(path)
	if err != nil {
		return at, err
	}
	defer func() { _ = rc.Close() }()
	if err := seekTo(rc, at.Offset); err != nil {
		return at, err
	}
	br := bufio.NewReaderSize(rc, c.Limits.MaxLine+2)
	pos := at
	for {
		line, rerr := br.ReadSlice('\n')
		if errors.Is(rerr, bufio.ErrBufferFull) {
			return at, fail("line_too_long", "max", strconv.Itoa(c.Limits.MaxLine))
		}
		if rerr != nil && !errors.Is(rerr, io.EOF) {
			return at, wrap("read_log", rerr)
		}
		if rerr != nil || len(line) == 0 { // end of file, or a line the writer has not finished
			return pos, nil
		}
		e, perr := parseLine(line[:len(line)-1], c.Genesis.Length)
		if perr != nil {
			return at, perr
		}
		if pos.LastHash != "" && e.Prev != pos.LastHash {
			return at, ErrDiverged
		}
		pos = Resume{Offset: pos.Offset + int64(len(line)), LastHash: e.Hash}
		if fn != nil {
			fn(e)
		}
	}
}

// seekTo moves to offset, or reports a log that is shorter than that.
func seekTo(r io.Reader, offset int64) error {
	if offset == 0 {
		return nil
	}
	if sk, ok := r.(io.Seeker); ok {
		size, err := sk.Seek(0, io.SeekEnd)
		if err != nil {
			return wrap("read_log", err)
		}
		if size < offset {
			return ErrDiverged
		}
		if _, err := sk.Seek(offset, io.SeekStart); err != nil {
			return wrap("read_log", err)
		}
		return nil
	}
	n, err := io.CopyN(io.Discard, r, offset)
	if err != nil && n < offset {
		return ErrDiverged
	}
	return nil
}

// ScanFrom reads the log at path from the position at with the embedded
// configuration and the real file system, see [Config.ScanFrom].
func ScanFrom(path string, at Resume, fn func(Entry)) (Resume, error) {
	cfg, err := DefaultConfig()
	if err != nil {
		return at, err
	}
	return cfg.ScanFrom(sysFS{}, path, at, fn)
}

// ScanChainFrom reads the rotated files of the log at path, oldest first, and
// then the live log, like [Scan]. It stops with an error at the first broken
// line instead of reporting it, because a caller that keeps a cache must not
// keep a partial picture. It returns the position at the end of the live log,
// so that [ScanFrom] can continue there.
func ScanChainFrom(path string, fn func(Entry)) (Resume, error) {
	cfg, err := DefaultConfig()
	if err != nil {
		return Resume{}, err
	}
	rotated, err := cfg.RotatedFiles(path)
	if err != nil {
		return Resume{}, err
	}
	for _, f := range rotated {
		rep, err := cfg.ScanFile(sysFS{}, f, fn)
		if err != nil {
			return Resume{}, err
		}
		if !rep.OK {
			return Resume{}, fail("broken_across_files", "previous", f)
		}
	}
	return cfg.ScanFrom(sysFS{}, path, Resume{}, fn)
}

// RotatedNames returns the base names of the files rotation kept aside for the
// log at path, oldest first.
func RotatedNames(path string) ([]string, error) {
	cfg, err := DefaultConfig()
	if err != nil {
		return nil, err
	}
	files, err := cfg.RotatedFiles(path)
	if err != nil {
		return nil, err
	}
	out := make([]string, len(files))
	for i, f := range files {
		out[i] = filepath.Base(f)
	}
	return out, nil
}

// ScanLoose reads the rotated files and the log at path like [Scan], but
// decodes each line only. It does not check the hash of an entry or the chain,
// and it skips a line that does not decode, so it is several times faster.
// Use it to look something up in the log. Never use it to decide whether the
// log is intact: that is [Verify].
func ScanLoose(path string, fn func(Entry)) error {
	cfg, err := DefaultConfig()
	if err != nil {
		return err
	}
	rotated, err := cfg.RotatedFiles(path)
	if err != nil {
		return err
	}
	for _, f := range append(rotated, path) {
		if err := cfg.scanLooseFile(f, fn); err != nil {
			return err
		}
	}
	return nil
}

func (c Config) scanLooseFile(path string, fn func(Entry)) error {
	rc, err := sysFS{}.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = rc.Close() }()
	br := bufio.NewReaderSize(rc, c.Limits.MaxLine+2)
	for {
		line, rerr := br.ReadSlice('\n')
		if errors.Is(rerr, bufio.ErrBufferFull) {
			return fail("line_too_long", "max", strconv.Itoa(c.Limits.MaxLine))
		}
		if rerr != nil && !errors.Is(rerr, io.EOF) {
			return wrap("read_log", rerr)
		}
		var e Entry
		if len(line) > 0 && json.Unmarshal(line, &e) == nil && e.Version == FormatVersion {
			fn(e)
		}
		if rerr != nil {
			return nil
		}
	}
}
