package replay

import (
	"bufio"
	"errors"
	"fmt"
	"io"
)

// lineReader reads lines of bounded size from a stream.
type lineReader struct {
	br      *bufio.Reader
	max     int
	buf     []byte
	tooLong bool
}

// next returns the next line, whether it was too long to keep, and the read
// error. At the end of the stream it returns io.EOF together with a last line
// that had no newline, if any.
func (l *lineReader) next() (line []byte, tooLong bool, err error) {
	l.buf, l.tooLong = l.buf[:0], false
	for {
		chunk, rerr := l.br.ReadSlice('\n')
		l.keep(chunk)
		if errors.Is(rerr, bufio.ErrBufferFull) {
			continue
		}
		return l.buf, l.tooLong, rerr //nolint:wrapcheck // io.EOF is a sentinel the caller compares, scanLines wraps the rest
	}
}

// keep appends a chunk unless the line is already past the limit, in which
// case it is dropped at once, so a huge line never sits in memory.
func (l *lineReader) keep(chunk []byte) {
	if l.tooLong {
		return
	}
	if len(l.buf)+len(chunk) > l.max {
		l.tooLong, l.buf = true, l.buf[:0]
		return
	}
	l.buf = append(l.buf, chunk...)
}

// scanLines calls fn for every line of r, stopping when fn returns false.
// A line longer than maxBytes is skipped without being buffered, and counted
// in the result, so one huge tool result cannot exhaust memory.
func scanLines(r io.Reader, maxBytes int, fn func(line []byte) bool) (skipped int, err error) {
	lr := &lineReader{br: bufio.NewReaderSize(r, 64<<10), max: maxBytes}
	for {
		line, tooLong, rerr := lr.next()
		switch {
		case tooLong:
			skipped++
		case len(line) > 0 && !fn(line):
			return skipped, nil
		}
		if errors.Is(rerr, io.EOF) {
			return skipped, nil
		}
		if rerr != nil {
			return skipped, fmt.Errorf("read transcript: %w", rerr)
		}
	}
}
