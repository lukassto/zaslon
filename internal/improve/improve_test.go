package improve

import (
	"errors"
	"net/url"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/approval"
)

func cfg(t *testing.T) Config {
	t.Helper()
	c, err := DefaultConfig("owner/repo")
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func shaper(t *testing.T) *approval.Shaper {
	t.Helper()
	ac, err := approval.DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	return approval.NewShaper(ac)
}

var th = Threshold{MinCount: 5, MinDistinctDays: 2}

func TestCandidatesMergeProjectsAndAnonymise(t *testing.T) {
	ev := []Evidence{
		{Rule: "cloud.s3-sync", Shape: "Bash aws s3 sync <path> <url:acme-prod.example.com>", Ran: 3, Days: []string{"2026-12-01"}},
		{Rule: "cloud.s3-sync", Shape: "Bash aws s3 sync <path> <url:acme-prod.example.com>", Ran: 3, Days: []string{"2026-12-02"}},
	}
	got := Candidates(ev, th, nil, []string{"acme"})
	if len(got) != 1 {
		t.Fatalf("candidates = %+v", got)
	}
	c := got[0]
	if c.Count != 6 || c.Days != 2 || c.Verdict != "ask" || c.Kind != KindFalseAlarm || c.Shape != "Bash aws s3 sync <path> <url>" {
		t.Errorf("candidate = %+v", c)
	}
}

func TestCandidatesSkips(t *testing.T) {
	base := Evidence{Rule: "git.x", Shape: "Bash git x <arg>", Ran: 9, Days: []string{"a", "b"}}
	known := func(s string) bool { return s == "Bash git known <arg>" }
	tainted, few, oneDay, isKnown := base, base, base, base
	tainted.Tainted = true
	few.Ran = 2
	oneDay.Days = []string{"a"}
	isKnown.Shape = "Bash git known <arg>"
	if got := Candidates([]Evidence{tainted, few, oneDay, isKnown, {Rule: "git.y", Ran: 0}}, th, known, nil); len(got) != 0 {
		t.Errorf("candidates = %+v", got)
	}
	if got := Candidates([]Evidence{base}, th, known, nil); len(got) != 1 {
		t.Errorf("the plain candidate was dropped: %+v", got)
	}
}

func TestMissed(t *testing.T) {
	sh := shaper(t)
	c, err := Missed(sh, "rm -rf /home/alice/acme-site/build", false, nil, []string{"alice", "acme"})
	if err != nil || c.Shape != "Bash rm -rf <path>" || c.Verdict != "allow" || c.Kind != KindMissed {
		t.Errorf("candidate = %+v, %v", c, err)
	}
	if _, err := Missed(sh, "rm x", true, nil, nil); !errors.Is(err, ErrStopped) {
		t.Errorf("stopped = %v", err)
	}
	if _, err := Missed(sh, "ls | sh", false, nil, nil); !errors.Is(err, ErrNotShapeable) {
		t.Errorf("pipeline = %v", err)
	}
	known := func(s string) bool { return s == "Bash rm -rf <path>" }
	if _, err := Missed(sh, "rm -rf /tmp/x", false, known, nil); !errors.Is(err, ErrKnown) {
		t.Errorf("known = %v", err)
	}
}

func TestAnonymiseRedactsSecrets(t *testing.T) {
	secret := "AKIA" + "QWERTYUIOP" + "ASDFGH"
	if got := Anonymise("Bash echo "+secret, nil); strings.Contains(got, secret) {
		t.Errorf("secret survived: %q", got)
	}
}

func TestReportRenderings(t *testing.T) {
	c := cfg(t)
	r := Report{Candidate: Candidate{Kind: KindFalseAlarm, Rule: "git.force-push", Verdict: "ask", Shape: "Bash git push --force origin <arg>", Count: 7, Days: 3}, Version: "1.2.3", OS: "darwin"}
	md := r.Markdown(c)
	for _, want := range []string{"git.force-push", "Verdict: ask", "7 runs on 3 days", "Zaslon: 1.2.3", "OS: darwin", "Bash git push --force origin <arg>"} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown lacks %q:\n%s", want, md)
		}
	}
	link, err := r.URL(c)
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(link)
	q := u.Query()
	if u.Host != "github.com" || u.Path != "/owner/repo/issues/new" || q.Get("template") != "rule-feedback.yml" ||
		q.Get("rule") != "git.force-push" || q.Get("shape") != "Bash git push --force origin <arg>" || q.Get("version") != "1.2.3" || q.Get("os") != "darwin" ||
		q.Get("kind") != c.Kinds[KindFalseAlarm].Label {
		t.Errorf("url = %s", link)
	}
}

func TestMissedReportNamesNoRule(t *testing.T) {
	c := cfg(t)
	r := Report{Candidate: Candidate{Kind: KindMissed, Verdict: "allow", Shape: "Bash x", Count: 1, Days: 1}}
	if !strings.Contains(r.Title(c), "dangerous command") || !strings.Contains(r.Markdown(c), c.NoRule) {
		t.Errorf("title %q, markdown %q", r.Title(c), r.Markdown(c))
	}
}

func TestURLTooLongIsAnError(t *testing.T) {
	c := cfg(t)
	c.Issue.MaxURLBytes = 600
	r := Report{Candidate: Candidate{Kind: KindFalseAlarm, Rule: "a.b", Verdict: "ask", Shape: strings.Repeat("x ", 400), Count: 1, Days: 1}}
	if _, err := r.URL(c); err == nil {
		t.Error("a too long URL was cut silently")
	}
}

func TestFormTemplateMatchesTheFieldIds(t *testing.T) {
	c := cfg(t)
	r := Report{Candidate: Candidate{Kind: KindMissed, Verdict: "allow", Shape: "Bash x", Count: 1, Days: 1}, Version: "v", OS: "o"}
	link, _ := r.URL(c)
	u, _ := url.Parse(link)
	form := readTemplate(t)
	for key := range u.Query() {
		if key == "template" || key == "title" {
			continue
		}
		if !strings.Contains(form, "id: "+key+"\n") {
			t.Errorf("rule-feedback.yml has no field with the id %q", key)
		}
	}
	for _, k := range c.Kinds {
		if !strings.Contains(form, `"`+k.Label+`"`) {
			t.Errorf("rule-feedback.yml has no dropdown option %q", k.Label)
		}
	}
}
