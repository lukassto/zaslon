package banner

import (
	"io"
	"strconv"
	"time"
)

// animate sweeps a signal coloured scan line across the wordmark while the
// gate is closed, then the leaf slides open and the finished banner stays.
// Write errors are ignored: the banner is decoration and must never stop the command.
func (t *theme) animate(w io.Writer, m Mode, version string, sleep func(time.Duration)) {
	closed := t.layout(version, 0)
	width := len(closed[0])
	up := t.ansi.Up.Prefix + strconv.Itoa(t.height) + t.ansi.Up.Suffix
	_, _ = io.WriteString(w, t.ansi.HideCursor)
	defer func() { _, _ = io.WriteString(w, t.ansi.ShowCursor) }()
	for scan := t.wordX() - 1; scan < width; scan += t.step {
		_, _ = io.WriteString(w, t.render(closed, m, scan))
		sleep(t.scanDelay)
		_, _ = io.WriteString(w, up)
	}
	_, _ = io.WriteString(w, t.render(closed, m, width+1))
	sleep(t.settleDelay)
	_, _ = io.WriteString(w, up)
	_, _ = io.WriteString(w, t.render(t.layout(version, 1), m, width+1))
}
