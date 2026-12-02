package decode

import (
	"fmt"
	"slices"
	"unicode"
	"unicode/utf8"
)

// Variant is one decoded form of a span of the text.
type Variant struct {
	// Start and End delimit the span of the original text the variant came
	// from, End exclusive. For a nested decode they delimit the outermost span.
	Start, End int
	// Text is the decoded text.
	Text string
	// Codecs names the decoders applied, outermost first.
	Codecs []string
}

// emitFunc receives one decoded span. It returns false to stop the decoder.
type emitFunc func(start, end int, val string) bool

type codec struct {
	name string
	run  func(text string, emit emitFunc)
}

// Decoder holds compiled decoders and their limits. It has no mutable state,
// so one Decoder may be shared by goroutines.
type Decoder struct {
	cfg    Config
	codecs []codec
}

// New validates cfg and compiles the decoders it names.
func New(cfg Config) (*Decoder, error) {
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	d := &Decoder{cfg: cfg}
	builders := d.builders()
	for _, name := range cfg.Codecs {
		build, ok := builders[name]
		if !ok {
			return nil, fmt.Errorf("decode data: unknown codec %q", name)
		}
		c, err := build()
		if err != nil {
			return nil, err
		}
		d.codecs = append(d.codecs, codec{name, c})
	}
	return d, nil
}

// Default builds a Decoder from the embedded data.
func Default() (*Decoder, error) {
	cfg, err := DefaultConfig()
	if err != nil {
		return nil, err
	}
	return New(cfg)
}

// budget is the mutable part of one Walk call.
type budget struct {
	attempts, bytes int
}

// Walk decodes the leading max_scan bytes of text and hands every variant that
// looks like text to visit. When visit returns true the variant counts as
// handled and is not decoded further. The order is fixed: codecs in the order
// of the data file, spans in text order, a variant before its own decodings.
func (d *Decoder) Walk(text string, visit func(Variant) bool) {
	if len(text) > d.cfg.MaxScan {
		text = text[:d.cfg.MaxScan]
	}
	b := budget{attempts: d.cfg.MaxAttempts, bytes: d.cfg.MaxDecodedBytes}
	d.walk(frame{text: text, visit: visit, b: &b})
}

// frame is the state of one level of decoding.
type frame struct {
	text  string
	depth int
	chain []string
	outer [2]int
	visit func(Variant) bool
	b     *budget
}

func (b *budget) exhausted() bool { return b.attempts <= 0 || b.bytes <= 0 }

func (d *Decoder) walk(f frame) {
	for _, c := range d.codecs {
		if f.b.exhausted() {
			return
		}
		c.run(f.text, func(start, end int, val string) bool { return d.accept(f, c.name, start, end, val) })
	}
}

// accept handles one decoded span. It returns false when the budget is used up.
func (d *Decoder) accept(f frame, name string, start, end int, val string) bool {
	if f.b.exhausted() {
		return false
	}
	f.b.attempts--
	if end-start > d.cfg.MaxSpan || val == f.text[start:end] || !d.texty(val) {
		return true
	}
	f.b.bytes -= len(val)
	span := f.outer
	if f.depth == 0 {
		span = [2]int{start, end}
	}
	chain := append(append([]string(nil), f.chain...), name)
	if f.visit(Variant{Start: span[0], End: span[1], Text: val, Codecs: chain}) {
		return true
	}
	if f.depth+1 < d.cfg.MaxDepth && !slices.Contains(d.cfg.Terminal, name) {
		d.walk(frame{text: val, depth: f.depth + 1, chain: chain, outer: span, visit: f.visit, b: f.b})
	}
	return true
}

// texty reports whether enough of s is printable to be worth scanning.
func (d *Decoder) texty(s string) bool {
	if s == "" {
		return false
	}
	printable, total := 0, 0
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		i += n
		total++
		if r != utf8.RuneError && (unicode.IsPrint(r) || r == '\n' || r == '\t' || r == '\r') {
			printable++
		}
	}
	return float64(printable) >= d.cfg.MinPrintable*float64(total)
}
