package untrusted

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/lukassto/zaslon/internal/decode"
)

// Scanner scans text with one validated set of patterns. It holds no mutable
// state, so one Scanner may be shared by goroutines.
type Scanner struct {
	comment      *regexp.Regexp
	instructions []*regexp.Regexp
	image, blob  *regexp.Regexp
	inv          invisibleSet
	codes        codeFormat
	kinds        map[Kind]kindSpec
	esc          escapeFormat
	dec          *decode.Decoder
}

// escapeFormat frames the code point of a replaced character.
type escapeFormat struct{ prefix, suffix string }

// New validates cfg and compiles it. Every expression and every code point
// range is checked here, so a Scanner never fails while scanning.
func New(cfg Config) (*Scanner, error) {
	s := &Scanner{}
	if err := s.compilePatterns(cfg); err != nil {
		return nil, err
	}
	inv, err := newInvisibleSet(cfg)
	if err != nil {
		return nil, err
	}
	s.inv = inv
	if err := s.setCodes(cfg); err != nil {
		return nil, err
	}
	if cfg.Escape.Prefix == "" || cfg.Escape.Suffix == "" {
		return nil, fail("escape_invalid")
	}
	s.esc = escapeFormat{cfg.Escape.Prefix, cfg.Escape.Suffix}
	if s.dec, err = decode.Default(); err != nil {
		return nil, err
	}
	return s, s.setKinds(cfg)
}

func (s *Scanner) compilePatterns(cfg Config) error {
	var err error
	if s.comment, err = compile("comment", cfg.Comment); err != nil {
		return err
	}
	if s.comment.NumSubexp() != 1 {
		return fail("pattern_group", "name", "comment")
	}
	if len(cfg.Instructions) == 0 {
		return fail("no_instructions")
	}
	for i, p := range cfg.Instructions {
		re, err := compile("instructions #"+strconv.Itoa(i+1), p)
		if err != nil {
			return err
		}
		s.instructions = append(s.instructions, re)
	}
	if s.image, err = compileThreshold("image", cfg.Image); err != nil {
		return err
	}
	s.blob, err = compileThreshold("blob", cfg.Blob)
	return err
}

func compile(name, pattern string) (*regexp.Regexp, error) {
	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil, fail("pattern_invalid", "name", name, "detail", err.Error())
	}
	return re, nil
}

func compileThreshold(name string, p Pattern) (*regexp.Regexp, error) {
	if p.Min < 1 {
		return nil, fail("threshold_invalid", "name", name)
	}
	return compile(name, strings.ReplaceAll(p.Pattern, "{min}", strconv.Itoa(p.Min)))
}
