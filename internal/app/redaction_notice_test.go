package app

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

type redactionNotify struct {
	fakeNotify
	notices []RedactionNotice
}

func (f *redactionNotify) NotifyRedaction(_ context.Context, n RedactionNotice) {
	f.notices = append(f.notices, n)
}

// sidecarTaint is a taint store that also keeps per-session files.
type sidecarTaint struct {
	fakeTaint
	files  map[string][]byte
	suffix string
	err    error
}

func (s *sidecarTaint) ReadSidecar(session, suffix string) ([]byte, error) {
	return s.files[session+suffix], s.err
}

func (s *sidecarTaint) UpdateSidecar(session, suffix string, fn func([]byte) ([]byte, error)) error {
	if s.err != nil {
		return s.err
	}
	s.suffix = suffix
	out, err := fn(s.files[session+suffix])
	if err != nil {
		return err
	}
	if s.files == nil {
		s.files = map[string][]byte{}
	}
	s.files[session+suffix] = out
	return nil
}

func noticeRig(t *testing.T) (*rig, *redactionNotify, *sidecarTaint) {
	t.Helper()
	r := newRig(t)
	n, st := &redactionNotify{}, &sidecarTaint{}
	r.ev.d.Notify, r.ev.d.Taint = n, st
	return r, n, st
}

const (
	noticeKey   = "AKIA" + "QWERTYUIOP" + "ASDFGH"
	redactedOut = `{"stdout":"k=%s","stderr":"","interrupted":false,"isImage":false}`
)

func bashOut(secret string) string {
	return post("Bash", `{"command":"env"}`, strings.Replace(redactedOut, "%s", secret, 1))
}

func TestRedactionNoticeNamesLabelsToolSessionAndAgentType(t *testing.T) {
	r, n, st := noticeRig(t)
	doc := strings.Replace(bashOut(noticeKey), `"session_id":"s"`, `"session_id":"sess-1","agent_id":"a1","agent_type":"researcher"`, 1)
	res := r.ev.Post(context.Background(), input(t, doc))
	if !res.Changed || len(n.notices) != 1 {
		t.Fatalf("changed %v, notices %+v", res.Changed, n.notices)
	}
	got := n.notices[0]
	if got.Tool != "Bash" || got.Session != "sess-1" || got.AgentType != "researcher" || !got.Subagent || len(got.Labels) == 0 {
		t.Errorf("notice = %+v", got)
	}
	if strings.Contains(mustJSON(t, got), noticeKey) {
		t.Errorf("the notice holds the secret: %+v", got)
	}
	if st.suffix != notifiedSuffix {
		t.Errorf("suffix = %q", st.suffix)
	}
	if !slices.IsSorted(got.Labels) {
		t.Errorf("labels are not sorted: %v", got.Labels)
	}
}

func TestRedactionNoticeIsSentOncePerSessionAndLabel(t *testing.T) {
	r, n, _ := noticeRig(t)
	send := func(session, secret string) {
		doc := strings.Replace(bashOut(secret), `"session_id":"s"`, `"session_id":"`+session+`"`, 1)
		r.ev.Post(context.Background(), input(t, doc))
	}
	send("one", noticeKey)
	send("one", noticeKey) // the same label in the same session: no second notice
	if len(n.notices) != 1 {
		t.Fatalf("notices after a repeat = %d", len(n.notices))
	}
	send("two", noticeKey) // another session announces it again
	if len(n.notices) != 2 {
		t.Fatalf("notices for a second session = %d", len(n.notices))
	}
	send("one", "glpat-"+"x7Kq9Zm2Vb4Nc8Wd5Rt3") // a new label in the first session
	if len(n.notices) != 3 || slices.Equal(n.notices[2].Labels, n.notices[0].Labels) {
		t.Fatalf("notices for a new label: %+v", n.notices)
	}
}

func TestRedactionNoticeBenignTwins(t *testing.T) {
	// Output without a secret, a tool that ran, and a notifier that cannot be
	// told about redactions: no notice and no failure.
	r, n, _ := noticeRig(t)
	r.ev.Post(context.Background(), input(t, bashOut("nothing to see")))
	if len(n.notices) != 0 {
		t.Errorf("notice for a clean output: %+v", n.notices)
	}
	plain := newRig(t)
	if res := plain.ev.Post(context.Background(), input(t, bashOut(noticeKey))); !res.Changed || len(plain.notify.got) != 0 {
		t.Errorf("a notifier without the redaction interface: %+v %+v", res, plain.notify.got)
	}
	none := newRig(t)
	none.ev.d.Notify = nil
	if res := none.ev.Post(context.Background(), input(t, bashOut(noticeKey))); !res.Changed {
		t.Errorf("no notifier: %+v", res)
	}
}

func TestRedactionNoticeWhenTheOutputCannotBeReplaced(t *testing.T) {
	r, n, _ := noticeRig(t)
	doc := post("Read", `{"file_path":"/work/proj/x"}`, mustJSON(t, map[string]any{"file": map[string]any{"content": noticeKey}}))
	res := r.ev.Post(context.Background(), input(t, doc))
	if res.Changed || len(n.notices) != 1 || n.notices[0].Tool != "Read" || n.notices[0].Subagent {
		t.Errorf("changed %v, notices %+v", res.Changed, n.notices)
	}
}

func TestRedactionNoticeFailsOpenToNoticing(t *testing.T) {
	// A record that cannot be written means every label counts as new: a leak
	// is not kept quiet because the bookkeeping failed.
	r, n, st := noticeRig(t)
	st.err = errBoom
	r.ev.Post(context.Background(), input(t, bashOut(noticeKey)))
	r.ev.Post(context.Background(), input(t, bashOut(noticeKey)))
	if len(n.notices) != 2 || len(r.errs) == 0 {
		t.Errorf("notices %d, errors %v", len(n.notices), r.errs)
	}
	// A damaged record is replaced, not trusted.
	r2, n2, st2 := noticeRig(t)
	st2.files = map[string][]byte{"s" + notifiedSuffix: []byte("{not json")}
	r2.ev.Post(context.Background(), input(t, bashOut(noticeKey)))
	if len(n2.notices) != 1 {
		t.Fatalf("notices = %d", len(n2.notices))
	}
	var kept []string
	if err := json.Unmarshal(st2.files["s"+notifiedSuffix], &kept); err != nil || len(kept) == 0 {
		t.Errorf("record = %q, %v", st2.files["s"+notifiedSuffix], err)
	}
}

func TestRedactionNoticeWithoutASessionOrFiles(t *testing.T) {
	r, n, _ := noticeRig(t)
	doc := strings.Replace(bashOut(noticeKey), `"session_id":"s",`, "", 1)
	r.ev.Post(context.Background(), input(t, doc))
	r.ev.Post(context.Background(), input(t, doc))
	if len(n.notices) != 2 {
		t.Errorf("without a session id nothing can be deduplicated: %d notices", len(n.notices))
	}
	r2 := newRig(t)
	n2 := &redactionNotify{}
	r2.ev.d.Notify = n2 // the fake taint store has no session files
	r2.ev.Post(context.Background(), input(t, bashOut(noticeKey)))
	if len(n2.notices) != 1 {
		t.Errorf("without session files: %d notices", len(n2.notices))
	}
}

func TestRedactionNoticeKeepsTheRecordBounded(t *testing.T) {
	r, _, st := noticeRig(t)
	labels := make([]string, 0, maxNotifiedLabels+50)
	for i := range maxNotifiedLabels + 50 {
		labels = append(labels, "label-"+strings.Repeat("x", i%5)+string(rune('a'+i%26))+string(rune('a'+(i/26)%26))+string(rune('a'+(i/676)%26)))
	}
	slices.Sort(labels)
	labels = slices.Compact(labels)
	fresh := r.ev.newLabels("big", labels)
	if len(fresh) != len(labels) {
		t.Fatalf("fresh = %d of %d", len(fresh), len(labels))
	}
	var kept []string
	if err := json.Unmarshal(st.files["big"+notifiedSuffix], &kept); err != nil || len(kept) > maxNotifiedLabels {
		t.Errorf("record has %d labels, err %v", len(kept), err)
	}
}
