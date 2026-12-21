package cli

import (
	"bufio"
	"errors"
	"io"
	"strconv"
	"strings"

	"github.com/lukassto/zaslon/internal/taint"
)

// pickMax is how many sessions the picker of `taint clear` offers.
const pickMax = 12

// clear is `zaslon taint clear (--session ID | --all) [--yes]`. Without
// --session and --all it lists the recent sessions that hold work back and lets
// the person pick one, which needs a terminal.
func (c taintCmd) clear(args []string) int {
	fs := c.newFlags("taint clear")
	session := fs.String("session", "", "")
	all := fs.Bool("all", false, "")
	yes := fs.Bool("yes", false, "")
	if done, code := c.parse(fs, args, "cli.usage.taint"); done {
		return code
	}
	given := flagSet(fs, "session")
	if badClearArgs(fs.NArg(), given, *all, *yes) {
		return c.usageError("cli.usage.taint", "")
	}
	if c.refuseAgent("taint clear", c.guardConfig()) {
		return ExitFail
	}
	store, code := c.openStore()
	if store == nil {
		return code
	}
	if !given && !*all {
		return c.clearPicked(store)
	}
	return c.clearNamed(store, *session, *all, *yes)
}

// clearNamed clears the session that --session names, or all of them, after
// the question on the terminal.
func (c taintCmd) clearNamed(store *taint.Store, session string, all, yes bool) int {
	var id string
	if !all {
		var err error
		if id, err = c.target(store, session); err != nil {
			return c.fail(err)
		}
	}
	// --yes skips the long question, not the terminal: a taint mark is what
	// holds back a session after untrusted input.
	if yes && !c.confirmWeakening("taint clear") || !yes && !c.confirmTaint(all) {
		return ExitFail
	}
	return c.doClear(store, id, all)
}

// badClearArgs reports a combination of arguments that clear does not take:
// extra words, both --session and --all, or --yes with nothing named, because
// picking needs the terminal.
func badClearArgs(extra int, session, all, yes bool) bool {
	return extra > 0 || session && all || !session && !all && yes
}

func (c taintCmd) doClear(store *taint.Store, id string, all bool) int {
	if all {
		n, err := store.ClearAll()
		if err != nil {
			return c.fail(err)
		}
		c.printf(c.Out, "cli.taint.cleared_all", "count", itoa(n))
		return ExitOK
	}
	if err := store.ClearID(id); err != nil {
		return c.fail(err)
	}
	c.printf(c.Out, "cli.taint.cleared", "id", id[:shortID])
	return ExitOK
}

// target is the file id of the session that ref names. ref is the id the host
// uses, which is the normal case, or the leading digits (at least
// [taint.Store.MinPrefix]) of the session hash that `taint list` and the
// dashboard show, because the audit log keeps only the hash. A prefix that fits
// several sessions is an error that lists them. A ref without state is not an
// error: its hash is returned and clearing it removes nothing, as before.
func (c taintCmd) target(store *taint.Store, ref string) (string, error) {
	if _, ok := store.Inspect(ref); ok {
		return taint.SessionID(ref), nil
	}
	id, err := store.Resolve(ref, store.MinPrefix())
	var amb *taint.AmbiguousError
	switch {
	case err == nil:
		return id, nil
	case errors.As(err, &amb):
		return "", c.ambiguousError(store, amb)
	}
	return taint.SessionID(ref), nil
}

// ambiguousError lists the sessions that a prefix fits, so the person can type
// a longer one.
func (c taintCmd) ambiguousError(store *taint.Store, amb *taint.AmbiguousError) error {
	entries, _ := store.List()
	var lines []string
	for _, e := range entries {
		for _, id := range amb.IDs {
			if e.ID == id {
				lines = append(lines, c.Msg.Text("cli.taint.match", "id", e.ID[:shortID+4], "project", projectLabel(e), "tier", tierLabel(e), "age", c.age(e)))
			}
		}
	}
	return errors.New(c.Msg.Text("cli.taint.ambiguous_prefix", "count", itoa(len(amb.IDs)), "matches", strings.Join(lines, "\n")))
}

// clearPicked lists the recent sessions that are untrusted or flagged, newest
// first, and clears the one the person picks and confirms. Both answers come
// from the terminal itself, never from stdin.
func (c taintCmd) clearPicked(store *taint.Store) int {
	entries, err := store.List()
	if err != nil {
		return c.fail(err)
	}
	now := c.Now()
	cands := store.Candidates(entries, now)
	tty, ok := c.openTTY()
	if !ok {
		return c.usageError("cli.usage.taint", c.Msg.Text("cli.taint.pick_need_session"))
	}
	defer func() { _ = tty.Close() }()
	if len(cands) == 0 {
		c.printf(c.Out, "cli.taint.pick_none", "window", humanDuration(store.RecentWindow()))
		return ExitOK
	}
	rd := bufio.NewReader(tty)
	chosen, ok := c.pick(store, cands, rd)
	if !ok {
		return ExitFail
	}
	c.printf(c.Out, "cli.taint.pick_chosen", "id", chosen.ID[:shortID], "project", projectLabel(chosen), "tier", tierLabel(chosen), "age", c.age(chosen))
	c.print(c.Out, "cli.taint.confirm_session")
	if answer := readAnswer(rd); answer != "y" && answer != "yes" {
		c.printf(c.Err, "cli.taint.aborted")
		return ExitFail
	}
	return c.doClear(store, chosen.ID, false)
}

// pick shows the numbered list and reads the number. It reports false when the
// person cancels or types something else.
func (c taintCmd) pick(store *taint.Store, cands []taint.Entry, rd *bufio.Reader) (taint.Entry, bool) {
	shown := cands[:min(len(cands), pickMax)]
	sv := c.lookView()
	if sv != nil && sv.Rich() {
		for _, l := range sv.Header(c.Msg.Text("cli.taint.pick_title"), c.Msg.Text("cli.taint.pick_detail", "count", itoa(len(cands)))) {
			c.line(c.Out, l)
		}
	} else {
		c.printf(c.Out, "cli.taint.pick_head", "count", itoa(len(cands)))
	}
	for i, e := range shown {
		c.line(c.Out, row(padRight(itoa(i+1), len(itoa(len(shown)))), e.ID[:shortID],
			padRight(cut(projectLabel(e), projectWidth), projectWidth), padRight(tierLabel(e), tierWidth),
			padRight(c.age(e), ageWidth), padRight(c.flagText(store.FlagsOf(e, c.Now())), flagWidth), sourceList(e)))
	}
	if more := len(cands) - len(shown); more > 0 {
		c.printf(c.Out, "cli.taint.pick_more", "count", itoa(more))
	}
	c.print(c.Out, "cli.taint.pick_prompt")
	n, err := strconv.Atoi(readAnswer(rd))
	if err != nil || n < 1 || n > len(shown) {
		c.printf(c.Err, "cli.taint.aborted")
		return taint.Entry{}, false
	}
	return shown[n-1], true
}

// openTTY opens the terminal, or reports that there is none.
func (c taintCmd) openTTY() (io.ReadCloser, bool) {
	if c.Tty == nil {
		return nil, false
	}
	tty, err := c.Tty()
	return tty, err == nil
}

// readAnswer reads one lower-case line.
func readAnswer(rd *bufio.Reader) string {
	line, _ := rd.ReadString('\n')
	return strings.ToLower(strings.TrimSpace(line))
}
