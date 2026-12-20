package update

import (
	"fmt"
	"io"
)

// printer writes catalogue texts, one per line.
type printer struct {
	w    io.Writer
	text Messages
}

func (p printer) say(key string, kv ...string) {
	fmt.Fprintln(p.w, p.text.Text(key, kv...))
}

// raw writes already vetted text, such as release notes, without a template.
func (p printer) raw(s string) {
	fmt.Fprintln(p.w, s)
}

func (p printer) blank() { fmt.Fprintln(p.w) }

func (p printer) question(key string, kv ...string) string {
	return p.text.Text(key, kv...)
}
