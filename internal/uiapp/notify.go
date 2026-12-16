package uiapp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/lukassto/zaslon/internal/notify"
	"github.com/lukassto/zaslon/internal/uiapi"
)

// Credential kinds of the API. A secret value is not one of them: the page
// holds a reference to the keychain or to a file, as notify.yml does.
const (
	credNone     = "none"
	credKeychain = "keychain"
	credFile     = "file"
)

// notifyPaths are notify.yml, next to the other config files, and the state
// file below the state directory.
func (b *Backend) notifyPaths(cfg notify.Config) (settings, state string) {
	return filepath.Join(b.deps.Paths.ConfigDir, cfg.Files.Settings),
		filepath.Join(b.deps.Paths.StateDir, cfg.Files.Dir, cfg.Files.State)
}

// Notify reads notify.yml and the state of the channels. A missing file is the
// empty configuration. A file that does not parse is reported by its key paths,
// the way the guard commands do, and is left alone.
func (b *Backend) Notify(context.Context) (uiapi.Notify, error) {
	cfg, err := notify.DefaultConfig()
	if err != nil {
		return uiapi.Notify{}, uiapi.Fail(uiapi.CodeInternal, "the notification defaults could not be read")
	}
	path, statePath := b.notifyPaths(cfg)
	out := uiapi.Notify{Path: path, Kinds: kindNames(), Types: typesOf(cfg), Bounds: boundsOf(cfg), Service: cfg.Credentials.KeychainService, State: []uiapi.NotifyChannelState{}}
	set := emptySettings(cfg)
	raw, rerr := b.deps.Files.ReadFile(path)
	switch {
	case errors.Is(rerr, fs.ErrNotExist):
	case rerr != nil:
		return out, uiapi.Fail(uiapi.CodeUnavailable, "notify.yml could not be read")
	default:
		out.Present, out.Hash = true, hashOf(raw)
		if parsed, perr := notify.ParseSettings(cfg, raw); perr != nil {
			out.Problem = perr.Error()
		} else {
			set = parsed
		}
	}
	out.NotifyDoc = docOf(set, cfg)
	out.Weekdays = notify.WeekdayNames()
	b.fillNotifyState(&out, statePath)
	return out, nil
}

// emptySettings is what an absent file means: no channel, no route, the defaults.
func emptySettings(cfg notify.Config) notify.Settings {
	d := cfg.Defaults
	return notify.Settings{Version: 1, Rate: notify.RateLimit{Max: d.RateMax, Per: d.RatePer}, Dedupe: notify.Dedupe{Window: d.DedupeWindow}, Timeout: d.Timeout}
}

func kindNames() []string {
	out := make([]string, 0, len(notify.Kinds()))
	for _, k := range notify.Kinds() {
		out = append(out, string(k))
	}
	return out
}

func typesOf(cfg notify.Config) []uiapi.NotifyType {
	out := make([]uiapi.NotifyType, 0, len(notify.ChannelTypes()))
	for _, name := range notify.ChannelTypes() {
		f := cfg.Types[name]
		out = append(out, uiapi.NotifyType{Type: name, Required: nonNil(f.Required), Optional: nonNil(f.Optional)})
	}
	return out
}

func boundsOf(cfg notify.Config) uiapi.NotifyBounds {
	secs := func(r notify.DurationRange) uiapi.NotifyRange {
		return uiapi.NotifyRange{Min: int(r.Min / time.Second), Max: int(r.Max / time.Second)}
	}
	return uiapi.NotifyBounds{
		RateMax:        uiapi.NotifyRange{Min: cfg.Bounds.RateMax.Min, Max: cfg.Bounds.RateMax.Max},
		MinWaitSeconds: secs(cfg.Bounds.MinWait), LeadSeconds: secs(cfg.Bounds.Lead),
		TimeoutMs: uiapi.NotifyRange{Min: int(cfg.Bounds.Timeout.Min / time.Millisecond), Max: int(cfg.Bounds.Timeout.Max / time.Millisecond)},
	}
}

func credOf(r notify.CredRef) uiapi.NotifyCred {
	switch {
	case r.Keychain != "":
		return uiapi.NotifyCred{Kind: credKeychain, Ref: r.Keychain}
	case r.File != "":
		return uiapi.NotifyCred{Kind: credFile, Ref: r.File}
	}
	return uiapi.NotifyCred{Kind: credNone}
}

// digestOf is the digest of a channel, with the defaults for what the file
// leaves out, so the page always has a day and an hour to show.
func digestOf(d *notify.DigestSpec, cfg notify.Config) uiapi.NotifyDigest {
	out := uiapi.NotifyDigest{Weekday: cfg.Digest.Weekday, Hour: cfg.Digest.Hour}
	if d == nil {
		return out
	}
	out.Enabled = d.Enabled
	if d.Weekday != "" {
		out.Weekday = d.Weekday
	}
	if d.Hour != nil {
		out.Hour = *d.Hour
	}
	return out
}

// routedKinds are the event kinds that have a route. The weekly digest has
// none: each channel has its own schedule.
func routedKinds() []notify.Kind {
	return slices.DeleteFunc(notify.Kinds(), func(k notify.Kind) bool { return k == notify.KindWeeklyDigest })
}

func docOf(s notify.Settings, cfg notify.Config) uiapi.NotifyDoc {
	doc := uiapi.NotifyDoc{
		Channels: []uiapi.NotifyChannel{}, Routes: []uiapi.NotifyRoute{}, Quiet: uiapi.NotifyQuiet{Allow: []string{}},
		Rate: uiapi.NotifyRate{Max: s.Rate.Max, PerSeconds: int(s.Rate.Per / time.Second)}, DedupeSeconds: int(s.Dedupe.Window / time.Second), TimeoutMs: int(s.Timeout / time.Millisecond),
	}
	names := make([]string, 0, len(s.Channels))
	for n := range s.Channels {
		names = append(names, n)
	}
	slices.Sort(names)
	for _, n := range names {
		c := s.Channels[n]
		doc.Channels = append(doc.Channels, uiapi.NotifyChannel{
			Name: n, Type: c.Type, Enabled: c.Enabled, URL: credOf(c.URL), Token: credOf(c.Token),
			AllowHTTP: c.AllowHTTP, Server: c.Server, Topic: c.Topic, ChatID: c.ChatID, Command: c.Command,
			Digest: digestOf(c.Digest, cfg),
		})
	}
	for _, k := range routedKinds() {
		r := s.Routes[k]
		doc.Routes = append(doc.Routes, uiapi.NotifyRoute{Kind: string(k), To: nonNil(r.To), LeadSeconds: int(r.Lead / time.Second), MinWaitSeconds: int(r.MinWait / time.Second)})
	}
	if q := s.Quiet; q != nil {
		doc.Quiet = uiapi.NotifyQuiet{Enabled: true, From: q.From, To: q.To, Allow: []string{}}
		for _, k := range q.Allow {
			doc.Quiet.Allow = append(doc.Quiet.Allow, string(k))
		}
	}
	return doc
}

// fillNotifyState adds what `zaslon notify flush` remembered: the queue length,
// the last flush and the result of the last send of each channel. A missing or
// damaged state file only means there is nothing to show.
func (b *Backend) fillNotifyState(out *uiapi.Notify, statePath string) {
	raw, err := b.deps.Files.ReadFile(statePath)
	if err != nil {
		return
	}
	var st notify.State
	if json.Unmarshal(raw, &st) != nil {
		return
	}
	out.Dropped = st.Dropped
	if !st.LastFlush.IsZero() {
		out.LastRun = st.LastFlush.UTC().Format(time.RFC3339)
	}
	for _, c := range out.Channels {
		cs := st.Channels[c.Name]
		last := uiapi.NotifyLast{OK: cs.LastOK, Reason: string(cs.LastError)}
		if !cs.LastAt.IsZero() {
			last.At = cs.LastAt.UTC().Format(time.RFC3339)
		}
		out.State = append(out.State, uiapi.NotifyChannelState{Name: c.Name, Paused: cs.Dead, Last: last})
	}
}

// yamlCred is a credential reference as notify.yml writes it.
func yamlCred(c uiapi.NotifyCred) map[string]string {
	switch c.Kind {
	case credKeychain:
		return map[string]string{"keychain": c.Ref}
	case credFile:
		return map[string]string{"file": c.Ref}
	}
	return nil
}

type yamlChannel struct {
	Type      string            `yaml:"type"`
	Enabled   bool              `yaml:"enabled"`
	URL       map[string]string `yaml:"url,omitempty"`
	Token     map[string]string `yaml:"token,omitempty"`
	AllowHTTP bool              `yaml:"allow_http,omitempty"`
	Server    string            `yaml:"server,omitempty"`
	Topic     string            `yaml:"topic,omitempty"`
	ChatID    string            `yaml:"chat_id,omitempty"`
	Command   string            `yaml:"command,omitempty"`
	Digest    *yamlDigest       `yaml:"digest,omitempty"`
}

type yamlDigest struct {
	Enabled bool   `yaml:"enabled"`
	Weekday string `yaml:"weekday"`
	Hour    int    `yaml:"hour"`
}

// yamlDigestOf writes the digest block of a channel when it is on or differs
// from the defaults, so a file that never used the digest stays as it was.
func yamlDigestOf(d uiapi.NotifyDigest, cfg notify.Config) *yamlDigest {
	if !d.Enabled && d.Weekday == cfg.Digest.Weekday && d.Hour == cfg.Digest.Hour {
		return nil
	}
	return &yamlDigest{Enabled: d.Enabled, Weekday: d.Weekday, Hour: d.Hour}
}

type yamlRoute struct {
	To      []string `yaml:"to"`
	Lead    string   `yaml:"lead,omitempty"`
	MinWait string   `yaml:"min_wait,omitempty"`
}

type yamlQuiet struct {
	From  string   `yaml:"from"`
	To    string   `yaml:"to"`
	Allow []string `yaml:"allow,omitempty"`
}

type yamlRate struct {
	Max int    `yaml:"max"`
	Per string `yaml:"per"`
}

type yamlDedupe struct {
	Window string `yaml:"window"`
}

// yamlFile is notify.yml in the order a person would write it.
type yamlFile struct {
	Version  int                    `yaml:"version"`
	Channels map[string]yamlChannel `yaml:"channels,omitempty"`
	Routes   map[string]yamlRoute   `yaml:"routes,omitempty"`
	Quiet    *yamlQuiet             `yaml:"quiet_hours,omitempty"`
	Rate     yamlRate               `yaml:"rate_limit"`
	Dedupe   yamlDedupe             `yaml:"dedupe"`
	Timeout  string                 `yaml:"timeout"`
}

// compact writes a duration the way a person would: 10m, not 10m0s.
func compact(d time.Duration) string {
	switch {
	case d <= 0:
		return ""
	case d%time.Hour == 0:
		return strconv.FormatInt(int64(d/time.Hour), 10) + "h"
	case d%time.Minute == 0:
		return strconv.FormatInt(int64(d/time.Minute), 10) + "m"
	case d%time.Second == 0:
		return strconv.FormatInt(int64(d/time.Second), 10) + "s"
	}
	return d.String()
}

func yamlOf(in uiapi.NotifyDoc, cfg notify.Config) yamlFile {
	f := yamlFile{
		Version: 1, Channels: map[string]yamlChannel{}, Routes: map[string]yamlRoute{},
		Rate:    yamlRate{Max: in.Rate.Max, Per: compact(time.Duration(in.Rate.PerSeconds) * time.Second)},
		Dedupe:  yamlDedupe{Window: compact(time.Duration(in.DedupeSeconds) * time.Second)},
		Timeout: compact(time.Duration(in.TimeoutMs) * time.Millisecond),
	}
	for _, c := range in.Channels {
		f.Channels[c.Name] = yamlChannel{
			Type: c.Type, Enabled: c.Enabled, URL: yamlCred(c.URL), Token: yamlCred(c.Token),
			AllowHTTP: c.AllowHTTP, Server: c.Server, Topic: c.Topic, ChatID: c.ChatID, Command: c.Command,
			Digest: yamlDigestOf(c.Digest, cfg),
		}
	}
	for _, r := range in.Routes {
		if len(r.To) == 0 {
			continue
		}
		f.Routes[r.Kind] = yamlRoute{To: r.To, Lead: compact(time.Duration(r.LeadSeconds) * time.Second), MinWait: compact(time.Duration(r.MinWaitSeconds) * time.Second)}
	}
	if q := in.Quiet; q.Enabled {
		f.Quiet = &yamlQuiet{From: q.From, To: q.To, Allow: q.Allow}
	}
	return f
}

// encodeNotify writes the document with the two-space indent of the examples.
func encodeNotify(f yamlFile) ([]byte, error) {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(f); err != nil {
		return nil, fmt.Errorf("encode notify.yml: %w", err)
	}
	if err := enc.Close(); err != nil {
		return nil, fmt.Errorf("encode notify.yml: %w", err)
	}
	return buf.Bytes(), nil
}

// SaveNotify writes notify.yml after the proof of presence. The document is
// checked by the same parser as the guard commands, so a file that is saved
// here is a file that `zaslon notify` accepts. A file that already has a
// problem, or that changed since the page read it, is not overwritten.
func (b *Backend) SaveNotify(ctx context.Context, who *uiapi.Actor, in uiapi.NotifySave) (uiapi.Notify, error) {
	cfg, err := notify.DefaultConfig()
	if err != nil {
		return uiapi.Notify{}, uiapi.Fail(uiapi.CodeInternal, "the notification defaults could not be read")
	}
	path, _ := b.notifyPaths(cfg)
	cur, err := b.Notify(ctx)
	if err != nil {
		return uiapi.Notify{}, err
	}
	switch {
	case cur.Problem != "":
		return uiapi.Notify{}, uiapi.Fail(uiapi.CodeRefused, "notify.yml has a problem; fix it in the file first")
	case cur.Hash != in.BaseHash:
		return uiapi.Notify{}, uiapi.Fail(uiapi.CodeConflict, "notify.yml changed on disk since you opened it")
	}
	raw, err := encodeNotify(yamlOf(in.NotifyDoc, cfg))
	if err != nil {
		return uiapi.Notify{}, uiapi.Fail(uiapi.CodeInternal, "the file could not be encoded")
	}
	if _, err := notify.ParseSettings(cfg, raw); err != nil {
		return uiapi.Notify{}, uiapi.Fail(uiapi.CodeBadRequest, err.Error())
	}
	if err := b.deps.Prover.Prove(ctx, who, "change the notification settings"); err != nil {
		return uiapi.Notify{}, err
	}
	if err := b.deps.Files.WriteFile(path, raw, b.cfg.PolicyFileMode); err != nil {
		return uiapi.Notify{}, uiapi.Fail(uiapi.CodeUnavailable, "the file could not be written")
	}
	b.auditChange("notify_save")
	return b.Notify(ctx)
}

// testDoc is the answer of `zaslon notify test --format json`.
type testDoc struct {
	OK     bool   `json:"ok"`
	Reason string `json:"reason"`
}

// TestNotify sends the fixed test message through one saved, enabled channel by
// running `zaslon notify test`, so the credential handling and the transport
// are the ones of the guard and this process opens no connection. The answer is
// the failure kind, never an address or a body.
func (b *Backend) TestNotify(ctx context.Context, who *uiapi.Actor, channel string, digest bool) (uiapi.NotifyTestResult, error) {
	cur, err := b.Notify(ctx)
	if err != nil {
		return uiapi.NotifyTestResult{}, err
	}
	idx := slices.IndexFunc(cur.Channels, func(c uiapi.NotifyChannel) bool { return c.Name == channel })
	switch {
	case cur.Problem != "" || idx < 0:
		return uiapi.NotifyTestResult{}, uiapi.Fail(uiapi.CodeNotFound, "no such saved channel")
	case !cur.Channels[idx].Enabled:
		return uiapi.NotifyTestResult{}, uiapi.Fail(uiapi.CodeRefused, "the channel is off")
	}
	reason, args := "send a test notification", []string{"notify", "test", channel, "--format", "json"}
	if digest {
		reason, args = "send the weekly digest now", []string{"notify", "test", channel, "--digest", "--format", "json"}
	}
	if err := b.deps.Prover.Prove(ctx, who, reason); err != nil {
		return uiapi.NotifyTestResult{}, err
	}
	res, err := b.run(ctx, Cmd{Args: args})
	if err != nil {
		return uiapi.NotifyTestResult{}, err
	}
	var d testDoc
	if json.Unmarshal(res.Stdout, &d) != nil {
		return uiapi.NotifyTestResult{}, uiapi.Fail(uiapi.CodeUnavailable, "the test could not run")
	}
	return uiapi.NotifyTestResult{OK: d.OK, Message: d.Reason}, nil
}
