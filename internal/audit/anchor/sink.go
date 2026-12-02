package anchor

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strings"

	"github.com/lukassto/zaslon/internal/audit"
)

// Runner starts an external program with stdin and returns its stdout. The
// composition root supplies the real one, tests a fake.
type Runner interface {
	Run(ctx context.Context, name string, args []string, stdin []byte) ([]byte, error)
}

// FS is the file access of the anchor store.
type FS interface {
	ReadFile(name string) ([]byte, error)
	WriteFile(name string, data []byte, perm fs.FileMode) error
}

// Sink receives a finished anchor and puts it where the writer of the audit
// log cannot rewrite it.
type Sink interface {
	Put(ctx context.Context, a Anchor) error
}

// FileStore keeps anchors, one JSON line each, in a file. Put to a file in a
// root-owned directory is the strong sink: the agent cannot append to it.
type FileStore struct {
	FS   FS
	Path string
	Mode fs.FileMode
}

// Load returns every anchor of the file in order. A missing file holds none.
// A line that is not a valid anchor is an error, so a damaged store is never
// read as a shorter one.
func (s FileStore) Load() ([]Anchor, error) {
	raw, err := s.FS.ReadFile(s.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read anchors: %w", err)
	}
	return ParseAll(raw)
}

// ParseAll decodes a file of anchor lines.
func ParseAll(raw []byte) ([]Anchor, error) {
	var out []Anchor
	for i, line := range bytes.Split(raw, []byte{'\n'}) {
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		a, err := Parse(line)
		if err != nil {
			return nil, fmt.Errorf("anchor %d: %w", i+1, err)
		}
		out = append(out, a)
	}
	return out, nil
}

// PrevHash returns the hash the next anchor of this store must carry.
func (s FileStore) PrevHash() (string, error) {
	all, err := s.Load()
	if err != nil || len(all) == 0 {
		return audit.Genesis, err
	}
	return all[len(all)-1].Hash, nil
}

// Put appends the anchor. It refuses one whose Prev is not the last anchor of
// the file, so two writers cannot fork the history.
func (s FileStore) Put(_ context.Context, a Anchor) error {
	raw, err := s.FS.ReadFile(s.Path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("read anchors: %w", err)
	}
	prev, err := s.PrevHash()
	if err != nil {
		return err
	}
	if a.Prev != prev {
		return errors.New("the anchor does not follow the last anchor of the file")
	}
	if len(raw) > 0 && raw[len(raw)-1] != '\n' {
		raw = append(raw, '\n')
	}
	raw = append(append(raw, a.Line()...), '\n')
	return s.FS.WriteFile(s.Path, raw, s.Mode)
}

// CommandSink pipes the anchor line to the stdin of a user defined shell
// command, for example `logger -t zaslon-anchor`, `git notes add -F -` or a
// call that ships it to a remote host.
type CommandSink struct {
	Run     Runner
	Command string
	// Shell is the program that runs Command with "-c".
	Shell string
}

// Put runs the command with the anchor line on stdin.
func (s CommandSink) Put(ctx context.Context, a Anchor) error {
	if strings.TrimSpace(s.Command) == "" {
		return errors.New("the anchor command is empty")
	}
	if _, err := s.Run.Run(ctx, s.Shell, []string{"-c", s.Command}, append(a.Line(), '\n')); err != nil {
		return fmt.Errorf("anchor command: %w", err)
	}
	return nil
}

// WriterSink prints the anchor, for storage by hand.
type WriterSink struct{ W io.Writer }

// Put writes the anchor line.
func (s WriterSink) Put(_ context.Context, a Anchor) error {
	if _, err := fmt.Fprintf(s.W, "%s\n", a.Line()); err != nil {
		return fmt.Errorf("print anchor: %w", err)
	}
	return nil
}

// Publish sends a to every sink and returns the first error, after trying all.
func Publish(ctx context.Context, a Anchor, sinks ...Sink) error {
	var errs []error
	for _, s := range sinks {
		if err := s.Put(ctx, a); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
