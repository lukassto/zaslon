package notify

import (
	"errors"
	"strings"
	"testing"
	"time"
)

const digestSettings = `
version: 1
channels:
  hook:
    type: webhook
    enabled: true
    url: {file: /home/p/hook.url}
    digest: {enabled: true, weekday: mon, hour: 8}
  chat:
    type: webhook
    enabled: true
    url: {file: /home/p/hook.url}
`

// digestWorld is a world with a digest source that counts its calls.
func digestWorld(t *testing.T, doc string) (*world, *int) {
	t.Helper()
	w := newWorld(t, doc)
	_ = w.fs.WriteFile("/home/p/hook.url", []byte("https://hook.example.test/in\n"), 0o600)
	calls := new(int)
	w.digest = func(end time.Time) (DigestData, error) {
		*calls++
		return DigestData{
			Days: 7, Allow: 10, Ask: 3, Deny: 1, PrevAllow: 8, PrevAsk: 5, PrevDeny: 1,
			TopRules: []RuleCount{{"bash.rm", 2}, {"net.curl", 1}}, NewApprovals: 1, Suggestions: 2,
		}, nil
	}
	return w, calls
}

// nextMonday moves the clock to the Monday after the current day at the hour.
func (w *world) at(y int, m time.Month, d, h, minute int) {
	w.clk.t = time.Date(y, m, d, h, minute, 0, 0, time.UTC)
}

func TestDigestSlot(t *testing.T) {
	eight := 8
	spec := DigestSpec{Enabled: true, Weekday: "mon", Hour: &eight}
	tests := []struct {
		name string
		now  time.Time
		want time.Time
	}{
		{"midweek", time.Date(2026, 12, 11, 14, 30, 0, 0, time.UTC), time.Date(2026, 12, 7, 8, 0, 0, 0, time.UTC)},
		{"the slot itself", time.Date(2026, 12, 14, 8, 0, 0, 0, time.UTC), time.Date(2026, 12, 14, 8, 0, 0, 0, time.UTC)},
		{"a minute before", time.Date(2026, 12, 14, 7, 59, 0, 0, time.UTC), time.Date(2026, 12, 7, 8, 0, 0, 0, time.UTC)},
		{"same day later", time.Date(2026, 12, 14, 23, 0, 0, 0, time.UTC), time.Date(2026, 12, 14, 8, 0, 0, 0, time.UTC)},
		{"across the year", time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC), time.Date(2026, 12, 28, 8, 0, 0, 0, time.UTC)},
	}
	for _, tc := range tests {
		got, ok := DigestSlot(spec, tc.now)
		if !ok || !got.Equal(tc.want) {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestDigestSlotUsesTheLocalClock(t *testing.T) {
	zone, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Skip("no time zone database")
	}
	eight := 8
	spec := DigestSpec{Enabled: true, Weekday: "sun", Hour: &eight}
	// 06:30 UTC on Sunday 29 March 2026 is 08:30 local, an hour after the clock moved.
	now := time.Date(2026, 3, 29, 6, 30, 0, 0, time.UTC).In(zone)
	got, _ := DigestSlot(spec, now)
	if got.Hour() != 8 || got.Day() != 29 || got.Location() != zone {
		t.Errorf("slot %v is not 08:00 local on the 29th", got)
	}
	// The same instant seen from New York is still Sunday, 02:30, so the slot is a week earlier.
	ny, _ := time.LoadLocation("America/New_York")
	if got, _ := DigestSlot(spec, now.In(ny)); got.Day() != 22 {
		t.Errorf("slot %v is not on the 22nd", got)
	}
}

func TestDigestSlotRefusesBadSpecs(t *testing.T) {
	if _, ok := DigestSlot(DigestSpec{Weekday: "xyz"}, time.Now()); ok {
		t.Error("an unknown weekday gave a slot")
	}
}

func TestDigestIsOffByDefault(t *testing.T) {
	w, calls := digestWorld(t, oneChannel)
	w.at(2026, 12, 14, 8, 5)
	w.flush()
	w.at(2026, 12, 21, 8, 5)
	if rep := w.flush(); rep.Sent != 0 || *calls != 0 || len(w.tr.requests) != 0 {
		t.Errorf("report %+v, source calls %d", rep, *calls)
	}
}

func TestDigestFirstFlushOnlyRemembersTheWeek(t *testing.T) {
	w, calls := digestWorld(t, digestSettings)
	if rep := w.flush(); rep.Sent != 0 || len(w.tr.requests) != 0 || *calls != 0 {
		t.Fatalf("turning the digest on sent last week's: %+v", rep)
	}
	st, _ := w.sender().State.Load()
	if st.Digests["hook"].IsZero() || len(st.Digests) != 1 {
		t.Errorf("state %+v", st.Digests)
	}
}

func TestDigestIsSentOncePerWeekAndSurvivesARestart(t *testing.T) {
	w, calls := digestWorld(t, digestSettings)
	w.flush()
	w.at(2026, 12, 14, 8, 5)
	if rep := w.flush(); rep.Sent != 1 || len(w.tr.requests) != 1 {
		t.Fatalf("the digest did not go out: %+v", rep)
	}
	for _, d := range []int{9, 10, 12} {
		w.at(2026, 12, 14, d, 0)
		w.flush() // each call builds a new Sender on the same files: a restart
	}
	w.at(2026, 12, 18, 12, 0)
	w.flush()
	if len(w.tr.requests) != 1 || *calls != 1 || w.queued() != 0 {
		t.Errorf("requests %d, source calls %d, queued %d", len(w.tr.requests), *calls, w.queued())
	}
	w.at(2026, 12, 21, 8, 1)
	w.flush()
	if len(w.tr.requests) != 2 {
		t.Errorf("the next week sent %d in total", len(w.tr.requests))
	}
	body := string(w.tr.requests[0].Body)
	for _, want := range []string{
		"Zaslon: weekly digest", "Last 7 days: 10 allowed, 3 asked, 1 denied", "allowed +2, asked -2, denied 0",
		"bash.rm (2), net.curl (1)", "Approvals: 1 new, 0 expired", "Open learn suggestions: 2", "zaslon ui",
	} {
		if !strings.Contains(body, strings.ReplaceAll(want, "\n", `\n`)) {
			t.Errorf("the message lacks %q: %s", want, body)
		}
	}
}

func TestDigestOfSeveralMissedWeeksIsOneMessage(t *testing.T) {
	w, _ := digestWorld(t, digestSettings)
	w.flush()
	w.at(2027, 1, 6, 12, 0) // four Mondays later
	w.flush()
	w.flush()
	if len(w.tr.requests) != 1 {
		t.Errorf("sent %d messages for the missed weeks", len(w.tr.requests))
	}
}

func TestDigestWaitsForQuietHours(t *testing.T) {
	doc := digestSettings + "quiet_hours: {from: \"06:00\", to: \"10:00\"}\n"
	w, _ := digestWorld(t, doc)
	w.flush()
	w.at(2026, 12, 14, 8, 5)
	if rep := w.flush(); rep.Sent != 0 || rep.Held != 1 || w.queued() != 1 {
		t.Fatalf("quiet hours did not hold the digest: %+v", rep)
	}
	w.at(2026, 12, 14, 10, 5)
	if rep := w.flush(); rep.Sent != 1 || w.queued() != 0 {
		t.Fatalf("the digest did not follow the quiet hours: %+v", rep)
	}
}

func TestDigestMayBeAllowedInQuietHours(t *testing.T) {
	doc := digestSettings + "quiet_hours: {from: \"06:00\", to: \"10:00\", allow: [weekly_digest]}\n"
	w, _ := digestWorld(t, doc)
	w.flush()
	w.at(2026, 12, 14, 8, 5)
	if rep := w.flush(); rep.Sent != 1 {
		t.Errorf("%+v", rep)
	}
}

func TestDigestRespectsTheRateLimit(t *testing.T) {
	doc := digestSettings + "rate_limit: {max: 1, per: 1h}\n"
	w, _ := digestWorld(t, doc)
	w.flush()
	w.set.Routes = map[Kind]Route{KindSecretRedacted: {To: []string{"hook"}}}
	w.at(2026, 12, 14, 8, 5)
	w.queue(KindSecretRedacted, "", "app")
	rep := w.flush()
	if rep.Sent != 1 || rep.Held < 1 {
		t.Fatalf("the limit of one send per hour did not hold: %+v", rep)
	}
	w.at(2026, 12, 14, 9, 30)
	if rep := w.flush(); rep.Sent < 1 {
		t.Errorf("the held message did not follow: %+v", rep)
	}
	if len(w.tr.requests) != 2 {
		t.Errorf("sent %d", len(w.tr.requests))
	}
}

func TestDigestGoesToItsOwnChannelOnly(t *testing.T) {
	doc := strings.Replace(digestSettings, "    url: {file: /home/p/hook.url}\n", "    url: {file: /home/p/hook.url}\n    digest: {enabled: true}\n", 2)
	doc = strings.Replace(doc, "    digest: {enabled: true}\n    digest: {enabled: true, weekday: mon, hour: 8}\n", "    digest: {enabled: true, weekday: mon, hour: 8}\n", 1)
	w, _ := digestWorld(t, doc)
	w.flush()
	w.at(2026, 12, 14, 8, 5)
	if rep := w.flush(); rep.Sent != 2 || len(w.tr.requests) != 2 {
		t.Errorf("each channel gets exactly one digest: %+v", rep)
	}
}

func TestDigestDefaultsFillWeekdayAndHour(t *testing.T) {
	doc := strings.Replace(digestSettings, "digest: {enabled: true, weekday: mon, hour: 8}", "digest: {enabled: true}", 1)
	w, _ := digestWorld(t, doc)
	d := w.set.Channels["hook"].Digest
	if d.Weekday != "mon" || d.Hour == nil || *d.Hour != 8 {
		t.Errorf("defaults %+v", d)
	}
}

func TestDigestHourZeroIsMidnight(t *testing.T) {
	doc := strings.Replace(digestSettings, "hour: 8", "hour: 0", 1)
	w, _ := digestWorld(t, doc)
	if d := w.set.Channels["hook"].Digest; *d.Hour != 0 {
		t.Errorf("hour %d", *d.Hour)
	}
}

func TestDigestTurnedOffForgetsTheWeek(t *testing.T) {
	w, _ := digestWorld(t, digestSettings)
	w.flush()
	w.set.Channels["hook"] = ChannelSpec{Type: TypeWebhook, Enabled: true, URL: w.set.Channels["hook"].URL}
	w.at(2026, 12, 14, 8, 5)
	w.flush()
	st, _ := w.sender().State.Load()
	if len(st.Digests) != 0 || len(w.tr.requests) != 0 {
		t.Errorf("state %+v requests %d", st.Digests, len(w.tr.requests))
	}
}

func TestDigestSourceFailureIsRetried(t *testing.T) {
	w, _ := digestWorld(t, digestSettings)
	fail := true
	w.digest = func(time.Time) (DigestData, error) {
		if fail {
			return DigestData{}, errors.New("log unreadable")
		}
		return DigestData{Days: 7}, nil
	}
	w.flush()
	w.at(2026, 12, 14, 8, 5)
	if rep := w.flush(); rep.Failed != 1 || rep.Sent != 0 || w.queued() != 1 {
		t.Fatalf("%+v", rep)
	}
	fail = false
	if rep := w.flush(); rep.Sent != 1 || w.queued() != 0 {
		t.Errorf("%+v", rep)
	}
}

func TestTestDigestSendsNowAndKeepsTheWeek(t *testing.T) {
	w, _ := digestWorld(t, digestSettings)
	w.flush()
	before, _ := w.sender().State.Load()
	res, err := w.sender().TestDigest(t.Context(), "hook")
	if err != nil || !res.OK || len(w.tr.requests) != 1 {
		t.Fatalf("%+v %v", res, err)
	}
	after, _ := w.sender().State.Load()
	if !after.Digests["hook"].Equal(before.Digests["hook"]) {
		t.Error("a test digest changed the week that is remembered")
	}
	if _, err := w.sender().TestDigest(t.Context(), "nope"); !errors.Is(err, ErrUnknownChannel) {
		t.Errorf("err %v", err)
	}
	w.digest = nil
	if _, err := w.sender().TestDigest(t.Context(), "hook"); !errors.Is(err, ErrNoDigest) {
		t.Errorf("err %v", err)
	}
}

func TestDigestSettingsAreChecked(t *testing.T) {
	cfg := mustConfig(t)
	for name, c := range map[string]struct{ doc, want string }{
		"weekday": {strings.Replace(digestSettings, "weekday: mon", "weekday: monday", 1), "channels.hook.digest.weekday"},
		"hour":    {strings.Replace(digestSettings, "hour: 8", "hour: 24", 1), "channels.hook.digest.hour"},
		"route":   {digestSettings + "routes:\n  weekly_digest: {to: [hook]}\n", "routes.weekly_digest"},
		"key":     {strings.Replace(digestSettings, "hour: 8}", "hour: 8, day: 1}", 1), "line"},
	} {
		_, err := ParseSettings(cfg, []byte(c.doc))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestRenderDigestKeepsOnlyCountsAndPlainRuleIds(t *testing.T) {
	cfg := mustConfig(t)
	d := DigestData{Days: 7, Ask: 1, TopRules: []RuleCount{{"rm -rf /; echo SECRET", 9}, {"Bash.Upper", 4}, {"good.rule", 2}}}
	m := mustTexts(t).RenderDigest(d, NewFields(cfg), time.Date(2026, 12, 14, 8, 0, 0, 0, time.UTC), cfg.TimeLayout)
	if strings.Contains(m.Detail, "SECRET") || strings.Contains(m.Detail, "rm -rf") || strings.Contains(m.Detail, "Upper") {
		t.Errorf("an unfit rule id got through: %s", m.Detail)
	}
	if !strings.Contains(m.Detail, "good.rule (2)") || m.Kind != "weekly_digest" || !strings.HasPrefix(m.Detail, "Week up to 2026-12-14\n") {
		t.Errorf("%q", m.Detail)
	}
	if none := mustTexts(t).RenderDigest(DigestData{Days: 7}, NewFields(cfg), time.Now(), cfg.TimeLayout); !strings.Contains(none.Detail, "none") {
		t.Errorf("%q", none.Detail)
	}
}

func TestParseEntryNeedsAChannelForADigestOnly(t *testing.T) {
	cfg := mustConfig(t)
	id := KeyedID(time.Date(2026, 12, 14, 8, 0, 0, 0, time.UTC), "digest|hook")
	good := `{"id":"` + id + `","kind":"weekly_digest","channel":"hook","at":"2026-12-14T08:05:00Z"}`
	if _, err := ParseEntry(cfg, id+".json", []byte(good)); err != nil {
		t.Errorf("a valid digest: %v", err)
	}
	for name, doc := range map[string]string{
		"digest without channel": `{"id":"` + id + `","kind":"weekly_digest","at":"2026-12-14T08:05:00Z"}`,
		"ask with channel":       `{"id":"` + id + `","kind":"ask_waiting","channel":"hook","at":"2026-12-14T08:05:00Z"}`,
		"channel with a space":   `{"id":"` + id + `","kind":"weekly_digest","channel":"a b","at":"2026-12-14T08:05:00Z"}`,
	} {
		if _, err := ParseEntry(cfg, id+".json", []byte(doc)); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}
