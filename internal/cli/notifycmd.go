package cli

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"path/filepath"
	"strings"
	"time"

	"github.com/lukassto/zaslon/internal/approval"
	"github.com/lukassto/zaslon/internal/config"
	"github.com/lukassto/zaslon/internal/notify"
)

// notifyCmd is `zaslon notify`: send what the hook queued, test a channel, show
// the state. It is its own process, never the hook, which is why it may open a
// connection at all.
type notifyCmd struct{ shared }

// Run dispatches the subcommand.
func (c notifyCmd) Run(ctx context.Context, args []string) int {
	if len(args) > 0 && (args[0] == "-h" || args[0] == "--help") {
		c.print(c.Out, "cli.usage.notify")
		return ExitOK
	}
	if len(args) == 0 {
		return c.usageError("cli.usage.notify", "")
	}
	switch args[0] {
	case "flush":
		return c.withSender(ctx, args[1:], c.flush, ExitOK)
	case "status":
		return c.withSender(ctx, args[1:], c.status, ExitOK)
	case "test":
		return c.withSender(ctx, args[1:], c.test, ExitFail)
	case "digest":
		return c.digest(args[1:])
	}
	return c.usageError("cli.usage.notify", "")
}

// notifyJob is one subcommand, run with a sender built from notify.yml.
type notifyJob func(ctx context.Context, sd notify.Sender, args []string, res config.Resolved) int

// withSender loads the configuration, notify.yml and the credentials plumbing
// and runs the job. A missing notify.yml is not an error for flush and status:
// nothing is configured, so nothing is sent. A test has nothing to test then,
// and ends with noFile.
func (c notifyCmd) withSender(ctx context.Context, args []string, job notifyJob, noFile int) int {
	res, err := c.resolve(nil)
	if err != nil {
		return c.fail(err)
	}
	cfg, err := notify.DefaultConfig()
	if err != nil {
		return c.fail(err)
	}
	w := c.Notify
	if w.FS == nil {
		c.print(c.Err, "cli.notify.no_world")
		return ExitFail
	}
	path := c.notifySettingsPath(cfg)
	raw, err := w.FS.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		c.printf(c.Out, "cli.notify.status.none", "path", path)
		return noFile
	}
	if err != nil {
		return c.fail(err)
	}
	set, err := notify.ParseSettings(cfg, raw)
	if err != nil {
		c.printf(c.Err, "cli.notify.bad_settings", "error", err.Error())
		return ExitFail
	}
	sd, err := c.sender(cfg, set, res.Config)
	if err != nil {
		return c.fail(err)
	}
	return job(ctx, sd, args, res)
}

// sender wires the settings to the outbox, the state and the channels.
func (c notifyCmd) sender(cfg notify.Config, set notify.Settings, rc config.Config) (notify.Sender, error) {
	texts, err := notify.DefaultTexts()
	if err != nil {
		return notify.Sender{}, err
	}
	state, err := c.stateDir(rc)
	if err != nil {
		return notify.Sender{}, err
	}
	dir := filepath.Join(state, cfg.Files.Dir)
	w := c.Notify
	deps := notify.Deps{
		Cfg: cfg, Transport: w.Transport, Runner: c.Exec,
		Secrets: notify.Secrets{Cfg: cfg, FS: w.FS, Run: c.Exec, GOOS: c.Platform.GOOS, Home: c.Platform.Home, Modeless: c.Platform.GOOS == "windows"},
	}
	return notify.Sender{
		Cfg: cfg, Settings: set, Texts: texts, Now: c.Now,
		Outbox:   notify.Outbox{FS: w.FS, Dir: filepath.Join(dir, cfg.Files.Outbox), Cfg: cfg, Now: c.Now, Rand: w.Rand},
		State:    notify.StateStore{FS: w.FS, Path: notify.StatePath(cfg, dir), Cfg: cfg},
		LockPath: filepath.Join(dir, cfg.Files.Lock),
		Channel:  func(_ string, spec notify.ChannelSpec) (notify.Channel, error) { return notify.Build(spec, deps) },
		Digest:   c.digestSource(cfg, rc),
	}, nil
}

func (c notifyCmd) flush(ctx context.Context, sd notify.Sender, args []string, res config.Resolved) int {
	if len(args) > 0 {
		return c.usageError("cli.usage.notify", "")
	}
	rep, err := sd.Flush(ctx, c.releaseAnnouncements(sd, res.Config))
	if err != nil {
		return c.fail(err)
	}
	switch {
	case rep.Busy:
		c.print(c.Out, "cli.notify.busy")
	default:
		c.printf(c.Out, "cli.notify.flush", "sent", itoa(rep.Sent), "failed", itoa(rep.Failed), "held", itoa(rep.Held),
			"suppressed", itoa(rep.Suppressed), "dropped", itoa(rep.Dropped))
	}
	if rep.StateDamaged {
		c.print(c.Err, "cli.notify.state_damaged")
	}
	return ExitOK
}

// releaseAnnouncements reads the scoped releases that end soon from the
// approvals file. A file that cannot be read means no announcement: the flush
// still sends what is queued.
func (c notifyCmd) releaseAnnouncements(sd notify.Sender, rc config.Config) []notify.Announcement {
	route, ok := sd.Settings.Routes[notify.KindReleaseExpiring]
	if !ok {
		return nil
	}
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
	var ends []notify.ReleaseEnd
	for _, a := range list {
		if end, ok := releaseEnd(a); ok {
			ends = append(ends, end)
		}
	}
	return notify.ReleaseAnnouncements(sd.Cfg, c.Now(), route.Lead, ends)
}

// releaseEnd reads the end of a release. Only the base name of its directory
// is kept, and a release of a session has no project.
func releaseEnd(a approval.Approval) (notify.ReleaseEnd, bool) {
	if a.Kind != approval.KindRelease || a.Release == nil {
		return notify.ReleaseEnd{}, false
	}
	exp, err := time.Parse(time.RFC3339, a.Expires)
	if err != nil {
		return notify.ReleaseEnd{}, false
	}
	project := ""
	if a.Release.Dir != "" {
		project = filepath.Base(a.Release.Dir)
	}
	return notify.ReleaseEnd{ID: a.ID, Project: project, Expires: exp}, true
}

// testDoc is the answer of `notify test --format json`, which the dashboard
// reads. Reason is the failure kind and never an address, a header or a body.
type testDoc struct {
	Schema  int    `json:"schema"`
	Channel string `json:"channel"`
	OK      bool   `json:"ok"`
	Reason  string `json:"reason"`
}

// testOpts are the arguments of `notify test`.
type testOpts struct {
	channel string
	asJSON  bool
	digest  bool
}

// testArgs reads CHANNEL and the optional --digest and --format json, in any
// order after the channel.
func testArgs(args []string) (testOpts, bool) {
	if len(args) == 0 {
		return testOpts{}, false
	}
	o := testOpts{channel: args[0]}
	for i := 1; i < len(args); i++ {
		switch {
		case args[i] == "--digest" && !o.digest:
			o.digest = true
		case args[i] == "--format" && i+1 < len(args) && args[i+1] == "json" && !o.asJSON:
			o.asJSON = true
			i++
		default:
			return testOpts{}, false
		}
	}
	return o, true
}

func (c notifyCmd) test(ctx context.Context, sd notify.Sender, args []string, res config.Resolved) int {
	o, ok := testArgs(args)
	name, asJSON := o.channel, o.asJSON
	if !ok {
		c.print(c.Err, "cli.notify.test_usage")
		return ExitUsage
	}
	if c.refuseAgent("notify test", res.Config) {
		return ExitFail
	}
	send := sd.Test
	if o.digest {
		send = sd.TestDigest
	}
	result, err := send(ctx, name)
	switch {
	case errors.Is(err, notify.ErrUnknownChannel):
		c.printf(c.Err, "cli.notify.test_unknown", "path", c.notifySettingsPath(sd.Cfg), "channel", name)
		return ExitFail
	case errors.Is(err, notify.ErrChannelDisabled):
		c.printf(c.Err, "cli.notify.test_disabled", "channel", name)
		return ExitFail
	case err != nil:
		return c.fail(err)
	case asJSON:
		return c.printTestJSON(testDoc{Schema: 1, Channel: name, OK: result.OK, Reason: string(result.Kind)})
	case result.OK:
		c.printf(c.Out, "cli.notify.test_ok", "channel", name)
		return ExitOK
	}
	c.printf(c.Err, "cli.notify.test_fail", "channel", name, "reason", c.Msg.Text("cli.notify.reason."+string(result.Kind)))
	return ExitFail
}

func (c notifyCmd) printTestJSON(d testDoc) int {
	if d.OK {
		d.Reason = ""
	}
	if err := json.NewEncoder(c.Out).Encode(d); err != nil {
		return c.fail(err)
	}
	if d.OK {
		return ExitOK
	}
	return ExitFail
}

func (c notifyCmd) status(_ context.Context, sd notify.Sender, args []string, _ config.Resolved) int {
	if len(args) > 0 {
		return c.usageError("cli.usage.notify", "")
	}
	st, err := sd.Status()
	if err != nil {
		return c.fail(err)
	}
	c.printf(c.Out, "cli.notify.status.head", "queued", itoa(st.Queued), "dropped", itoa(st.Dropped), "last", c.when(st.LastFlush))
	for _, ch := range st.Channels {
		c.printf(c.Out, "cli.notify.status.channel", "name", ch.Name, "type", ch.Type, "state", c.channelState(ch),
			"kinds", c.kinds(ch.Kinds), "result", c.lastResult(ch.State))
	}
	return ExitOK
}

func (c notifyCmd) when(t time.Time) string {
	if t.IsZero() {
		return c.Msg.Text("cli.notify.never")
	}
	return t.In(c.Now().Location()).Format("2006-01-02 15:04")
}

func (c notifyCmd) channelState(ch notify.ChannelStatus) string {
	switch {
	case !ch.Enabled:
		return c.Msg.Text("cli.notify.state.disabled")
	case ch.State.Dead:
		return c.Msg.Text("cli.notify.state.paused")
	}
	return c.Msg.Text("cli.notify.state.enabled")
}

func (c notifyCmd) kinds(ks []notify.Kind) string {
	if len(ks) == 0 {
		return c.Msg.Text("cli.notify.kinds.none")
	}
	names := make([]string, len(ks))
	for i, k := range ks {
		names[i] = string(k)
	}
	return strings.Join(names, ", ")
}

func (c notifyCmd) lastResult(s notify.ChannelState) string {
	switch {
	case s.LastAt.IsZero():
		return c.Msg.Text("cli.notify.last.never")
	case s.LastOK:
		return c.Msg.Text("cli.notify.last.ok", "at", c.when(s.LastAt))
	}
	return c.Msg.Text("cli.notify.last.failed", "at", c.when(s.LastAt), "reason", c.Msg.Text("cli.notify.reason."+string(s.LastError)))
}
