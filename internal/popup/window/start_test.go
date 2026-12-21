package window

import (
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/popup/conf"
	"github.com/lukassto/zaslon/internal/popup/look"
)

// scriptedChild answers each FirstLine call from a list and remembers the waits it was given.
type scriptedChild struct {
	fakeChild
	steps []step
	waits []time.Duration
}

type step struct {
	line     string
	timedOut bool
}

func (c *scriptedChild) FirstLine(wait time.Duration) (string, bool) {
	c.waits = append(c.waits, wait)
	if len(c.steps) == 0 {
		return "", true
	}
	s := c.steps[0]
	c.steps = c.steps[1:]
	return s.line, s.timedOut
}

func TestScriptThatNeverStartsIsKilledAfterTheShortStartWait(t *testing.T) {
	child := &scriptedChild{steps: []step{{timedOut: true}}}
	r, _ := runnerFor(t, &child.fakeChild, &fakePlayer{}, nil)
	r.Spawn = func([]string) (Child, error) { return child, nil }
	res := r.Ask(sampleRequest(t, true), 300)
	if res.Reason != ReasonStartTimeout || res.Answer != nil {
		t.Fatalf("result %+v", res)
	}
	if !child.killed {
		t.Error("the stuck script was not killed")
	}
	if len(child.waits) != 1 || child.waits[0] != 15*time.Second {
		t.Errorf("waited %v, want one wait of the configured 15 s", child.waits)
	}
}

func TestStartedLineThenAnswerWaitsTheFullTimeForTheAnswer(t *testing.T) {
	child := &scriptedChild{steps: []step{{line: StartedMarker}, {line: "1"}}}
	child.ended = true
	r, _ := runnerFor(t, &child.fakeChild, &fakePlayer{}, nil)
	r.Spawn = func([]string) (Child, error) { return child, nil }
	res := r.Ask(sampleRequest(t, true), 300)
	if res.Reason != ReasonAnswered || res.Answer == nil || res.Answer.Kind != "allow_once" {
		t.Fatalf("result %+v", res)
	}
	if len(child.waits) != 2 || child.waits[0] != 15*time.Second || child.waits[1] <= 300*time.Second {
		t.Errorf("waits %v", child.waits)
	}
}

func TestStartedThenSilenceIsTheNormalTimeoutNotAStartFailure(t *testing.T) {
	child := &scriptedChild{steps: []step{{line: StartedMarker}, {timedOut: true}}}
	r, _ := runnerFor(t, &child.fakeChild, &fakePlayer{}, nil)
	r.Spawn = func([]string) (Child, error) { return child, nil }
	res := r.Ask(sampleRequest(t, true), 300)
	if res.Reason != ReasonTimeout || !child.killed {
		t.Errorf("result %+v killed %v", res, child.killed)
	}
}

func TestStartedThenTimeoutMarkerBecomesTheReminder(t *testing.T) {
	child := &scriptedChild{steps: []step{{line: StartedMarker}, {line: TimeoutMarker}}}
	r, _ := runnerFor(t, &child.fakeChild, &fakePlayer{}, nil)
	r.Spawn = func([]string) (Child, error) { return child, nil }
	res := r.Ask(sampleRequest(t, true), 300)
	if res.Reason != ReasonTimeoutReminder || child.killed || child.finishRun {
		t.Errorf("result %+v killed %v", res, child.killed)
	}
}

func TestPayloadNamesTheStartedMarker(t *testing.T) {
	cfg, _ := conf.Load(nil)
	tok, err := look.Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	p, err := BuildPayload(sampleRequest(t, true), NewStyle(cfg, tok, nil), 300, false)
	if err != nil || p["started_marker"] != StartedMarker {
		t.Errorf("payload marker %v err %v", p["started_marker"], err)
	}
}
