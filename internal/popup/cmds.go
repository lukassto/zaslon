package popup

import (
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/lukassto/zaslon/internal/popup/store"
	"github.com/lukassto/zaslon/internal/popup/text"
)

func soundMap(r any) map[string]any {
	raw, err := json.Marshal(r)
	if err != nil {
		return nil
	}
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	return out
}

// Event records that Claude Code did something: a tool call ran (the event of
// that call) or the session moved on (Stop and the like). It never
// prints, never decides and always exits 0.
func (a *App) Event() int {
	raw := make([]byte, 0, 4096)
	buf := make([]byte, 4096)
	for {
		n, err := a.env.Stdin.Read(buf)
		raw = append(raw, buf[:n]...)
		if err != nil || len(raw) > 1<<20 {
			break
		}
	}
	events := store.NewEvents(a.env.StateDir, a.env.clock)
	if call := store.CallFromJSON(raw); call != "" {
		// A tool call event ends only the reminder of the same call.
		_ = events.RecordCall(call)
	} else if session := store.SessionFromJSON(raw); session != "" {
		_, _ = events.Record(session)
	}
	return ExitOK
}

// Windows runs `windows list`, `windows revoke ID` and `windows revoke-all`.
func (a *App) Windows(args []string) int {
	cfg, err := a.loadConfig()
	if err != nil {
		a.warn(clip(err.Error()))
		return ExitFailure
	}
	s := a.windowStore(cfg)
	verb, rest := "", []string(nil)
	if len(args) > 0 {
		verb, rest = args[0], args[1:]
	}
	switch {
	case verb == "list" && len(rest) == 0:
		a.listWindows(s)
		return ExitOK
	case verb == "revoke" && len(rest) == 1 && rest[0] != "":
		return a.revokeOne(&s, rest[0])
	case verb == "revoke-all" && len(rest) == 0:
		return a.revokeAll(&s)
	}
	fmt.Fprintln(a.env.Stderr, a.m.T("cli_usage"))
	return ExitUsage
}

func (a *App) revokeOne(s *store.Windows, id string) int {
	found, err := s.Revoke(id)
	key := "cli_revoked"
	if err == nil && !found {
		key = "cli_not_found"
	}
	fmt.Fprintln(a.env.Stdout, a.m.T(key, "id", text.Neutralise(id)))
	if err != nil || !found {
		return ExitUsage
	}
	return ExitOK
}

func (a *App) revokeAll(s *store.Windows) int {
	n, err := s.RevokeAll()
	if err != nil {
		a.warn(clip(err.Error()))
		return ExitFailure
	}
	fmt.Fprintln(a.env.Stdout, a.m.T("cli_revoked_all", "count", strconv.Itoa(n)))
	return ExitOK
}

func (a *App) listWindows(s store.Windows) {
	m, out := a.m, a.env.Stdout
	active := s.List()
	if len(active) == 0 {
		fmt.Fprintln(out, m.T("cli_no_windows"))
	}
	now := a.env.clock()
	for _, w := range active {
		what := w.Tool + " " + w.Shape
		kind := store.KindShape
		if w.Kind == store.KindProject {
			what, kind = m.T("cli_everything"), store.KindProject
		}
		fmt.Fprintln(out, text.Neutralise(m.T("cli_window_row", "id", w.ID, "kind", kind, "what", what, "project", w.Project, "minutes", strconv.Itoa(w.MinutesLeft(now)))))
	}
}
