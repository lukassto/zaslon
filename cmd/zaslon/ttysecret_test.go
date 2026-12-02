package main

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
)

type fakeEcho struct {
	err      error
	off      int
	restored int
}

func (f *fakeEcho) Off() (func(), error) {
	if f.err != nil {
		return nil, f.err
	}
	f.off++
	return func() { f.restored++ }, nil
}

func fakeTerminal(input string, e *fakeEcho) (*terminal, *bytes.Buffer) {
	var out bytes.Buffer
	return &terminal{in: io.NopCloser(strings.NewReader(input)), out: &out, echo: e, closeAll: func() {}}, &out
}

func TestReadSecret(t *testing.T) {
	tests := []struct{ name, input, want string }{
		{"unix line ending", "s3cret\n", "s3cret"},
		{"windows line ending", "s3cret\r\n", "s3cret"},
		{"no newline", "s3cret", "s3cret"},
		{"empty", "\n", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := &fakeEcho{}
			term, out := fakeTerminal(tt.input, e)
			got, err := readSecret(term, "Key: ")
			if err != nil || got != tt.want {
				t.Fatalf("got %q, %v", got, err)
			}
			if e.off != 1 || e.restored != 1 {
				t.Errorf("echo off %d, restored %d", e.off, e.restored)
			}
			if !strings.HasPrefix(out.String(), "Key: ") || strings.Contains(out.String(), tt.want+"x") {
				t.Errorf("output %q", out.String())
			}
		})
	}
}

func TestReadSecretRefusesWhenEchoCannotBeSwitched(t *testing.T) {
	boom := errors.New("no console mode")
	term, out := fakeTerminal("s3cret\n", &fakeEcho{err: boom})
	got, err := readSecret(term, "Key: ")
	if !errors.Is(err, boom) || got != "" {
		t.Fatalf("got %q, %v", got, err)
	}
	if out.Len() != 0 {
		t.Errorf("the prompt was shown with echo on: %q", out.String())
	}
}
