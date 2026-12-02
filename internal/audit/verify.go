package audit

import (
	"bufio"
	"errors"
	"io"
	"strconv"
)

// Verify walks a log and the files rotation kept aside, see [Config.ScanChain],
// and checks every entry and every link, with the
// embedded configuration and the real file system. A broken chain or a
// malformed line is reported in the [Report], not as an error: the error is
// only for a file that cannot be read. A final line without newline that does
// not parse is tolerated and flagged as [Report.Truncated]. Deleting lines at
// the start or the end of a file cannot be seen from the file alone, see the
// package comment.
func Verify(path string) (Report, error) {
	cfg, err := DefaultConfig()
	if err != nil {
		return Report{}, err
	}
	return cfg.ScanChain(sysFS{}, path, nil)
}

// Verify checks the log file of l, see the package level [Verify].
func (l *Log) Verify() (Report, error) { return l.cfg.VerifyFile(l.deps.FS, l.path) }

// VerifyFile verifies the file at path read through fsys.
func (c Config) VerifyFile(fsys FS, path string) (Report, error) {
	f, err := fsys.Open(path)
	if err != nil {
		return Report{}, err
	}
	defer func() { _ = f.Close() }()
	return c.verify(f, nil)
}

// ScanFile is [Config.VerifyFile] that also hands every valid entry to fn, in
// order. The walk stops at the first broken line like a verification does, so
// fn never sees an entry behind a break.
func (c Config) ScanFile(fsys FS, path string, fn func(Entry)) (Report, error) {
	f, err := fsys.Open(path)
	if err != nil {
		return Report{}, err
	}
	defer func() { _ = f.Close() }()
	return c.verify(f, fn)
}

// Scan reads the rotated files and the log at path with the embedded configuration and the real file system.
func Scan(path string, fn func(Entry)) (Report, error) {
	cfg, err := DefaultConfig()
	if err != nil {
		return Report{}, err
	}
	return cfg.ScanChain(sysFS{}, path, fn)
}

// walker holds the state of one pass over a log.
type walker struct {
	cfg  Config
	rep  Report
	prev string
	fn   func(Entry)
}

func (c Config) verify(r io.Reader, fn func(Entry)) (Report, error) {
	w := &walker{cfg: c, fn: fn}
	br := bufio.NewReaderSize(r, c.Limits.MaxLine+2)
	for n := 1; ; n++ {
		line, err := br.ReadSlice('\n')
		if errors.Is(err, bufio.ErrBufferFull) {
			return broken(w.rep, n, msgs().Format("line_too_long", "max", strconv.Itoa(c.Limits.MaxLine))), nil
		}
		if err != nil && !errors.Is(err, io.EOF) {
			return Report{}, wrap("read_log", err)
		}
		if len(line) == 0 {
			break
		}
		done, rep := w.line(line, err == nil, n)
		if done {
			return rep, nil
		}
		if err != nil { // the final line had no newline
			break
		}
	}
	w.rep.OK = true
	return w.rep, nil
}

// line checks one line. done is true when the walk ends with rep.
func (w *walker) line(line []byte, complete bool, n int) (done bool, rep Report) {
	if complete {
		line = line[:len(line)-1]
	}
	e, err := parseLine(line, w.cfg.Genesis.Length)
	switch {
	case err != nil && !complete:
		w.rep.Truncated, w.rep.OK = true, true
		return true, w.rep
	case err != nil:
		return true, broken(w.rep, n, err.Error())
	case w.prev != "" && e.Prev != w.prev:
		return true, broken(w.rep, n, msgs().Format("broken_chain"))
	}
	if w.prev == "" {
		w.rep.FirstPrev = e.Prev
		w.rep.StartsChain = e.Prev == w.cfg.GenesisValue()
	}
	w.prev = e.Hash
	w.rep.LastHash = e.Hash
	w.rep.Entries++
	w.rep.Truncated = !complete
	if w.fn != nil {
		w.fn(e)
	}
	return false, w.rep
}
