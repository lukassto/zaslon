package cli

import (
	"errors"
	"io/fs"
	"time"

	"github.com/lukassto/zaslon/internal/approval"
	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/config"
	"github.com/lukassto/zaslon/internal/learn"
	"github.com/lukassto/zaslon/internal/notify"
	"github.com/lukassto/zaslon/internal/notifydigest"
)

// digestSource reads the audit log, the approvals and the learn suggestions
// when a digest is built, and not before: a flush that has no digest to send
// opens none of them. Everything is read only.
func (c notifyCmd) digestSource(cfg notify.Config, rc config.Config) notify.DigestSource {
	return func(end time.Time) (notify.DigestData, error) {
		entries, err := c.digestEntries(rc)
		if err != nil {
			return notify.DigestData{}, err
		}
		in := notifydigest.Input{Entries: entries, End: end}
		in.Approvals = c.digestApprovals(rc)
		in.Suggestions = c.digestSuggestions(rc, entries)
		return notifydigest.Build(cfg, in), nil
	}
}

// digestEntries reads the audit log. A log that does not exist yet is an empty
// week, not an error: a digest of nothing is still true.
func (c notifyCmd) digestEntries(rc config.Config) ([]audit.Entry, error) {
	path, err := c.auditPath(rc)
	if err != nil {
		return nil, err
	}
	var entries []audit.Entry
	_, err = audit.Scan(path, func(e audit.Entry) { entries = append(entries, e) })
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	return entries, nil
}

// digestApprovals lists the approvals. A file that cannot be read counts as
// none, the way the release announcements treat it.
func (c notifyCmd) digestApprovals(rc config.Config) []approval.Approval {
	ac, err := c.approvalConfig()
	if err != nil {
		return nil
	}
	store, err := c.approvalStore(rc, ac)
	if err != nil {
		return nil
	}
	list, err := store.List()
	if err != nil {
		return nil
	}
	return list
}

// digestSuggestions counts the learn suggestions that no dismissal hides.
func (c notifyCmd) digestSuggestions(rc config.Config, entries []audit.Entry) int {
	lc, err := learn.DefaultConfig()
	if err != nil {
		return 0
	}
	ac, err := c.approvalConfig()
	if err != nil {
		return 0
	}
	res := learn.Suggest(learn.Tally(entries, lc, ac, c.Now()), lc, ac)
	return len(learnCmd(c).visible(rc, analysis{lc: lc, ac: ac, result: res}))
}

// digest is `zaslon notify digest --preview`: it prints the text of the digest
// for the last days and sends nothing. It needs no notify.yml, so a person can
// look at it before setting a channel up.
func (c notifyCmd) digest(args []string) int {
	if len(args) != 1 || args[0] != "--preview" {
		return c.usageError("cli.usage.notify", "")
	}
	res, err := c.resolve(nil)
	if err != nil {
		return c.fail(err)
	}
	cfg, err := notify.DefaultConfig()
	if err != nil {
		return c.fail(err)
	}
	texts, err := notify.DefaultTexts()
	if err != nil {
		return c.fail(err)
	}
	now := c.Now()
	d, err := c.digestSource(cfg, res.Config)(now)
	if err != nil {
		return c.fail(err)
	}
	c.line(c.Out, texts.RenderDigest(d, notify.NewFields(cfg), now, cfg.TimeLayout).Text())
	return ExitOK
}
