package cli

import (
	"encoding/hex"
	"errors"
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/audit/anchor"
)

// anchorCheck is the anchor side of one `audit verify`: it collects, while the
// log is walked, what the anchors need to compare with.
type anchorCheck struct {
	path    string
	anchors []anchor.Anchor
	coll    *anchor.Collector
	loc     *anchor.Locator
	on      bool
}

func (a *anchorCheck) active() bool { return a.on }

func (a *anchorCheck) visit(e audit.Entry) {
	switch {
	case a.coll != nil:
		a.coll.Visit(e)
	case a.loc != nil:
		a.loc.Visit(e)
	}
}

// prepareAnchors reads the --anchor value: the path of an anchor file, or a
// bare head hash when no such file exists.
func (c auditCmd) prepareAnchors(arg string) (*anchorCheck, error) {
	if arg == "" {
		return &anchorCheck{}, nil
	}
	if _, err := c.FS.ReadFile(arg); err != nil && isHexHash(arg) {
		return &anchorCheck{on: true, loc: &anchor.Locator{Hash: strings.ToLower(arg)}}, nil
	}
	store := anchor.FileStore{FS: c.FS, Path: arg}
	all, err := store.Load()
	if err != nil {
		return nil, err
	}
	return &anchorCheck{on: true, path: arg, anchors: all, coll: anchor.NewCollector(all)}, nil
}

func isHexHash(s string) bool {
	b, err := hex.DecodeString(s)
	return err == nil && len(b) == 32
}

// reportAnchors prints the anchor result and returns false when the log does
// not match its anchors.
func (c auditCmd) reportAnchors(a *anchorCheck, pubkeyFile string) bool {
	if a.loc != nil {
		if a.loc.At == 0 {
			c.printf(c.Out, "cli.audit.problem.head_absent", "hash", a.loc.Hash)
			return false
		}
		c.printf(c.Out, "cli.audit.anchor_hash_ok", "hash", a.loc.Hash, "position", a.loc.Position())
		return true
	}
	if len(a.anchors) == 0 {
		c.printf(c.Out, "cli.audit.anchor_none", "path", a.path)
		return false
	}
	pub, err := c.pinnedPub(pubkeyFile)
	if err != nil {
		c.printf(c.Err, "cli.audit.anchor_key_unreadable", "error", err.Error())
		return false
	}
	res := anchor.Check(a.anchors, a.coll, pub)
	if pub == "" {
		c.printf(c.Err, "cli.audit.anchor_unpinned")
	}
	for _, p := range res.Problems {
		c.printProblem(p)
	}
	if !res.OK() {
		return false
	}
	c.printf(c.Out, "cli.audit.anchor_ok", "anchors", itoa(res.Anchors), "signed", itoa(res.Signed), "count", itoa(res.Latest.Count))
	return true
}

func (c auditCmd) printProblem(p anchor.Problem) {
	idx, cnt := itoa(p.Index), itoa(p.Count)
	var text string
	switch p.Code {
	case anchor.ProblemPrevLink:
		text = c.Msg.Text("cli.audit.problem.prev_link", "index", idx)
	case anchor.ProblemCount:
		text = c.Msg.Text("cli.audit.problem.count_order", "index", idx, "count", cnt)
	case anchor.ProblemBadSig:
		text = c.Msg.Text("cli.audit.problem.bad_sig", "index", idx, "count", cnt)
	case anchor.ProblemUnsigned:
		text = c.Msg.Text("cli.audit.problem.unsigned", "index", idx, "count", cnt)
	case anchor.ProblemWrongKey:
		text = c.Msg.Text("cli.audit.problem.wrong_key", "index", idx, "count", cnt)
	case anchor.ProblemShort:
		text = c.Msg.Text("cli.audit.problem.chain_short", "index", idx, "count", cnt)
	case anchor.ProblemHeadChanged:
		text = c.Msg.Text("cli.audit.problem.head_changed", "index", idx, "count", cnt)
	default:
		text = c.Msg.Text("cli.audit.problem.other", "code", p.Code)
	}
	c.line(c.Out, text)
}

// pinnedPub returns the public key anchors must be signed with, in hex, or
// "" when none is pinned. An explicit file wins, then the managed directory
// (which the agent cannot write), then the user config directory.
func (s shared) pinnedPub(explicit string) (string, error) {
	paths := []string{explicit}
	if explicit == "" {
		paths = s.pubPaths()
	}
	for _, p := range paths {
		raw, err := s.FS.ReadFile(p)
		if err == nil {
			return strings.ToLower(strings.TrimSpace(string(raw))), nil
		}
		if explicit != "" || !isNotExist(err) {
			return "", err
		}
	}
	return "", nil
}

func isNotExist(err error) bool { return err != nil && errors.Is(err, fs.ErrNotExist) }

func (s shared) pubPaths() []string {
	cfg := s.anchorConfig()
	var out []string
	if s.Platform.ManagedConfig != "" {
		out = append(out, filepath.Join(filepath.Dir(s.Platform.ManagedConfig), cfg.Files.Public))
	}
	return append(out, filepath.Join(s.Platform.ConfigDir, configFolder, cfg.Files.Public))
}
