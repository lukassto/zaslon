package cli

import (
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/lukassto/zaslon/internal/app"
	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/config"
	"github.com/lukassto/zaslon/internal/taint"
	"github.com/lukassto/zaslon/internal/taint/held"
	"github.com/lukassto/zaslon/internal/version"
)

// eventTaintRelease is the audit event of a release by the owner.
const eventTaintRelease = "taint_release"

// heldCall is a call that taint held back, found in the record of a session.
type heldCall struct {
	session string
	id      string
	entry   held.Entry
}

// release is `zaslon taint release ID`: it allows the one call that taint held
// back and that the denial named. The next call of that session with the same
// input passes once within taint.release_window. The session stays tainted.
// Like `taint clear` it refuses in an agent session and asks on the terminal.
func (c taintCmd) release(args []string) int {
	fs := c.newFlags("taint release")
	if done, code := c.parse(fs, args, "cli.usage.taint"); done {
		return code
	}
	if fs.NArg() != 1 {
		return c.usageError("cli.usage.taint", c.Msg.Text("cli.taint.release_need_id"))
	}
	if c.refuseAgent("taint release", c.guardConfig()) {
		return ExitFail
	}
	res, err := c.resolve(nil)
	if err != nil {
		return c.fail(err)
	}
	store, code := c.openStore()
	if store == nil {
		return code
	}
	hc, err := c.findHeld(store, res.Config, fs.Arg(0))
	if err != nil {
		return c.fail(err)
	}
	return c.releaseCall(store, res.Config, hc)
}

// findHeld returns the one held call whose id starts with ref. A ref that is
// too short or not hexadecimal, no match and several matches are errors.
func (c taintCmd) findHeld(store *taint.Store, cfg config.Config, ref string) (heldCall, error) {
	ref = strings.ToLower(ref)
	if len(ref) < store.MinPrefix() || strings.Trim(ref, "0123456789abcdef") != "" {
		return heldCall{}, errors.New(c.Msg.Text("cli.taint.release_need_id"))
	}
	files, err := store.Sidecars(held.Suffix)
	if err != nil {
		return heldCall{}, err
	}
	window := cfg.HeldCallWindow()
	found := matchHeld(files, ref, c.Now(), window)
	switch len(found) {
	case 0:
		return heldCall{}, errors.New(c.Msg.Text("cli.taint.release_none", "id", ref, "window", humanDuration(window)))
	case 1:
		return found[0], nil
	}
	slices.SortFunc(found, func(a, b heldCall) int { return int(b.entry.At - a.entry.At) })
	lines := make([]string, len(found))
	for i, f := range found {
		lines[i] = c.heldLine(f)
	}
	return heldCall{}, errors.New(c.Msg.Text("cli.taint.release_ambiguous", "count", itoa(len(found)), "matches", strings.Join(lines, "\n")))
}

// matchHeld lists the live held calls whose id starts with ref. A record that
// cannot be read has no call to offer.
func matchHeld(files []taint.Sidecar, ref string, now time.Time, window time.Duration) []heldCall {
	var found []heldCall
	for _, f := range files {
		rec, err := held.Parse(f.Data)
		if err != nil {
			continue
		}
		for _, e := range rec.Entries {
			if id := held.ID(f.ID, e.Hash); e.Live(now, window) && strings.HasPrefix(id, ref) {
				found = append(found, heldCall{session: f.ID, id: id, entry: e})
			}
		}
	}
	return found
}

func (c taintCmd) heldLine(f heldCall) string {
	return c.Msg.Text("cli.taint.release_match", "id", f.id[:shortID], "tool", f.entry.Tool, "rule", f.entry.Rule,
		"age", humanDuration(max(c.Now().Sub(time.Unix(f.entry.At, 0)), 0)), "session", f.session[:shortID])
}

// releaseCall asks the person on the terminal, writes the audit entry and
// then the release. The audit entry comes first, so a release that cannot be
// recorded is never given.
func (c taintCmd) releaseCall(store *taint.Store, cfg config.Config, hc heldCall) int {
	window := cfg.ReleaseWindow()
	question := c.Msg.Text("cli.taint.release_question", "tool", hc.entry.Tool, "rule", hc.entry.Rule,
		"age", humanDuration(max(c.Now().Sub(time.Unix(hc.entry.At, 0)), 0)), "session", hc.session[:shortID],
		"id", hc.id[:app.ShortReleaseID], "window", humanDuration(window))
	if !c.confirmWith("taint release", question) {
		return ExitFail
	}
	sink := c.openAudit(cfg)
	if sink == nil {
		c.printf(c.Err, "cli.taint.release_audit_off")
		return ExitFail
	}
	if err := sink.Append(audit.Entry{
		Version: 1, Event: eventTaintRelease, Tool: hc.entry.Tool, Rule: hc.entry.Rule, Reason: confirmedByCLI,
		InputSHA256: hc.entry.Hash, Approval: hc.id[:app.ShortReleaseID], Preview: "session " + hc.session[:shortID],
		ZaslonVersion: version.Version,
	}); err != nil {
		return c.fail(err)
	}
	now := c.Now()
	err := store.UpdateSidecarByID(hc.session, held.Suffix, func(old []byte) ([]byte, error) {
		rec, err := held.Parse(old)
		if err != nil {
			return nil, err
		}
		next, ok := rec.Release(now, cfg.HeldCallWindow(), hc.entry.Hash, now.Add(window))
		if !ok {
			return nil, errors.New(c.Msg.Text("cli.taint.release_none", "id", hc.id[:app.ShortReleaseID], "window", humanDuration(cfg.HeldCallWindow())))
		}
		return next.Encode()
	})
	if err != nil {
		return c.fail(err)
	}
	c.printf(c.Out, "cli.taint.release_done", "id", hc.id[:app.ShortReleaseID], "window", humanDuration(window))
	return ExitOK
}
