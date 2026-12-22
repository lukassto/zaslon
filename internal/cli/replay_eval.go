package cli

import (
	"context"
	"encoding/json"

	"github.com/lukassto/zaslon/internal/app"
	"github.com/lukassto/zaslon/internal/hook"
	"github.com/lukassto/zaslon/internal/messages"
	"github.com/lukassto/zaslon/internal/replay"
	"github.com/lukassto/zaslon/internal/taint"
)

// ruleReplayError is the rule id of a call the replay could not judge. It
// counts as ask, the way the hook answers when it fails.
const ruleReplayError = "zaslon.replay-error"

// replayEvaluator adapts the policy engine and the app layer to the replay
// package. Each session gets its own in-memory taint state, so the replay
// never touches the real state directory.
type replayEvaluator struct {
	judge      app.Judge
	msg        messages.Messages
	home       string
	maxSources int
}

func (e replayEvaluator) Begin() replay.Session {
	return &replaySession{e: e, taint: &memTaint{max: e.maxSources}, evs: map[string]*app.Evaluator{}}
}

type replaySession struct {
	e     replayEvaluator
	taint *memTaint
	// evs holds one evaluator per project directory, because the app layer
	// binds the project directory when it is built.
	evs map[string]*app.Evaluator
}

func (s *replaySession) evaluator(project string) (*app.Evaluator, error) {
	if ev, ok := s.evs[project]; ok {
		return ev, nil
	}
	ev, err := app.New(app.Deps{
		Judge: s.e.judge, Taint: s.taint, Msg: s.e.msg,
		Call: app.CallContext{Home: s.e.home, ProjectDir: project},
	})
	if err != nil {
		return nil, err
	}
	s.evs[project] = ev
	return ev, nil
}

func input(c replay.Call, event string) hook.Input {
	return hook.Input{HookEventName: event, SessionID: "replay", Cwd: c.Cwd, ToolName: c.Tool, ToolInput: c.Input}
}

func (s *replaySession) Pre(ctx context.Context, c replay.Call) replay.Decision {
	ev, err := s.evaluator(c.Project)
	if err != nil {
		return replay.Decision{Verdict: replay.VerdictAsk, Rule: ruleReplayError}
	}
	d := ev.PreToolUse(ctx, input(c, hook.EventPreToolUse))
	return replay.Decision{Verdict: d.Verdict, Rule: d.RuleID}
}

// Post lets the app layer mark untrusted content from the result, which is
// what makes the later calls of the session stricter.
func (s *replaySession) Post(ctx context.Context, c replay.Call, output string) {
	ev, err := s.evaluator(c.Project)
	if err != nil {
		return
	}
	in := input(c, hook.EventPostToolUse)
	in.ToolResponse, _ = json.Marshal(output)
	ev.Post(ctx, in)
}

// memTaint is the taint state of one replayed session, kept in memory.
type memTaint struct {
	st  taint.State
	max int
}

func (m *memTaint) Get(string) (taint.State, error) { return m.st, nil }

// Block has nothing to record: a replay shows no list of sessions.
func (m *memTaint) Block(string) error { return nil }

func (m *memTaint) Mark(_ string, src taint.Source, _ ...taint.MarkOption) error {
	if src.Tier == taint.TierTrusted {
		return nil
	}
	m.st.Tainted = true
	m.st.Tier = max(m.st.Tier, src.Tier)
	for i, s := range m.st.Sources {
		if s.Kind == src.Kind && s.Ref == src.Ref {
			m.st.Sources[i].Tier = max(s.Tier, src.Tier)
			return nil
		}
	}
	if len(m.st.Sources) < m.max {
		m.st.Sources = append(m.st.Sources, src)
	}
	return nil
}
