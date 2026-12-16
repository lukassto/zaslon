package uiapp

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/doctor"
	"github.com/lukassto/zaslon/internal/messages"
)

// markedDoctor is what `zaslon doctor --json --message-ids` prints for a
// missing hook: two host checks as message ids, one check of Zaslon itself as
// an English sentence.
const markedDoctor = "{\"results\":[" +
	"{\"id\":\"host.hook.pre\",\"title\":\"\\u0002title.host.hook.pre\\u0003\",\"status\":\"fail\",\"detail\":\"\\u0002registered.none.detail\\u0003\",\"fix\":\"\\u0002registered.none.fix\\u001fhint\\u001dzaslon init\\u0003\"}," +
	"{\"id\":\"host.matcher\",\"status\":\"warn\",\"detail\":\"\\u0002matcher.warn.detail\\u001fgaps\\u001d\\u0002matcher.misses\\u001fevent\\u001dPreToolUse\\u001fscope\\u001duser\\u001ftool\\u001dRead\\u0003\\u0003\",\"fix\":\"\"}," +
	"{\"id\":\"zaslon.config\",\"status\":\"ok\",\"detail\":\"Configuration file /tmp/c.yml loaded.\",\"fix\":\"\"}]}"

func (r *rig) markedDoctor() {
	r.run.reply = func(c Cmd) (Result, error) {
		if !slices.Contains(c.Args, "doctor") {
			return Result{Stdout: []byte(`{}`)}, nil
		}
		if !slices.Contains(c.Args, "--message-ids") {
			return Result{Stdout: []byte(`{"results":[]}`)}, nil
		}
		return Result{Stdout: []byte(markedDoctor)}, nil
	}
}

// TestHealthChecksAreWordedInTheLanguageOfTheRequest: details and fixes of the
// host checks come from the language tables, with the placeholders filled by
// the doctor's values, and English, an unknown language and a missing
// translation keep the doctor's English.
func TestHealthChecksAreWordedInTheLanguageOfTheRequest(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.markedDoctor()
	locales, _ := messages.SourceLocales()

	en, err := r.b.Health(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if en.Checks[0].Message != "no Zaslon hook is registered, so Claude Code runs this tool event unguarded." || en.Checks[0].Fix != "zaslon init" || en.Checks[0].FixNote != "Run zaslon init." {
		t.Fatalf("English changed: %+v", en.Checks[0])
	}
	if en.Checks[1].Message != "PreToolUse in user misses Read." {
		t.Errorf("nested English = %q", en.Checks[1].Message)
	}
	for _, tag := range []string{"de", "ru"} {
		h, err := r.b.Health(param(tag))
		if err != nil {
			t.Fatal(err)
		}
		if want := locales[tag][messages.HealthKey("registered.none.detail")]; h.Checks[0].Message != want {
			t.Errorf("%s detail = %q, want %q", tag, h.Checks[0].Message, want)
		}
		// The box carries the command alone in every language; the sentence is the note.
		if h.Checks[0].Fix != "zaslon init" || h.Checks[0].FixNote == en.Checks[0].FixNote || !strings.Contains(h.Checks[0].FixNote, "zaslon init") {
			t.Errorf("%s fix = %q, note = %q", tag, h.Checks[0].Fix, h.Checks[0].FixNote)
		}
		if got := h.Checks[1].Message; !strings.Contains(got, "PreToolUse") || !strings.Contains(got, "Read") || got == en.Checks[1].Message {
			t.Errorf("%s nested detail = %q", tag, got)
		}
		if h.Checks[0].ID != "host.hook.pre" || h.Checks[0].Status != "fail" {
			t.Errorf("%s: id and status must stay codes: %+v", tag, h.Checks[0])
		}
		if strings.ContainsAny(h.Checks[2].Message+h.Checks[0].FixNote, "\x02\x03\x1f\x1d") {
			t.Errorf("%s: a mark is left in the text", tag)
		}
	}
	// A language without a table is answered in English.
	other, _ := r.b.Health(param("fr"))
	if other.Checks[0].Message != en.Checks[0].Message || other.Checks[1].Message != en.Checks[1].Message {
		t.Errorf("fr = %+v", other.Checks)
	}
}

func TestNeedsYouHealthCardsAreWordedInTheLanguageOfTheRequest(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.markedDoctor()
	locales, _ := messages.SourceLocales()
	cards := func(ctx context.Context) (title, detail string) {
		n, err := r.b.NeedsYou(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, it := range n.Items {
			if it.Ref.ID == "host.hook.pre" {
				return it.Title, it.Detail
			}
		}
		t.Fatal("no card for host.hook.pre")
		return "", ""
	}
	_, enDetail := cards(context.Background())
	if !strings.HasPrefix(enDetail, "no Zaslon hook") {
		t.Fatalf("English detail = %q", enDetail)
	}
	for _, tag := range []string{"de", "ru"} {
		title, detail := cards(param(tag))
		want := locales[tag][messages.HealthKey("registered.none.detail")]
		if detail != want || !strings.Contains(title, "host.hook.pre") {
			t.Errorf("%s card = %q / %q", tag, title, detail)
		}
	}
}

// TestMissingHealthTranslationFallsBackToEnglish: a text that a language has
// not translated yet keeps the doctor's English, down to the nested one.
func TestMissingHealthTranslationFallsBackToEnglish(t *testing.T) {
	t.Parallel()
	en, err := messages.Default()
	if err != nil {
		t.Fatal(err)
	}
	partial := en.WithLocales(map[string]map[string]string{"de": {
		messages.HealthKey("matcher.warn.detail"): "Lücken: {gaps}.",
	}}).For("de")
	tr := partial.(messages.Translator)
	lookup := func(id string) (string, bool) { return tr.Translation(messages.HealthKey(id)) }
	marked := "\x02matcher.warn.detail\x1fgaps\x1d\x02matcher.misses\x1fevent\x1dPre\x1fscope\x1duser\x1ftool\x1dRead\x03\x03"
	if got := doctor.Decode(marked, lookup); got != "Lücken: Pre in user misses Read." {
		t.Errorf("got %q", got)
	}
}

// TestChecksOfZaslonAndTheirItemsAreWordedPerItem: the check texts of Zaslon
// itself are marked like the host ones, so each joined item is worded alone.
func TestChecksOfZaslonAndTheirItemsAreWordedPerItem(t *testing.T) {
	t.Parallel()
	item := "\x02doctor.zaslon.policy.files.item_loaded\x1fpath\x1d/u/a.yml\x1fauthority\x1duser\x1fpin\x1d\x02doctor.zaslon.policy.files.pin_none\x03\x1frules\x1d3\x03"
	r := newRig(t)
	r.run.reply = func(c Cmd) (Result, error) {
		if !slices.Contains(c.Args, "doctor") {
			return Result{Stdout: []byte(`{}`)}, nil
		}
		raw, _ := json.Marshal(map[string]any{"results": []map[string]string{{"id": "zaslon.policy.files", "status": "ok", "detail": item + "; " + item, "fix": ""}}})
		return Result{Stdout: raw}, nil
	}
	for tag, want := range map[string]string{
		"":   "/u/a.yml (user, no pin needed, 3 rules); /u/a.yml (user, no pin needed, 3 rules)",
		"de": "/u/a.yml (user, keine Anheftung nötig, 3 Regeln); /u/a.yml (user, keine Anheftung nötig, 3 Regeln)",
		"ru": "/u/a.yml (user, закрепление не нужно, правил: 3); /u/a.yml (user, закрепление не нужно, правил: 3)",
	} {
		h, err := r.b.Health(param(tag))
		if err != nil {
			t.Fatal(err)
		}
		if got := h.Checks[0].Message; got != want {
			t.Errorf("%q: got %q, want %q", tag, got, want)
		}
	}
}
