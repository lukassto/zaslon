package audit

import (
	"bytes"
	"strconv"
)

// tail is the last window of a log file.
type tail struct {
	data     []byte
	size     int64
	window   int64
	complete bool // the window reaches back to the start of the file
}

// headStep is the result of looking at one window: either the hash, or a
// request for a larger window.
type headStep struct {
	hash     string
	needMore bool
}

// readHead returns the hash of the last complete entry, or the genesis value
// for an empty file. A final line without newline is a torn write: with repair
// set it is cut off (or completed with a newline when it is a whole valid
// entry), without it the line is ignored. Anything else that does not parse is
// [ErrCorrupt], because extending a damaged chain would hide the damage.
func (l *Log) readHead(f File, repair bool) (string, error) {
	fi, err := f.Stat()
	if err != nil {
		return "", wrap("stat_log", err)
	}
	limit := int64(l.cfg.Limits.MaxLine) + 2
	for window := int64(l.cfg.Limits.TailWindow); ; window = min(window*2, limit) {
		t, err := readTail(f, fi.Size(), window)
		if err != nil {
			return "", err
		}
		step, err := l.look(f, t, repair, limit)
		if err != nil || !step.needMore {
			return step.hash, err
		}
	}
}

func readTail(f File, size, window int64) (tail, error) {
	window = min(window, size)
	buf := make([]byte, window)
	if _, err := f.ReadAt(buf, size-window); err != nil {
		return tail{}, wrap("read_tail", err)
	}
	return tail{data: buf, size: size, window: window, complete: window == size}, nil
}

// grow asks for a larger window, or reports the line as too long once the
// window cannot grow any further.
func (l *Log) grow(t tail, limit int64) (headStep, error) {
	if t.window < limit {
		return headStep{needMore: true}, nil
	}
	return headStep{}, corrupt("final_too_long", "max", strconv.Itoa(l.cfg.Limits.MaxLine))
}

func (l *Log) look(f File, t tail, repair bool, limit int64) (headStep, error) {
	if len(t.data) > 0 && t.data[len(t.data)-1] != '\n' {
		return l.torn(f, t, repair, limit)
	}
	return l.lastLine(t, limit)
}

// torn handles a final line without newline.
func (l *Log) torn(f File, t tail, repair bool, limit int64) (headStep, error) {
	cut := bytes.LastIndexByte(t.data, '\n') + 1
	if cut == 0 && !t.complete {
		return l.grow(t, limit)
	}
	frag := t.data[cut:]
	if _, err := l.parseLine(frag); err == nil {
		if repair {
			return l.repaired(f, func() error { _, err := f.Write([]byte{'\n'}); return wrap("complete_torn", err) })
		}
		t.data = append(append([]byte(nil), t.data...), '\n')
		return l.lastLine(t, limit)
	}
	if repair {
		return l.repaired(f, func() error { return wrap("drop_torn", f.Truncate(t.size-int64(len(frag)))) })
	}
	t.data = t.data[:cut]
	return l.lastLine(t, limit)
}

// repaired runs a repair of the file and then reads the head again without repairing.
func (l *Log) repaired(f File, repair func() error) (headStep, error) {
	if err := repair(); err != nil {
		return headStep{}, err
	}
	h, err := l.readHead(f, false)
	return headStep{hash: h}, err
}

// lastLine parses the last complete line of the window.
func (l *Log) lastLine(t tail, limit int64) (headStep, error) {
	if len(t.data) == 0 {
		if !t.complete {
			return l.grow(t, limit)
		}
		return headStep{hash: l.cfg.GenesisValue()}, nil
	}
	body := t.data[:len(t.data)-1]
	start := bytes.LastIndexByte(body, '\n') + 1
	if start == 0 && !t.complete {
		return l.grow(t, limit)
	}
	e, err := l.parseLine(body[start:])
	if err != nil {
		return headStep{}, corrupt("last_line", "detail", err.Error())
	}
	return headStep{hash: e.Hash}, nil
}
