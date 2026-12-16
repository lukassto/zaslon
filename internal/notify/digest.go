package notify

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// DigestConfig is the digest section of data/notify.yml.
type DigestConfig struct {
	Weekday    string `yaml:"weekday"`
	Hour       int    `yaml:"hour"`
	WindowDays int    `yaml:"window_days"`
	TopRules   int    `yaml:"top_rules"`
}

const hoursPerDay = 24

func (d DigestConfig) validate() []error {
	var errs []error
	if _, ok := Weekday(d.Weekday); !ok {
		errs = append(errs, errors.New("digest.weekday must be mon, tue, wed, thu, fri, sat or sun"))
	}
	if d.Hour < 0 || d.Hour >= hoursPerDay || d.WindowDays < 1 || d.TopRules < 1 {
		errs = append(errs, errors.New("digest.hour must be 0 to 23, window_days and top_rules must be positive"))
	}
	return errs
}

// daysPerWeek is the number of day names.
const daysPerWeek = 7

// Weekday parses a day name of notify.yml.
func Weekday(name string) (time.Weekday, bool) {
	i := slices.Index(WeekdayNames(), name)
	if i < 0 {
		return 0, false
	}
	// The names start on Monday, time.Weekday on Sunday.
	return time.Weekday((i + 1) % daysPerWeek), true
}

// WeekdayNames lists the day names in the order of a week that starts on Monday.
func WeekdayNames() []string {
	return []string{"mon", "tue", "wed", "thu", "fri", "sat", "sun"}
}

// DigestSpec is the digest of one channel. Off unless Enabled is set.
type DigestSpec struct {
	Enabled bool   `yaml:"enabled"`
	Weekday string `yaml:"weekday"`
	// Hour is the hour of the day on the wall clock of the machine. A pointer,
	// so that midnight can be told from a value that was left out.
	Hour *int `yaml:"hour"`
}

func (d *DigestSpec) fill(c DigestConfig) {
	if d.Weekday == "" {
		d.Weekday = c.Weekday
	}
	if d.Hour == nil {
		h := c.Hour
		d.Hour = &h
	}
}

func (d DigestSpec) problems(path string) []problem {
	var out []problem
	if _, ok := Weekday(d.Weekday); !ok {
		out = append(out, problem{path + ".weekday", "must be mon, tue, wed, thu, fri, sat or sun"})
	}
	if d.Hour == nil || *d.Hour < 0 || *d.Hour >= hoursPerDay {
		out = append(out, problem{path + ".hour", "must be 0 to 23"})
	}
	return out
}

// DigestSlot returns the latest moment at or before now that is the weekday and
// hour of the spec, on the clock of now. A week that a flush missed gives the
// same slot as the week after it, so a missed digest is sent once and never as
// a backlog.
func DigestSlot(d DigestSpec, now time.Time) (time.Time, bool) {
	day, ok := Weekday(d.Weekday)
	if !ok || d.Hour == nil {
		return time.Time{}, false
	}
	back := (int(now.Weekday()) - int(day) + daysPerWeek) % daysPerWeek
	slot := time.Date(now.Year(), now.Month(), now.Day()-back, *d.Hour, 0, 0, 0, now.Location())
	if slot.After(now) {
		slot = slot.AddDate(0, 0, -daysPerWeek)
	}
	return slot, true
}

// RuleCount is a rule id and how often it asked or denied.
type RuleCount struct {
	Rule  string
	Count int
}

// DigestData is everything a digest says, as plain numbers and rule ids. It has
// no field for a command, a path or any other text, so a digest cannot carry
// one: the builder in internal/notifydigest fills it from the audit log.
type DigestData struct {
	Days                         int
	Allow, Ask, Deny             int
	PrevAllow, PrevAsk, PrevDeny int
	// TopRules are the rules that asked or denied most, most first.
	TopRules []RuleCount
	// NewApprovals and ExpiredApprovals count the approvals that were created
	// or ended inside the period.
	NewApprovals, ExpiredApprovals int
	// Suggestions is the number of open learn suggestions.
	Suggestions int
}

// DigestSource builds the digest for the period that ends at the given time.
// The composition reads the audit log and the approvals, so this package stays
// free of both.
type DigestSource func(end time.Time) (DigestData, error)

// digestTextKeys lists the lines of data/text.yml that a digest needs.
func digestTextKeys() []string {
	return []string{"period", "counts", "change", "rules", "rules_none", "rule_item", "rule_separator", "approvals", "suggestions", "dashboard"}
}

// RenderDigest builds the message of a digest. Rule ids pass the same filter as
// in any other message, and every other value is a count.
func (t Texts) RenderDigest(d DigestData, f Fields, end time.Time, layout string) Message {
	n := strconv.Itoa
	lines := []string{
		fillAll(t.Digest["period"], "date", end.Format(time.DateOnly)),
		fillAll(t.Digest["counts"], "days", n(d.Days), "allow", n(d.Allow), "ask", n(d.Ask), "deny", n(d.Deny)),
		fillAll(t.Digest["change"], "allow", delta(d.Allow-d.PrevAllow), "ask", delta(d.Ask-d.PrevAsk), "deny", delta(d.Deny-d.PrevDeny)),
		t.rulesLine(d, f),
		fillAll(t.Digest["approvals"], "new", n(d.NewApprovals), "expired", n(d.ExpiredApprovals)),
		fillAll(t.Digest["suggestions"], "count", n(d.Suggestions)),
		t.Digest["dashboard"],
	}
	return Message{Kind: string(KindWeeklyDigest), Title: t.Title[string(KindWeeklyDigest)], Detail: strings.Join(lines, "\n"), At: end.Format(layout), When: end.UTC()}
}

func (t Texts) rulesLine(d DigestData, f Fields) string {
	var items []string
	for _, r := range d.TopRules {
		if id := f.Rule(r.Rule); id != "" {
			items = append(items, fillAll(t.Digest["rule_item"], "rule", id, "count", strconv.Itoa(r.Count)))
		}
	}
	if len(items) == 0 {
		return t.Digest["rules_none"]
	}
	return fillAll(t.Digest["rules"], "rules", strings.Join(items, t.Digest["rule_separator"]))
}

// delta writes a difference with its sign, so a change of zero reads as 0.
func delta(n int) string {
	if n > 0 {
		return "+" + strconv.Itoa(n)
	}
	return strconv.Itoa(n)
}

// fillAll replaces the {name} placeholders of a template.
func fillAll(tpl string, kv ...string) string {
	for i := 0; i+1 < len(kv); i += 2 {
		tpl = strings.ReplaceAll(tpl, "{"+kv[i]+"}", kv[i+1])
	}
	return tpl
}

// announceDigests queues the digest of every channel whose slot has come. The
// state remembers the slot of the last digest per channel, so a second flush
// in the same week queues nothing, a restart changes nothing, and a flush after
// several missed weeks queues one digest. A channel that is seen for the first
// time only records the current slot: turning the digest on does not send last
// week's at once.
func (r *flushRun) announceDigests() {
	if r.s.Digest == nil {
		return
	}
	for name := range r.st.Digests {
		if _, ok := r.s.Settings.Channels[name]; !ok {
			delete(r.st.Digests, name)
		}
	}
	for _, name := range sortedKeys(r.s.Settings.Channels) {
		spec := r.s.Settings.Channels[name]
		if !spec.digestOn() {
			delete(r.st.Digests, name)
			continue
		}
		slot, ok := DigestSlot(*spec.Digest, r.now)
		if !ok {
			continue
		}
		last, seen := r.st.Digests[name]
		switch {
		case !seen:
			r.markDigest(name, slot)
		case slot.After(last):
			ev := Event{ID: KeyedID(slot, "digest|"+name), Kind: KindWeeklyDigest, Channel: name, At: r.now.UTC()}
			if err := r.s.Outbox.Put(Entry{Event: ev}); err == nil {
				r.markDigest(name, slot)
			}
		}
	}
}

func (r *flushRun) markDigest(name string, slot time.Time) {
	if r.st.Digests == nil {
		r.st.Digests = map[string]time.Time{}
	}
	r.st.Digests[name] = slot
}

// digestMessage builds the message of a digest event.
func (r *flushRun) digestMessage(e Event) (Message, error) {
	d, err := r.s.Digest(e.At.In(r.now.Location()))
	if err != nil {
		return Message{}, fmt.Errorf("notify: build the digest: %w", err)
	}
	return r.s.Texts.RenderDigest(d, NewFields(r.s.Cfg), e.At.In(r.now.Location()), r.s.Cfg.TimeLayout), nil
}

// TestDigest sends the digest of the moment to one channel, whatever the
// schedule says, and records nothing about the week: the weekly digest still
// comes. Like [Sender.Test] it needs an enabled channel.
func (s Sender) TestDigest(ctx context.Context, name string) (Result, error) {
	if s.Digest == nil {
		return Result{}, ErrNoDigest
	}
	d, err := s.Digest(s.Now())
	if err != nil {
		return Result{}, fmt.Errorf("notify: build the digest: %w", err)
	}
	now := s.Now()
	return s.sendNow(ctx, name, s.Texts.RenderDigest(d, NewFields(s.Cfg), now, s.Cfg.TimeLayout))
}

// ErrNoDigest means the sender was built without a digest source.
var ErrNoDigest = errors.New("notify: no digest source")
