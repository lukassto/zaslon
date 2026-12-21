package update

import (
	"bufio"
	"io"
	"slices"
	"strings"
)

// maxAnswerBytes bounds one typed answer.
const maxAnswerBytes = 256

// ReaderPrompter asks on Out and reads the answer from In. Whether In is a
// terminal is decided by the composition root and passed as Terminal, so the
// package needs no terminal library.
type ReaderPrompter struct {
	In         io.Reader
	Out        io.Writer
	Terminal   bool
	YesAnswers []string

	reader *bufio.Reader
}

// NewReaderPrompter builds a prompter with the yes answers of cfg.
func NewReaderPrompter(cfg Config, in io.Reader, out io.Writer, terminal bool) *ReaderPrompter {
	return &ReaderPrompter{In: in, Out: out, Terminal: terminal, YesAnswers: cfg.Confirm.YesAnswers}
}

// Interactive implements Prompter.
func (p *ReaderPrompter) Interactive() bool { return p.Terminal }

// Confirm implements Prompter. End of input and unreadable input mean no, an
// empty line is defaultYes.
func (p *ReaderPrompter) Confirm(question string, defaultYes bool) (bool, error) {
	if p.reader == nil {
		p.reader = bufio.NewReader(p.In)
	}
	_, _ = io.WriteString(p.Out, question+" ")
	line, err := p.reader.ReadString('\n')
	if len(line) > maxAnswerBytes {
		return false, nil
	}
	if err != nil && line == "" {
		return false, nil
	}
	answer := strings.ToLower(strings.TrimSpace(line))
	if answer == "" {
		return defaultYes, nil
	}
	return slices.Contains(p.YesAnswers, answer), nil
}
