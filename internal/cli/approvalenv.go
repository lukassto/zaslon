package cli

import (
	"path/filepath"

	"github.com/lukassto/zaslon/internal/app"
	"github.com/lukassto/zaslon/internal/approval"
	"github.com/lukassto/zaslon/internal/config"
)

// approvalConfig loads the embedded limits of approvals.
func (s shared) approvalConfig() (approval.Config, error) { return approval.DefaultConfig() }

// approvalStore opens the approvals file in the state directory.
func (s shared) approvalStore(c config.Config, ac approval.Config) (*approval.Store, error) {
	dir, err := s.stateDir(c)
	if err != nil {
		return nil, err
	}
	return approval.Open(s.FS, filepath.Join(dir, ac.FileName), ac), nil
}

// hookApprovals wires approvals into the evaluator of the hook. It reads the
// state directory the hook pinned and never an environment variable. Failing
// to load the limits leaves approvals off, which only keeps asks as asks.
func (s shared) hookApprovals(c config.Config) *app.Approvals {
	ac, err := s.approvalConfig()
	if err != nil {
		return nil
	}
	store, err := s.approvalStore(c, ac)
	if err != nil {
		return nil
	}
	wrappers, err := s.wrappers(c)
	if err != nil {
		return nil
	}
	ap := &app.Approvals{
		Config: ac, Source: store, Shaper: approval.NewShaperWith(ac, wrappers), Now: s.Now,
		Remote: func(dir string) string { return approval.RemoteOf(s.FS, dir) },
		Basis:  func() string { return s.rulesBasis(c) },
	}
	if p := s.probation(c, ac, store); p != nil {
		ap.Probation = p
	}
	return ap
}

// probation opens the probation log next to the approvals file. A file system
// that cannot append leaves the approvals unwatched, as they were before.
func (s shared) probation(c config.Config, ac approval.Config, store *approval.Store) *approval.Probation {
	lf, ok := s.FS.(approval.LogFS)
	if !ok {
		return nil
	}
	dir, err := s.stateDir(c)
	if err != nil {
		return nil
	}
	return approval.NewProbation(lf, filepath.Join(dir, ac.Probation.FileName), ac, store)
}

// ttyAnswer asks a yes or no question on the controlling terminal. The
// question goes to /dev/tty and not to stdin, and no flag skips it: stdin is
// under the control of whatever started the process. Without a terminal it
// says so with the command name and returns false.
func (s shared) ttyAnswer(command, promptKey string, kv ...string) bool {
	if s.Tty == nil {
		s.printf(s.Err, "cli.confirm_need_tty", "command", command)
		return false
	}
	tty, err := s.Tty()
	if err != nil {
		s.printf(s.Err, "cli.confirm_need_tty", "command", command)
		return false
	}
	defer func() { _ = tty.Close() }()
	s.printf(s.Out, promptKey, kv...)
	if answer := readLine(tty); answer != "y" && answer != "yes" {
		s.printf(s.Err, "cli.confirm_aborted", "command", command)
		return false
	}
	return true
}
