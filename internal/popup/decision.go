package popup

import (
	"strconv"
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
	runner    window.Runner
	notify    func(body string)
	presenter *present.Presenter
	hosts     hosts.Resolver
	matcher   guard.Matcher
	env       Env
	warn      func(string)
}

var allowedWithoutWindow = window.Result{Reason: window.ReasonWindowAllowed} //nolint:gochecknoglobals // read-only table, never modified

func (s *service) decide(h present.HookInput, raw []byte) Outcome {
	root := present.FindProjectRoot(h.Cwd)
	now := s.env.clock()
	if root != "" {
		if w, ok := s.windows.FindProject(root); ok {
			s.noticeProject(root, w.MinutesLeft(now))
			return Outcome{Behavior: Allow, Result: &allowedWithoutWindow}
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
			return Outcome{Behavior: Allow, Result: &allowedWithoutWindow}
		}
	}
	offer, report := s.offer(h, raw)
	req := s.presenter.Build(h, present.Context{Root: root, Shape: shape, Windows: s.open(root, now), Learn: offer, Host: s.hosts.Resolve(hosts.Input{SessionID: h.SessionID, Cwd: h.Cwd}, s.cfg.Popup.OpenSession)})
	req = s.withEvent(h.SessionID, req)
	started := s.env.Now()
	res := s.runner.Ask(req, s.cfg.Popup.WaitSeconds)
	elapsed := max(0, int(s.env.Now().Sub(started)/time.Millisecond))
	if report != nil {
		merged := report
		for k, v := range res.Learn {
			merged[k] = v
		}
		res.Learn = merged
	}
	return s.outcome(h, root, shape, res, elapsed)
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

// withEvent records this popup as the session's latest event, so an older
// reminder closes. Without a session id, or when the file cannot be written,
// the reminder only times out.
func (s *service) withEvent(session string, req present.Request) present.Request {
	if session == "" {
		return req
	}
	since, err := s.events.Record(session)
	if err != nil {
		return req
	}
	req.EventFile, req.EventSince = s.events.PathFor(session), since
	return req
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
