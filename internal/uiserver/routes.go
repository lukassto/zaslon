package uiserver

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/lukassto/zaslon/internal/uiapi"
)

// mux is the router with a list of what was registered, so a test can compare
// the routes with the contract in both directions.
type mux struct {
	*http.ServeMux
	patterns []string
}

func (m *mux) HandleFunc(pattern string, h func(http.ResponseWriter, *http.Request)) {
	m.patterns = append(m.patterns, pattern)
	m.ServeMux.HandleFunc(pattern, h)
}

// reader is a handler for a read: it gets the request and returns the body.
type reader func(ctx context.Context, r *http.Request) (any, error)

// changer is a handler for a change: it also gets the actor of the session.
type changer func(ctx context.Context, who *uiapi.Actor, r *http.Request) (any, error)

// routes registers every route of the contract and the static files. A test
// compares this table with ui/contract/routes.json in both directions.
func (s *Server) routes() *mux {
	m := &mux{ServeMux: http.NewServeMux()}
	rd := s.opt.Reads
	get := func(p string, f reader) { m.HandleFunc("GET "+p, s.read(f)) }
	get("/api/v1/session", s.sessionInfo)
	m.HandleFunc("POST /api/v1/session/changes", s.arm)
	get("/api/v1/overview", func(c context.Context, r *http.Request) (any, error) { return rd.Overview(c, intParam(r, "days")) })
	get("/api/v1/needs-you", func(c context.Context, _ *http.Request) (any, error) { return rd.NeedsYou(c) })
	get("/api/v1/activity", func(c context.Context, r *http.Request) (any, error) { return rd.Activity(c, queryOf(r)) })
	get("/api/v1/activity/{id}", func(c context.Context, r *http.Request) (any, error) { return rd.EventDetail(c, r.PathValue("id")) })
	get("/api/v1/sessions", func(c context.Context, r *http.Request) (any, error) { return rd.Sessions(c, queryOf(r)) })
	get("/api/v1/sessions/{id}", func(c context.Context, r *http.Request) (any, error) { return rd.SessionDetail(c, r.PathValue("id")) })
	get("/api/v1/approvals", func(c context.Context, r *http.Request) (any, error) {
		return rd.Approvals(c, r.URL.Query().Get("all") == "true")
	})
	get("/api/v1/learn", func(c context.Context, _ *http.Request) (any, error) { return rd.Learn(c) })
	get("/api/v1/learn/{id}/evidence", func(c context.Context, r *http.Request) (any, error) { return rd.LearnEvidence(c, r.PathValue("id")) })
	s.ruleRoutes(m)
	s.changeRoutes(m, s.opt.Writes)
	s.notifyRoutes(m, s.opt.Writes)
	s.trustRoutes(m, s.opt.Writes)
	s.grantRoutes(m, s.opt.Writes)
	s.needsRoutes(m, s.opt.Writes)
	m.HandleFunc("/", s.static)
	return m
}

// ruleRoutes registers the reads of rules, queries, health and settings.
func (s *Server) ruleRoutes(m *mux) {
	rd, rs := s.opt.Reads, s.opt.Reads
	get := func(p string, f reader) { m.HandleFunc("GET "+p, s.read(f)) }
	get("/api/v1/rules", func(c context.Context, _ *http.Request) (any, error) { return rd.Rules(c) })
	get("/api/v1/rules/policy", func(c context.Context, _ *http.Request) (any, error) { return rd.PolicyFile(c) })
	postRead(s, m, "/api/v1/rules/validate", func(c context.Context, in uiapi.RuleDraft) (any, error) { return rs.ValidateRules(c, in.Text) })
	postRead(s, m, "/api/v1/rules/try", func(c context.Context, in uiapi.RuleTryRequest) (any, error) { return rs.TryRule(c, in) })
	postRead(s, m, "/api/v1/rules/replay-diff", func(c context.Context, in uiapi.ReplayDiffRequest) (any, error) { return rs.ReplayDiff(c, in) })
	get("/api/v1/query/views", func(c context.Context, _ *http.Request) (any, error) { return rd.QueryViews(c) })
	postRead(s, m, "/api/v1/query", func(c context.Context, in uiapi.QueryRequest) (any, error) { return rs.Query(c, in) })
	get("/api/v1/theme/presets", func(c context.Context, _ *http.Request) (any, error) { return rd.ThemePresets(c) })
	get("/api/v1/rules/policy/versions", func(c context.Context, _ *http.Request) (any, error) { return rd.PolicyVersions(c) })
	get("/api/v1/rules/{id}", func(c context.Context, r *http.Request) (any, error) { return rd.RuleDetail(c, r.PathValue("id")) })
	get("/api/v1/learn/{id}/replay", func(c context.Context, r *http.Request) (any, error) { return rd.LearnReplay(c, r.PathValue("id")) })
	postRead(s, m, "/api/v1/releases/preview", func(c context.Context, in uiapi.CreateRelease) (any, error) { return rs.ReleasePreview(c, in) })
	postRead(s, m, "/api/v1/rules/draft", func(context.Context, uiapi.RuleDraft) (any, error) {
		return uiapi.DraftReply{Available: false, Message: s.opt.Config.Messages.Draft}, nil
	})
	postRead(s, m, "/api/v1/rules/from-event", func(c context.Context, in uiapi.RuleFromEventRequest) (any, error) { return rs.RuleFromEvent(c, in) })
	get("/api/v1/search", func(c context.Context, r *http.Request) (any, error) { return rd.Search(c, queryOf(r)) })
	get("/api/v1/search/synonyms", func(c context.Context, _ *http.Request) (any, error) { return rd.SearchSynonyms(c) })
	m.HandleFunc("GET /api/v1/activity/export", s.export)
	m.HandleFunc("POST /api/v1/session/grace/end", s.endGrace)
	get("/api/v1/health", func(c context.Context, _ *http.Request) (any, error) { return rd.Health(c) })
	get("/api/v1/health/log", func(c context.Context, r *http.Request) (any, error) { return rd.LogTail(c, queryOf(r)) })
	get("/api/v1/settings", func(c context.Context, _ *http.Request) (any, error) { return rd.Settings(c) })
	get("/api/v1/notify", func(c context.Context, _ *http.Request) (any, error) { return rd.Notify(c) })
	m.HandleFunc("GET /api/v1/events", s.events)
}

// changeRoutes registers the routes that change something.
func (s *Server) changeRoutes(m *mux, ch uiapi.Writes) {
	maxBody := s.opt.Config.Limits.MaxBodyBytes
	m.HandleFunc("POST /api/v1/releases", s.change(func(c context.Context, who *uiapi.Actor, r *http.Request) (any, error) {
		in, err := decode[uiapi.CreateRelease](r, maxBody)
		if err != nil {
			return nil, err
		}
		return ch.CreateRelease(c, who, in)
	}))
	m.HandleFunc("DELETE /api/v1/approvals/{id}", s.change(func(c context.Context, who *uiapi.Actor, r *http.Request) (any, error) {
		return ch.Revoke(c, who, r.PathValue("id"))
	}))
	m.HandleFunc("POST /api/v1/learn/{id}/apply", s.change(func(c context.Context, who *uiapi.Actor, r *http.Request) (any, error) {
		return ch.ApplyLearn(c, who, r.PathValue("id"))
	}))
	m.HandleFunc("POST /api/v1/learn/{id}/dismiss", s.change(func(c context.Context, who *uiapi.Actor, r *http.Request) (any, error) {
		in, err := decode[uiapi.DismissRequest](r, maxBody)
		if err != nil {
			return nil, err
		}
		return ch.Dismiss(c, who, r.PathValue("id"), in.ForDays)
	}))
	m.HandleFunc("POST /api/v1/learn/{id}/undismiss", s.change(func(c context.Context, who *uiapi.Actor, r *http.Request) (any, error) {
		return ch.Undismiss(c, who, r.PathValue("id"))
	}))
	m.HandleFunc("PUT /api/v1/rules/policy", s.change(func(c context.Context, who *uiapi.Actor, r *http.Request) (any, error) {
		in, err := decode[uiapi.PolicySave](r, maxBody)
		if err != nil {
			return nil, err
		}
		return ch.SavePolicy(c, who, in)
	}))
	m.HandleFunc("POST /api/v1/approvals", s.change(func(c context.Context, who *uiapi.Actor, r *http.Request) (any, error) {
		in, err := decode[uiapi.CreateApproval](r, maxBody)
		if err != nil {
			return nil, err
		}
		return ch.CreateApproval(c, who, in)
	}))
	m.HandleFunc("POST /api/v1/rules/policy/restore", s.change(func(c context.Context, who *uiapi.Actor, r *http.Request) (any, error) {
		in, err := decode[uiapi.PolicyRestore](r, maxBody)
		if err != nil {
			return nil, err
		}
		return ch.RestorePolicy(c, who, in.ID)
	}))
	m.HandleFunc("POST /api/v1/settings/logo", s.change(func(c context.Context, who *uiapi.Actor, r *http.Request) (any, error) {
		body, err := io.ReadAll(http.MaxBytesReader(nil, r.Body, s.opt.Config.Limits.MaxLogoBytes))
		if err != nil {
			return nil, uiapi.Fail(uiapi.CodeTooLarge, "the logo is too large")
		}
		return ch.UploadLogo(c, who, r.Header.Get("Content-Type"), body)
	}))
	m.HandleFunc("PUT /api/v1/settings", s.change(func(c context.Context, who *uiapi.Actor, r *http.Request) (any, error) {
		in, err := decode[uiapi.SettingsSave](r, maxBody)
		if err != nil {
			return nil, err
		}
		return ch.SaveSettings(c, who, in)
	}))
}

// needsRoutes registers the one change of the needs list. Putting an item off
// is a write of the dashboard's own state, so it needs the armed session.
func (s *Server) needsRoutes(m *mux, ch uiapi.Writes) {
	maxBody := s.opt.Config.Limits.MaxBodyBytes
	m.HandleFunc("POST /api/v1/needs-you/{id}/later", s.change(func(c context.Context, who *uiapi.Actor, r *http.Request) (any, error) {
		in, err := decode[uiapi.Snooze](r, maxBody)
		if err != nil {
			return nil, err
		}
		return ch.Later(c, who, r.PathValue("id"), in.Hours)
	}))
}

// notifyRoutes registers the changes of the notification settings and the test send.
func (s *Server) notifyRoutes(m *mux, ch uiapi.Writes) {
	maxBody := s.opt.Config.Limits.MaxBodyBytes
	m.HandleFunc("PUT /api/v1/notify", s.change(func(c context.Context, who *uiapi.Actor, r *http.Request) (any, error) {
		in, err := decode[uiapi.NotifySave](r, maxBody)
		if err != nil {
			return nil, err
		}
		return ch.SaveNotify(c, who, in)
	}))
	m.HandleFunc("POST /api/v1/notify/test", s.change(func(c context.Context, who *uiapi.Actor, r *http.Request) (any, error) {
		in, err := decode[uiapi.NotifyTestRequest](r, maxBody)
		if err != nil {
			return nil, err
		}
		return ch.TestNotify(c, who, in.Channel, in.Digest)
	}))
}

// trustRoutes registers the trusted hosts list and the release of a tainted
// session: two changes that only a person may make, so both need the armed
// session and the proof of presence, and the host check answers without writing.
func (s *Server) trustRoutes(m *mux, ch uiapi.Writes) {
	maxBody := s.opt.Config.Limits.MaxBodyBytes
	rd := s.opt.Reads
	m.HandleFunc("GET /api/v1/trusted-hosts", s.read(func(c context.Context, _ *http.Request) (any, error) { return rd.TrustedHosts(c) }))
	m.HandleFunc("GET /api/v1/taint", s.read(func(c context.Context, _ *http.Request) (any, error) { return rd.TaintedSessions(c) }))
	postRead(s, m, "/api/v1/trusted-hosts/check", func(c context.Context, in uiapi.TrustedHostCheck) (any, error) {
		return rd.CheckTrustedHost(c, in.Pattern)
	})
	m.HandleFunc("POST /api/v1/trusted-hosts", s.change(func(c context.Context, who *uiapi.Actor, r *http.Request) (any, error) {
		in, err := decode[uiapi.TrustedHostAdd](r, maxBody)
		if err != nil {
			return nil, err
		}
		return ch.AddTrustedHost(c, who, in)
	}))
	m.HandleFunc("POST /api/v1/trusted-hosts/remove", s.change(func(c context.Context, who *uiapi.Actor, r *http.Request) (any, error) {
		in, err := decode[uiapi.TrustedHostRef](r, maxBody)
		if err != nil {
			return nil, err
		}
		return ch.RemoveTrustedHost(c, who, in.Pattern)
	}))
	m.HandleFunc("PUT /api/v1/trusted-hosts/note", s.change(func(c context.Context, who *uiapi.Actor, r *http.Request) (any, error) {
		in, err := decode[uiapi.TrustedHostNote](r, maxBody)
		if err != nil {
			return nil, err
		}
		return ch.SaveTrustedHostNote(c, who, in)
	}))
	m.HandleFunc("POST /api/v1/sessions/{id}/release", s.change(func(c context.Context, who *uiapi.Actor, r *http.Request) (any, error) {
		in, err := decode[uiapi.ReleaseSession](r, maxBody)
		if err != nil {
			return nil, err
		}
		return ch.ReleaseSession(c, who, r.PathValue("id"), in)
	}))
}

// grantRoutes registers the Grants tab: the list, the check that writes
// nothing, and the changes. A new or extended grant weakens the guard, so both
// need the armed session and the proof of presence.
func (s *Server) grantRoutes(m *mux, ch uiapi.Writes) {
	maxBody := s.opt.Config.Limits.MaxBodyBytes
	rd := s.opt.Reads
	m.HandleFunc("GET /api/v1/grants", s.read(func(c context.Context, _ *http.Request) (any, error) { return rd.Grants(c) }))
	postRead(s, m, "/api/v1/grants/check", func(c context.Context, in uiapi.GrantCheck) (any, error) { return rd.CheckGrant(c, in) })
	m.HandleFunc("POST /api/v1/grants", s.change(func(c context.Context, who *uiapi.Actor, r *http.Request) (any, error) {
		in, err := decode[uiapi.GrantAdd](r, maxBody)
		if err != nil {
			return nil, err
		}
		return ch.AddGrant(c, who, in)
	}))
	m.HandleFunc("POST /api/v1/grants/extend", s.change(func(c context.Context, who *uiapi.Actor, r *http.Request) (any, error) {
		in, err := decode[uiapi.GrantExtend](r, maxBody)
		if err != nil {
			return nil, err
		}
		return ch.ExtendGrant(c, who, in)
	}))
	m.HandleFunc("POST /api/v1/grants/revoke", s.change(func(c context.Context, who *uiapi.Actor, r *http.Request) (any, error) {
		in, err := decode[uiapi.GrantRef](r, maxBody)
		if err != nil {
			return nil, err
		}
		return ch.RevokeGrant(c, who, in.ID)
	}))
}

// postRead registers a POST that only reads: a draft check or a query. It has
// a body, so the gate treats it like a change (CSRF, Origin), but it needs no
// armed session and writes nothing.
func postRead[T any](s *Server, m *mux, path string, f func(context.Context, T) (any, error)) {
	maxBody := s.opt.Config.Limits.MaxBodyBytes
	m.HandleFunc("POST "+path, s.read(func(c context.Context, r *http.Request) (any, error) {
		in, err := decode[T](r, maxBody)
		if err != nil {
			return nil, err
		}
		return f(c, in)
	}))
}

// read wraps a reader: a time limit, JSON out, the error body on failure.
func (s *Server) read(f reader) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), secs(s.opt.Config.Limits.RequestTimeoutSecs))
		defer cancel()
		out, err := f(withLang(ctx, r), r)
		s.respond(w, out, err)
	}
}

// change wraps a changer: only an armed session may change anything.
func (s *Server) change(f changer) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sess := sessionOf(r)
		if !s.st.armed(sess) {
			s.fail(w, uiapi.CodeReadOnly, "changes are off, press Enable changes first")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), secs(s.opt.Config.Limits.RequestTimeoutSecs))
		defer cancel()
		out, err := f(withLang(ctx, r), s.st.actor(sess), r)
		s.respond(w, out, err)
	}
}

// withLang hands the language wish of the request to the backend, which words
// the texts that the pages show. The hook and the CLI never see it.
func withLang(ctx context.Context, r *http.Request) context.Context {
	return uiapi.WithLang(ctx, uiapi.Lang{Param: r.URL.Query().Get("lang"), Accept: r.Header.Get("Accept-Language")})
}

func (s *Server) respond(w http.ResponseWriter, out any, err error) {
	if errors.Is(err, context.DeadlineExceeded) {
		err = uiapi.Fail(uiapi.CodeTimeout, "the request took too long")
	}
	if err != nil {
		s.writeErr(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

// decode reads one JSON body into T. Unknown members, a second value and a
// body over the limit are refused.
func decode[T any](r *http.Request, limit int64) (T, error) {
	var in T
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, limit))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			return in, uiapi.Fail(uiapi.CodeTooLarge, "the body is too large")
		}
		return in, uiapi.Fail(uiapi.CodeBadRequest, "the body is not valid JSON for this route")
	}
	if dec.More() {
		return in, uiapi.Fail(uiapi.CodeBadRequest, "one JSON value only")
	}
	return in, nil
}

func queryOf(r *http.Request) uiapi.Query {
	q := uiapi.Query{}
	for k, v := range r.URL.Query() {
		if len(v) > 0 {
			q[k] = v[0]
		}
	}
	return q
}

func intParam(r *http.Request, name string) int {
	n, _ := strconv.Atoi(r.URL.Query().Get(name))
	return n
}

// sessionInfo is the state of the server for the page.
func (s *Server) sessionInfo(ctx context.Context, r *http.Request) (any, error) {
	return s.info(ctx, sessionOf(r))
}

func (s *Server) info(ctx context.Context, sess *session) (uiapi.SessionInfo, error) {
	idx, err := s.opt.Reads.Session(ctx)
	if err != nil {
		return uiapi.SessionInfo{}, err
	}
	out := uiapi.SessionInfo{
		Version: s.opt.Version, API: 1, ReadOnly: !s.st.armed(sess), ChangesEnabled: s.st.armed(sess),
		Started: s.started.UTC().Format(time.RFC3339), IdleTimeoutSeconds: int(s.idleLimit().Seconds()), Index: idx, Origin: s.Origin(),
	}
	if g := s.st.graceExpires(sess); g != nil {
		v := g.UTC().Format(time.RFC3339)
		out.GraceExpires = &v
	}
	return out, nil
}

// arm switches changes on or off for the session. It changes nothing but the
// session: each change still proves presence on its own.
func (s *Server) arm(w http.ResponseWriter, r *http.Request) {
	in, err := decode[uiapi.Arm](r, s.opt.Config.Limits.MaxBodyBytes)
	if err != nil {
		s.writeErr(w, err)
		return
	}
	sess := sessionOf(r)
	s.st.arm(sess, in.Enabled)
	out, err := s.info(r.Context(), sess)
	s.respond(w, out, err)
}
