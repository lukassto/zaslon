package popup

import (
	"strconv"
	"strings"
	"time"

	"github.com/lukassto/zaslon/internal/popup/bashread"
	"github.com/lukassto/zaslon/internal/popup/conf"
	"github.com/lukassto/zaslon/internal/popup/guard"
	"github.com/lukassto/zaslon/internal/popup/hosts"
	"github.com/lukassto/zaslon/internal/popup/present"
	"github.com/lukassto/zaslon/internal/popup/store"
	"github.com/lukassto/zaslon/internal/popup/text"
	"github.com/lukassto/zaslon/internal/popup/window"
)

// service is the decision flow: a time permission answers, or the window asks.
type service struct {
	cfg       conf.Config
	m         text.Catalog
	rules     bashread.ShapeRules
	windows   store.Windows
	events    store.Events
	slots     store.Slots
	step      int
	runner    window.Runner
	notify    func(body string)
	presenter *present.Presenter
	hosts     hosts.Resolver
	matcher   guard.Matcher
	env       Env
	warn      func(string)
	// begin writes the record of a run whose window is about to open.
	begin func(RunMeta)
}

var allowedWithoutWindow = window.Result{Reason: window.ReasonWindowAllowed} //nolint:gochecknoglobals // read-only table, never modified

func (s *service) decide(h present.HookInput, raw []byte) Outcome {
	root := present.FindProjectRoot(h.Cwd)
	now := s.env.clock()
	call := store.CallKey(h.SessionID, h.ToolUseID, h.ToolName, h.ToolInput)
	meta := RunMeta{Call: runID(call), Session: runID(h.SessionID), Tool: h.ToolName, Subagent: h.IsSubagent()}
	if root != "" {
		if w, ok := s.windows.FindProject(root, s.env.Home); ok {
			s.noticeProject(root, w.MinutesLeft(now))
			return Outcome{Behavior: Allow, Result: &allowedWithoutWindow, Meta: meta}
		}
	}
	server := ""
	if h.MCPServer != nil {
		server = h.MCPServer.Name
	}
	shape := s.rules.Compute(bashread.Request{Tool: h.ToolName, Input: h.ToolInput, Cwd: h.Cwd, Root: root, MCPServer: server})
	if shape.Defined() {
		if w, ok := s.windows.Find(root, h.ToolName, shape.Shape); ok {
			s.noticeShape(root, shape.Shape, w.MinutesLeft(now))
			return Outcome{Behavior: Allow, Result: &allowedWithoutWindow, Meta: meta}
		}
	}
	offer, report := s.offer(h, raw)
	sroot := hosts.SessionRoot(s.env.Getenv(s.cfg.Hosts.ProjectDirEnv), h.Cwd, h.TranscriptPath, s.env.isDir())
	req := s.presenter.Build(h, present.Context{Root: root, Shape: shape, Windows: s.open(root, now), Learn: offer, SessionRoot: sroot, Host: s.hosts.Resolve(hosts.Input{SessionID: h.SessionID, ProjectDir: sroot}, s.cfg.Popup.OpenSession)})
	req = s.withEvent(h.SessionID, call, req)
	req, slot := s.withSlot(req)
	meta.Slot = slot
	s.begin(meta)
	started := s.env.Now()
	res := s.runner.Ask(req, s.waitSeconds(h.Cwd))
	if res.Reason != window.ReasonTimeoutReminder {
		// A reminder keeps its position until its window ends and gives it back itself.
		store.Release(req.SlotFile)
	}
	elapsed := max(0, int(s.env.Now().Sub(started)/time.Millisecond))
	if report != nil {
		merged := report
		for k, v := range res.Learn {
			merged[k] = v
		}
		res.Learn = merged
	}
	out := s.outcome(h, root, shape, res, elapsed)
	out.Meta = meta
	return out
}

func (s *service) open(root string, now float64) []present.OpenWindow {
	if root == "" {
		return nil
	}
	var out []present.OpenWindow
	for _, w := range s.windows.ForProject(root) {
		out = append(out, present.OpenWindow{Project: w.Kind == store.KindProject, Tool: w.Tool, Shape: w.Shape, MinutesLeft: w.MinutesLeft(now)})
	}
	return out
}

// outcome turns the popup's result into the outcome and stores a time
// permission when one was chosen.
func (s *service) outcome(h present.HookInput, root string, shape bashread.ShapeResult, res window.Result, elapsed int) Outcome {
	out := Outcome{Behavior: Fallback, Result: &res, ElapsedMS: elapsed}
	a := res.Answer
	if a == nil {
		return out
	}
	if a.Kind == present.KindDeny {
		out.Behavior, out.Message = Deny, s.m.T("deny_message")
		return out
	}
	out.Behavior = Allow
	s.remember(h, root, shape, a)
	return out
}

// remember stores the time permission the answer chose, if any.
func (s *service) remember(h present.HookInput, root string, shape bashread.ShapeResult, a *window.Answer) {
	if a.Minutes == nil || *a.Minutes <= 0 {
		return
	}
	switch {
	case a.Kind == present.KindAllowWindow && shape.Defined():
		s.stored(s.windows.Add(root, h.ToolName, shape.Shape, *a.Minutes))
	case a.Kind == present.KindAllowProject && root != "":
		s.stored(s.windows.AddProject(root, min(*a.Minutes, s.cfg.Windows.ProjectMaxMinutes)))
	}
}

func (s *service) stored(err error) {
	if err != nil {
		s.warn(s.m.T("warn_window_store", "reason", "state error"))
	}
}

// offer asks the guard for a suggestion. Never for a subagent; any problem means none.
func (s *service) offer(h present.HookInput, raw []byte) (*guard.Suggestion, map[string]any) {
	if s.matcher == nil || !s.cfg.Learn.Enabled {
		return nil, nil
	}
	if h.IsSubagent() {
		return nil, map[string]any{"state": guard.StateSuppressed}
	}
	budget := time.Duration(s.cfg.Learn.MatchTimeoutMS) * time.Millisecond
	r := guard.Match(s.matcher, raw, budget, s.env.Now)
	return r.Suggestion, r.Report()
}

// withEvent tells the window which events end its reminder: the end of its own
// tool call and a session level event (the turn ended). It writes nothing: a
// parallel request must not look like "the session moved on" to the others.
func (s *service) withEvent(session, call string, req present.Request) present.Request {
	req.EventSince = s.events.Now()
	if session != "" {
		req.EventFile = s.events.PathFor(session)
	}
	if call != "" {
		req.CallEventFile = s.events.PathForCall(call)
	}
	return req
}

// withSlot gives the window its position among the windows that wait at the same
// time. Without a free state directory the window stays at the first position.
func (s *service) withSlot(req present.Request) (present.Request, *int) {
	slot, path, err := s.slots.Claim()
	if err != nil {
		return req, nil
	}
	req.StackDX, req.StackDY = StackOffset(slot, s.step)
	req.SlotFile = path
	return req, &slot
}

// runID is the hash that names a call or a session in the run history, "" for none.
func runID(key string) string {
	if key == "" {
		return ""
	}
	return strings.TrimSuffix(store.EventName(key), ".json")
}

// StackOffset is how far the window of a slot lies from the first position: right
// and down by step points per slot. The window script keeps it on the screen.
func StackOffset(slot, step int) (dx, dy float64) {
	d := float64(max(0, slot) * step)
	return d, d
}

func (s *service) noticeProject(root string, minutes int) {
	if s.cfg.Popup.NotifyOnProjectAllow {
		s.notify(s.m.T("notify_project_allowed", "project", text.Neutralise(present.ProjectName(root)), "minutes", strconv.Itoa(minutes)))
	}
}

func (s *service) noticeShape(root, shape string, minutes int) {
	if s.cfg.Popup.NotifyOnWindowAllow {
		s.notify(s.m.T("notify_window_allowed", "project", text.Neutralise(present.ProjectName(root)), "shape", text.Neutralise(shape), "minutes", strconv.Itoa(minutes)))
	}
}

// waitSeconds is how long the window waits: wait_seconds, but never more than the
// timeout of the registered hook less the margin, so the reminder comes up and the
// hook answers before the host ends it.
func (s *service) waitSeconds(cwd string) int {
	wait := s.cfg.Popup.WaitSeconds
	if s.env.HookTimeout == nil {
		return wait
	}
	timeout, ok := s.env.HookTimeout(cwd)
	if !ok {
		return wait
	}
	return max(1, min(wait, int(timeout/time.Second)-s.cfg.Popup.HookMargin))
}
