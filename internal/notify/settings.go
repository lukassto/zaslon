package notify

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/url"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

// Channel types.
const (
	TypeWebhook  = "webhook"
	TypeSlack    = "slack"
	TypeNtfy     = "ntfy"
	TypeTelegram = "telegram"
	TypeCommand  = "command"
)

// ChannelTypes lists the types a channel can have.
func ChannelTypes() []string {
	return []string{TypeWebhook, TypeSlack, TypeNtfy, TypeTelegram, TypeCommand}
}

// allFields names every setting a channel can carry, besides type and enabled.
func allFields() []string {
	return []string{"url", "token", "allow_http", "server", "topic", "chat_id", "command"}
}

// ChannelSpec is one channel of notify.yml. Which fields it takes depends on its
// type, see data/notify.yml.
type ChannelSpec struct {
	Type      string  `yaml:"type"`
	Enabled   bool    `yaml:"enabled"`
	URL       CredRef `yaml:"url"`
	Token     CredRef `yaml:"token"`
	AllowHTTP bool    `yaml:"allow_http"`
	Server    string  `yaml:"server"`
	Topic     string  `yaml:"topic"`
	ChatID    string  `yaml:"chat_id"`
	Command   string  `yaml:"command"`
	// Digest is the weekly digest of the channel, off when absent.
	Digest *DigestSpec `yaml:"digest"`
}

// digestOn reports whether the channel is enabled and has the digest on.
func (c ChannelSpec) digestOn() bool { return c.Enabled && c.Digest != nil && c.Digest.Enabled }

// Route says where one kind of event goes.
type Route struct {
	To []string `yaml:"to"`
	// Lead is how long before its end a release is announced. Only the kind
	// release_expiring has it.
	Lead time.Duration `yaml:"lead"`
	// MinWait holds an event back until it is this old, so a person who
	// answers at once is not paged. Only the kind ask_waiting has it. The
	// outbox cannot know whether the ask was answered, so the event is sent by
	// the first flush after the wait, whatever happened meanwhile.
	MinWait time.Duration `yaml:"min_wait"`
}

// Quiet holds events back during the night. An event that is not in Allow waits
// in the outbox until the quiet hours end, or until it is too old.
type Quiet struct {
	From  string `yaml:"from"`
	To    string `yaml:"to"`
	Allow []Kind `yaml:"allow"`
}

// RateLimit caps the sends per channel.
type RateLimit struct {
	Max int           `yaml:"max"`
	Per time.Duration `yaml:"per"`
}

// Dedupe suppresses the same kind, rule and project within a window.
type Dedupe struct {
	Window time.Duration `yaml:"window"`
}

// Settings is the typed form of notify.yml.
type Settings struct {
	Version  int                    `yaml:"version"`
	Channels map[string]ChannelSpec `yaml:"channels"`
	Routes   map[Kind]Route         `yaml:"routes"`
	Quiet    *Quiet                 `yaml:"quiet_hours"`
	Rate     RateLimit              `yaml:"rate_limit"`
	Dedupe   Dedupe                 `yaml:"dedupe"`
	Timeout  time.Duration          `yaml:"timeout"`
}

// ParseSettings decodes notify.yml with unknown keys rejected, fills the
// defaults and validates the result. The error names every problem by its key
// path and never quotes a value.
func ParseSettings(cfg Config, data []byte) (Settings, error) {
	var s Settings
	if int64(len(data)) > cfg.Limits.SettingsSize {
		return s, errors.New("notify.yml: the file is too large")
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&s); err != nil && !errors.Is(err, io.EOF) {
		return Settings{}, fmt.Errorf("notify.yml: %w", decodeProblem(err))
	}
	s.fillDefaults(cfg)
	if err := s.Validate(cfg); err != nil {
		return Settings{}, err
	}
	return s, nil
}

// decodeProblem names the lines of a YAML error and nothing else. The decoder's
// own text can quote a value, and a value may be a secret in the wrong place.
func decodeProblem(err error) error {
	var te *yaml.TypeError
	if !errors.As(err, &te) {
		return errors.New("the file is not valid YAML")
	}
	var lines []string
	for _, e := range te.Errors {
		if head, _, ok := strings.Cut(e, ":"); ok && strings.HasPrefix(head, "line ") {
			lines = append(lines, head)
		}
	}
	return errors.New("a value has the wrong type or a key is unknown (" + strings.Join(lines, ", ") + ")")
}

func (s *Settings) fillDefaults(cfg Config) {
	d := cfg.Defaults
	if s.Timeout == 0 {
		s.Timeout = d.Timeout
	}
	if s.Rate.Max == 0 {
		s.Rate.Max = d.RateMax
	}
	if s.Rate.Per == 0 {
		s.Rate.Per = d.RatePer
	}
	if s.Dedupe.Window == 0 {
		s.Dedupe.Window = d.DedupeWindow
	}
	for name, c := range s.Channels {
		if c.Digest != nil {
			d := *c.Digest
			d.fill(cfg.Digest)
			c.Digest = &d
			s.Channels[name] = c
		}
	}
	if r, ok := s.Routes[KindReleaseExpiring]; ok && r.Lead == 0 {
		r.Lead = d.Lead
		s.Routes[KindReleaseExpiring] = r
	}
}

// Validate checks every rule of notify.yml.
func (s Settings) Validate(cfg Config) error {
	var errs []error
	add := func(path, problem string) { errs = append(errs, fmt.Errorf("notify.yml: %s: %s", path, problem)) }
	if s.Version != 1 {
		add("version", "must be 1")
	}
	for _, name := range sortedKeys(s.Channels) {
		for _, p := range s.Channels[name].problems(cfg, name) {
			add(p.path, p.text)
		}
	}
	for _, p := range s.routeProblems() {
		add(p.path, p.text)
	}
	for _, p := range s.limitProblems(cfg) {
		add(p.path, p.text)
	}
	return errors.Join(errs...)
}

type problem struct{ path, text string }

// kindProblem says why a kind cannot have a route, or "" when it can.
func kindProblem(k Kind) string {
	switch {
	case !k.Valid():
		return "unknown event kind"
	case k == KindWeeklyDigest:
		return "the weekly digest has no route, turn it on with digest in a channel"
	}
	return ""
}

func (s Settings) routeProblems() []problem {
	var out []problem
	for _, k := range sortedKeys(s.Routes) {
		r := s.Routes[k]
		path := "routes." + string(k)
		if text := kindProblem(k); text != "" {
			out = append(out, problem{path, text})
			continue
		}
		switch {
		case len(r.To) == 0:
			out = append(out, problem{path + ".to", "names no channel"})
		case r.Lead != 0 && k != KindReleaseExpiring:
			out = append(out, problem{path + ".lead", "only release_expiring has a lead"})
		case r.MinWait != 0 && k != KindAskWaiting:
			out = append(out, problem{path + ".min_wait", "only ask_waiting has a minimum wait"})
		}
		for _, to := range r.To {
			if _, ok := s.Channels[to]; !ok {
				out = append(out, problem{path + ".to", "names a channel that is not defined"})
			}
		}
	}
	return out
}

func (s Settings) limitProblems(cfg Config) []problem {
	var out []problem
	switch {
	case !cfg.Bounds.Timeout.Contains(s.Timeout):
		out = append(out, problem{"timeout", "is outside the allowed range"})
	case !cfg.Bounds.RateMax.Contains(s.Rate.Max) || s.Rate.Per <= 0:
		out = append(out, problem{"rate_limit", "max or per is outside the allowed range"})
	case s.Dedupe.Window < 0:
		out = append(out, problem{"dedupe.window", "must not be negative"})
	}
	if r, ok := s.Routes[KindReleaseExpiring]; ok && !cfg.Bounds.Lead.Contains(r.Lead) {
		out = append(out, problem{"routes.release_expiring.lead", "is outside the allowed range"})
	}
	if r, ok := s.Routes[KindAskWaiting]; ok && !cfg.Bounds.MinWait.Contains(r.MinWait) {
		out = append(out, problem{"routes.ask_waiting.min_wait", "is outside the allowed range"})
	}
	if s.Quiet != nil {
		out = append(out, s.Quiet.problems(cfg)...)
	}
	return out
}

func (q Quiet) problems(cfg Config) []problem {
	var out []problem
	for _, hhmm := range []string{q.From, q.To} {
		if _, err := time.Parse(cfg.TimeLayout, hhmm); err != nil {
			out = append(out, problem{"quiet_hours", "from and to must be HH:MM"})
			break
		}
	}
	if slices.ContainsFunc(q.Allow, func(k Kind) bool { return !k.Valid() }) {
		out = append(out, problem{"quiet_hours.allow", "names an unknown event kind"})
	}
	return out
}

func (c ChannelSpec) problems(cfg Config, name string) []problem {
	path := "channels." + name
	if !validName(name, cfg.Credentials.NameMaxRunes) {
		return []problem{{path, "the channel name may hold letters, digits, dot, dash and underscore only"}}
	}
	fields, ok := cfg.Types[c.Type]
	if !ok {
		return []problem{{path + ".type", "must be one of " + strings.Join(ChannelTypes(), ", ")}}
	}
	var out []problem
	set := c.setFields()
	for _, f := range set {
		if !slices.Contains(fields.Required, f) && !slices.Contains(fields.Optional, f) {
			out = append(out, problem{path + "." + f, "is not a setting of a " + c.Type + " channel"})
		}
	}
	for _, f := range fields.Required {
		if !slices.Contains(set, f) {
			out = append(out, problem{path + "." + f, "is required for a " + c.Type + " channel"})
		}
	}
	if c.Digest != nil {
		out = append(out, c.Digest.problems(path+".digest")...)
	}
	out = append(out, c.credentialProblems(cfg, path)...)
	return append(out, c.valueProblems(path)...)
}

// setFields lists the settings the document gave, in a fixed order.
func (c ChannelSpec) setFields() []string {
	have := map[string]bool{
		"url": c.URL.IsSet(), "token": c.Token.IsSet(), "allow_http": c.AllowHTTP,
		"server": c.Server != "", "topic": c.Topic != "", "chat_id": c.ChatID != "", "command": c.Command != "",
	}
	var out []string
	for _, f := range allFields() {
		if have[f] {
			out = append(out, f)
		}
	}
	return out
}

func (c ChannelSpec) credentialProblems(cfg Config, path string) []problem {
	var out []problem
	for _, f := range []struct {
		name string
		ref  CredRef
	}{{"token", c.Token}, {"url", c.URL}} {
		if text := f.ref.problem(cfg); text != "" {
			out = append(out, problem{path + "." + f.name, text})
		}
	}
	return out
}

// problem says what is wrong with a reference, or "" when it is fine.
func (r CredRef) problem(cfg Config) string {
	switch {
	case r.Inline:
		return "holds a secret inline, use {keychain: NAME} or {file: PATH}"
	case r.Malformed || r.Keychain != "" && r.File != "":
		return "must be {keychain: NAME} or {file: PATH}"
	case r.Keychain != "" && !validName(r.Keychain, cfg.Credentials.NameMaxRunes):
		return "the keychain name may hold letters, digits, dot, dash and underscore only"
	case r.File != "" && !filepath.IsAbs(r.File) && !strings.HasPrefix(r.File, "~/"):
		return "the file must be an absolute path or start with ~/"
	}
	return ""
}

func (c ChannelSpec) valueProblems(path string) []problem {
	var out []problem
	if c.Command != "" && !filepath.IsAbs(c.Command) {
		out = append(out, problem{path + ".command", "must be an absolute path"})
	}
	if c.Server != "" {
		if err := checkServer(c.Server, c.AllowHTTP); err != nil {
			out = append(out, problem{path + ".server", err.Error()})
		}
	}
	return out
}

// checkServer accepts an https address without credentials or a query. Plain
// http needs allow_http, or a name that stays on this machine.
func checkServer(raw string, allowHTTP bool) error {
	u, err := url.Parse(raw)
	switch {
	case err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "":
		return errors.New("must be a plain address like https://host")
	case u.Scheme == "https":
		return nil
	case u.Scheme == "http" && (allowHTTP || IsLoopbackHost(u.Hostname())):
		return nil
	}
	return errors.New("must use https, or http with allow_http")
}

// IsLoopbackHost reports whether a host name stays on this machine.
func IsLoopbackHost(h string) bool {
	return h == "localhost" || h == "127.0.0.1" || h == "::1"
}

func sortedKeys[K ~string, V any](m map[K]V) []K {
	keys := make([]K, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
	return keys
}
