package uiapp

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/approval"
	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/uiapi"
)

// The doctor texts below are what the real command prints with --message-ids:
// catalog keys with their parameters, which the dashboard words itself.
const (
	doctorEnglish = `{"results":[{"id":"zaslon.audit","status":"warn","detail":"\u0002doctor.zaslon.audit.truncated.detail\u001fpath\u001d/state/audit.jsonl\u0003","fix":"\u0002doctor.zaslon.audit.truncated.fix\u0003"},{"id":"host.popup","status":"warn","detail":"zaslon-popup is not running.","fix":"zaslon popup"}]}`
)

func langRig(t *testing.T) *rig {
	t.Helper()
	r := newRig(t)
	r.run.reply = func(c Cmd) (Result, error) {
		switch {
		case slices.Contains(c.Args, "--list"):
			return Result{Stdout: []byte(classList)}, nil
		case slices.Contains(c.Args, "doctor"):
			return Result{Stdout: []byte(doctorEnglish)}, nil
		}
		return Result{Stdout: []byte(`{}`)}, nil
	}
	if _, err := r.store.AddRelease(approval.NewRelease{Release: approval.Release{Dir: "/work/p"}, TTL: 30 * time.Minute}, now); err != nil {
		t.Fatal(err)
	}
	sus := r.addApproval()
	if err := r.store.Suspend(sus.ID, approval.Suspension{At: now.Format(time.RFC3339), Signal: approval.SignalOutsideProject}); err != nil {
		t.Fatal(err)
	}
	r.seedAudit(
		audit.Entry{Tool: "Bash", Verdict: "allow", Session: "sess-1", Project: "/work/p", Tainted: true},
		audit.Entry{Tool: "Bash", Verdict: "allow", Session: "sess-1", Project: "/work/p", Approval: sus.ID, Shape: sus.Shape},
	)
	return r
}

func cardsOf(t *testing.T, r *rig, ctx context.Context) map[string]uiapi.NeedItem {
	t.Helper()
	n, err := r.b.NeedsYou(ctx)
	if err != nil {
		t.Fatal(err)
	}
	r.validated(t, "NeedsYou", n)
	out := map[string]uiapi.NeedItem{}
	for _, it := range n.Items {
		key := it.Kind
		if it.Kind == "health" {
			key += ":" + it.Ref.ID
		}
		out[key] = it
	}
	return out
}

func param(l string) context.Context {
	return uiapi.WithLang(context.Background(), uiapi.Lang{Param: l})
}

func TestNeedCardsAreWordedInTheLanguageOfTheRequest(t *testing.T) {
	t.Parallel()
	r := langRig(t)

	en := cardsOf(t, r, context.Background())
	if got := en["tool_classification"].Title; got != `Tool "xy_run" was allowed 5 times and has a command field` {
		t.Fatalf("English changed: %q", got)
	}
	if got := en["health:zaslon.audit"].Evidence[2].Value; !strings.HasPrefix(got, "The last line") {
		t.Fatalf("English health detail changed: %q", got)
	}

	de := cardsOf(t, r, param("de"))
	checkDE := map[string]string{
		"tool_classification": "Das Tool „xy_run“ wurde 5-mal erlaubt und hat ein Befehlsfeld",
		"taint":               "Session ",
		"probation_result":    "Genehmigung ",
		"release_expiring":    "directory /work/p endet in 30 Min.",
	}
	for kind, want := range checkDE {
		if !strings.HasPrefix(de[kind].Title, want) {
			t.Errorf("de %s title = %q, want prefix %q", kind, de[kind].Title, want)
		}
	}
	if got := de["probation_result"].Evidence[2].Value; got != "1 Aufruf seit der Erstellung entschärft" {
		t.Errorf("de probation row = %q", got)
	}
	if got := de["probation_result"].Evidence[3].Value; !strings.HasPrefix(got, "ein Aufruf kam aus einem anderen Projekt") {
		t.Errorf("de probation signal = %q", got)
	}
	if got := de["health:host.popup"].Evidence[2].Value; got != "zaslon-popup is not running." {
		// host.popup is not a catalog text of the dashboard set: it stays English.
		t.Errorf("de health of an unknown check = %q", got)
	}
	if got := de["health:zaslon.audit"].Evidence[2].Value; got != "Die letzte Zeile von /state/audit.jsonl ist abgeschnitten." {
		t.Errorf("de health detail = %q", got)
	}
	if got := de["learn_suggestion"].Evidence[0].Label; got != "Erlaubt" {
		t.Errorf("de label = %q", got)
	}

	ru := cardsOf(t, r, param("ru"))
	if got := ru["tool_classification"].Title; got != "Инструмент «xy_run» разрешён 5 раз, у него есть поле команды" {
		t.Errorf("ru class title = %q", got)
	}
	if got := ru["learn_suggestion"].Title; got != "Вы разрешили «Bash git reset --hard <arg>» 4 раза" {
		t.Errorf("ru learn title = %q", got)
	}
	if got := ru["learn_suggestion"].Approve; !strings.HasPrefix(got, "Одобрить на 14 дней:") {
		t.Errorf("ru approve = %q", got)
	}
	if got := ru["learn_suggestion"].Evidence[0].Value; got != "4 раза за 3 дня" {
		t.Errorf("ru plural row = %q", got)
	}
}

func TestHealthTextsAreWordedAgain(t *testing.T) {
	t.Parallel()
	r := langRig(t)
	cases := map[string][2]string{
		"":   {"The last line of /state/audit.jsonl is cut off.", "A crash can cause this. If it happens again, look at who can write the file."},
		"en": {"The last line of /state/audit.jsonl is cut off.", "A crash can cause this. If it happens again, look at who can write the file."},
		"de": {"Die letzte Zeile von /state/audit.jsonl ist abgeschnitten.", "Ein Absturz kann die Ursache sein. Wenn es wieder passiert, prüfen, wer die Datei beschreiben kann."},
		"ru": {"Последняя строка /state/audit.jsonl обрезана.", "Причиной может быть сбой. Если это повторится, проверьте, кто может писать в файл."},
		"xx": {"The last line of /state/audit.jsonl is cut off.", "A crash can cause this. If it happens again, look at who can write the file."},
	}
	for lang, want := range cases {
		h, err := r.b.Health(param(lang))
		if err != nil {
			t.Fatal(err)
		}
		r.validated(t, "Health", h)
		c := h.Checks[0]
		if c.ID != "zaslon.audit" || c.Status != "warn" || c.Message != want[0] || c.FixNote != want[1] || c.Fix != "" {
			t.Errorf("lang %q: %+v", lang, c)
		}
	}
}

func TestLearnSentencesAreWordedAgain(t *testing.T) {
	t.Parallel()
	r := langRig(t)
	r.run.reply = func(Cmd) (Result, error) {
		return Result{Stdout: []byte(`{"schema":1,"suggestions":[{"id":"s1","rule":"git.reset-hard","pack":"git","shape":"Bash git reset --hard <arg>","project":"/work/p","tool":"Bash","runs":4,"distinct_days":3,"first_seen":"2026-11-20T09:00:00Z","last_seen":"2026-12-13T08:00:00Z","suggested_lifetime_seconds":1209600,"reason":"It asked and then ran 4 times on 3 different days (2026-11-20 to 2026-12-13) in /work/p.","why_suggested":{"text":"not a catalog text","min_runs":3,"min_distinct_days":2,"window_days":30}}],"dismissed":[],"approvals":[]}`)}, nil
	}
	l, err := r.b.Learn(param("ru"))
	if err != nil {
		t.Fatal(err)
	}
	s := l.Suggestions[0]
	if want := "Был вопрос, затем вызов выполнился 4 раза за 3 разных дня (с 2026-11-20 по 2026-12-13) в /work/p."; s.Reason != want {
		t.Errorf("reason = %q", s.Reason)
	}
	if s.WhySuggested.Text != "not a catalog text" {
		t.Errorf("a text that no template produced was changed: %q", s.WhySuggested.Text)
	}
	l, _ = r.b.Learn(context.Background())
	if !strings.HasPrefix(l.Suggestions[0].Reason, "It asked and then ran 4 times") {
		t.Errorf("English reason = %q", l.Suggestions[0].Reason)
	}
}

func TestLanguageChoiceOrder(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	ask := func(l uiapi.Lang) string { return r.b.textLanguage(uiapi.WithLang(context.Background(), l)) }

	if got := ask(uiapi.Lang{}); got != "en" {
		t.Errorf("no wish = %q", got)
	}
	if got := ask(uiapi.Lang{Accept: "de-DE,de;q=0.9,en;q=0.5"}); got != "de" {
		t.Errorf("Accept-Language = %q", got)
	}
	if got := ask(uiapi.Lang{Accept: "fr, ja;q=0.4"}); got != "en" {
		t.Errorf("no language the catalog has = %q", got)
	}
	// The language the page shows beats the browser's list.
	if got := ask(uiapi.Lang{Param: "ru", Accept: "de"}); got != "ru" {
		t.Errorf("lang parameter = %q", got)
	}
	if got := ask(uiapi.Lang{Param: "pseudo", Accept: "de"}); got != "de" {
		t.Errorf("a parameter the catalog does not have falls through: %q", got)
	}
	// The saved choice beats the header, and "system" leaves it to the header.
	if _, err := r.b.SaveSettings(context.Background(), actor(), uiapi.SettingsSave{Language: "ru"}); err != nil {
		t.Fatal(err)
	}
	if got := ask(uiapi.Lang{Accept: "de"}); got != "ru" {
		t.Errorf("saved language = %q", got)
	}
	if got := ask(uiapi.Lang{Param: "de", Accept: "en"}); got != "de" {
		t.Errorf("lang parameter over saved language = %q", got)
	}
	if _, err := r.b.SaveSettings(context.Background(), actor(), uiapi.SettingsSave{Language: "en"}); err != nil {
		t.Fatal(err)
	}
	if got := ask(uiapi.Lang{Accept: "de"}); got != "en" {
		t.Errorf("saved English must stay English: %q", got)
	}
	if _, err := r.b.SaveSettings(context.Background(), actor(), uiapi.SettingsSave{Language: "system"}); err != nil {
		t.Fatal(err)
	}
	if got := ask(uiapi.Lang{Accept: "de"}); got != "de" {
		t.Errorf("system = %q", got)
	}
}

func TestReasonAndRuleSummaryFollowTheLanguage(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	cases := map[string][2]string{
		"en": {"pack git", "A scoped release lowered this ask (release.dir)."},
		"de": {"Paket git", "Eine begrenzte Freigabe hat diese Rückfrage entschärft (release.dir)."},
		"ru": {"пакет git", "Этот вопрос снят ограниченным допуском (release.dir)."},
	}
	for lang, want := range cases {
		msg := r.b.msgFor(param(lang))
		if got := ruleSummary(msg, "git.reset-hard"); got != want[0] {
			t.Errorf("%s summary = %q", lang, got)
		}
		if got := reasonText(msg, "release.dir"); got != want[1] {
			t.Errorf("%s reason = %q", lang, got)
		}
		if got := reasonText(msg, "some.code"); got != "some.code" {
			t.Errorf("%s: an unknown code must stay as it is, got %q", lang, got)
		}
	}
}
