package cli

import (
	"encoding/json"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/lukassto/zaslon/internal/steps"
	"github.com/lukassto/zaslon/internal/taint"
)

// Limits of one line of the list. The sources are the longest column, so they
// come last and are cut: a session that read many files shows its first few.
const (
	// sourcesShown is how many sources a row names before "+N more".
	sourcesShown = 3
	// sourceWidth is the most characters of one source label.
	sourceWidth = 32
	// noProject stands in the project column of a session that stored none.
	noProject = "-"
	// columnGap separates the columns of a row, as in the header text.
	columnGap = "  "
)

// list is `zaslon taint list [--all] [--json]`: the sessions that were active
// in the last day, newest first, with the project and a flag for the ones that
// hold work back. --all shows every session, --json always does.
func (c taintCmd) list(args []string) int {
	fs := c.newFlags("taint list")
	all := fs.Bool("all", false, "")
	asJSON := fs.Bool("json", false, "")
	if done, code := c.parse(fs, args, "cli.usage.taint"); done {
		return code
	}
	if fs.NArg() > 0 {
		return c.usageError("cli.usage.taint", "")
	}
	store, code := c.openStore()
	if store == nil {
		return code
	}
	entries, err := store.List()
	if err != nil {
		return c.fail(err)
	}
	if *asJSON {
		return c.listJSON(store, entries)
	}
	if len(entries) == 0 {
		c.printf(c.Out, "cli.taint.none")
		return ExitOK
	}
	shown := entries
	if !*all {
		shown = store.Recent(entries, c.Now())
	}
	hidden := len(entries) - len(shown)
	if len(shown) == 0 {
		c.printf(c.Out, "cli.taint.none_recent", "count", itoa(hidden), "window", humanDuration(store.RecentWindow()))
		return ExitOK
	}
	c.printList(store, shown, hidden)
	return ExitOK
}

// printList writes the table and, below it, how many older sessions it left
// out. On a colour terminal the table has the Z mark and a dim header, as
// `zaslon update` has; everywhere else it is plain lines.
func (c taintCmd) printList(store *taint.Store, shown []taint.Entry, hidden int) {
	sv := c.lookView()
	rich := sv != nil && sv.Rich()
	if rich {
		detail := c.Msg.Text("cli.taint.list_detail", "shown", itoa(len(shown)), "total", itoa(len(shown)+hidden))
		for _, l := range sv.Header(c.Msg.Text("cli.taint.list_title"), detail) {
			c.line(c.Out, l)
		}
		c.line(c.Out, sv.Dim(c.Msg.Text("cli.taint.header")))
	} else {
		c.printf(c.Out, "cli.taint.header")
	}
	for _, e := range shown {
		c.line(c.Out, c.listRow(store, sv, e))
	}
	if hidden > 0 {
		c.hiddenLine(sv, hidden, store)
	}
}

// hiddenLine says how many older sessions are not shown and how to see them.
func (c taintCmd) hiddenLine(sv *steps.View, hidden int, store *taint.Store) {
	text := c.Msg.Text("cli.taint.hidden", "count", itoa(hidden), "window", humanDuration(store.RecentWindow()))
	if sv != nil && sv.Rich() {
		c.line(c.Out, "")
		c.line(c.Out, sv.Tail(text, ""))
		c.line(c.Out, "")
		return
	}
	c.line(c.Out, text)
}

// listRow is one line of the list. The flag is the only coloured cell.
func (c taintCmd) listRow(store *taint.Store, sv *steps.View, e taint.Entry) string {
	flag := padRight(c.flagText(store.FlagsOf(e, c.Now())), flagWidth)
	if sv != nil && sv.Rich() && strings.TrimSpace(flag) != "" {
		flag = sv.Warn(flag)
	}
	return row(e.ID[:shortID], padRight(cut(projectLabel(e), projectWidth), projectWidth),
		padRight(tierLabel(e), tierWidth), padRight(c.age(e), ageWidth),
		flag, padRight(c.decayText(store, e), decayWidth), sourceList(e))
}

// row joins the cells of one line. The cells are padded by the caller: a value
// that goes through the message catalog is trimmed, so a column is not laid
// out there.
func row(cells ...string) string {
	return strings.TrimRight(strings.Join(cells, columnGap), " ")
}

// lookView is the step view that carries the look of the terminal: the Z mark
// and the colours. It has no steps. Nil means the look is unavailable, and the
// output is plain.
func (c taintCmd) lookView() *steps.View {
	sv, err := c.stepView()
	if err != nil {
		return nil
	}
	return sv
}

// flagText names why a session may hold work back, or "".
func (c taintCmd) flagText(f taint.Flags) string {
	var parts []string
	if f.Blocked {
		parts = append(parts, c.Msg.Text("cli.taint.flag_blocked"))
	}
	if f.Secret {
		parts = append(parts, c.Msg.Text("cli.taint.flag_secret"))
	}
	return strings.Join(parts, ",")
}

// projectLabel is the project of the session, or a dash when none was stored.
func projectLabel(e taint.Entry) string {
	if e.State.Project == "" {
		return noProject
	}
	return e.State.Project
}

// cut shortens s to at most n characters and marks the cut with "~".
func cut(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:n-1]) + "~"
}

// sourceList names the sources of a session that matter most, the least
// trusted first, and counts the rest.
func sourceList(e taint.Entry) string {
	parts := make([]string, 0, sourcesShown+1)
	sorted := slices.Clone(e.State.Sources)
	slices.SortStableFunc(sorted, func(a, b taint.Source) int { return int(b.Tier) - int(a.Tier) })
	for i, s := range sorted {
		if i == sourcesShown {
			parts = append(parts, "+"+itoa(len(e.State.Sources)-sourcesShown)+" more")
			break
		}
		parts = append(parts, cut(s.Kind+":"+s.Ref, sourceWidth))
	}
	return strings.Join(parts, ", ")
}

// listItem is one session in the JSON list. The id is the hash of the session
// id, never the id itself.
type listItem struct {
	Session   string       `json:"session"`
	Project   string       `json:"project,omitempty"`
	Tier      string       `json:"tier"`
	LastAt    time.Time    `json:"last_at"`
	LastSecs  int64        `json:"last_seconds"`
	Blocked   bool         `json:"blocked"`
	BlockedAt *time.Time   `json:"blocked_at,omitempty"`
	Secret    bool         `json:"secret"`
	Recent    bool         `json:"recent"`
	Decay     string       `json:"decay"`
	Damaged   bool         `json:"damaged,omitempty"`
	Sources   []listSource `json:"sources"`
}

type listSource struct {
	Kind string `json:"kind"`
	Ref  string `json:"ref"`
	Tier string `json:"tier"`
}

// listJSON writes every session, newest first. The recent filter is a field,
// not a cut, so a script sees the same set whatever the clock says.
func (c taintCmd) listJSON(store *taint.Store, entries []taint.Entry) int {
	now := c.Now()
	items := make([]listItem, 0, len(entries))
	for _, e := range entries {
		f := store.FlagsOf(e, now)
		it := listItem{
			Session: e.ID, Project: e.State.Project, Tier: tierLabel(e), LastAt: e.Modified.UTC(),
			LastSecs: int64(max(now.Sub(e.Modified), 0) / time.Second), Blocked: f.Blocked, Secret: f.Secret,
			Recent: store.IsRecent(e, now), Decay: c.decayText(store, e), Damaged: e.Err != nil,
			Sources: make([]listSource, 0, len(e.State.Sources)),
		}
		if !e.State.Blocked.IsZero() {
			b := e.State.Blocked.UTC()
			it.BlockedAt = &b
		}
		for _, s := range e.State.Sources {
			it.Sources = append(it.Sources, listSource{Kind: s.Kind, Ref: s.Ref, Tier: s.Tier.String()})
		}
		items = append(items, it)
	}
	enc := json.NewEncoder(c.Out)
	enc.SetIndent("", "  ")
	if err := enc.Encode(items); err != nil {
		return c.fail(err)
	}
	return ExitOK
}
