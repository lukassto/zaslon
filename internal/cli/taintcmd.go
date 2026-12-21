package cli

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"io"
	"strings"
	"time"

	"github.com/lukassto/zaslon/internal/taint"
)

// shortID is how many characters of a hashed session file id are shown.
const shortID = 12

// Column widths of the list, matching cli.taint.header.
const (
	tierWidth = 9
	ageWidth  = 4
	// decayWidth fits "does not decay: session-secret".
	decayWidth = 30
)

func padRight(s string, n int) string {
	if len(s) >= n {
		return s
	}
	return s + strings.Repeat(" ", n-len(s))
}

// taintCmd is `zaslon taint list|status|clear`. The commands show hashed
// file ids, tiers and source labels, never a raw session id or content. clear
// ends a taint, so only a person may run it: it refuses in an agent session
// and asks on the terminal, because a taint the agent can clear protects nothing.
type taintCmd struct{ shared }

func (c taintCmd) Run(_ context.Context, args []string) int {
	if len(args) == 0 {
		return c.usageError("cli.usage.taint", "")
	}
	switch args[0] {
	case "-h", "--help":
		c.print(c.Out, "cli.usage.taint")
		return ExitOK
	case "list":
		return c.list(args[1:])
	case "status":
		return c.status(args[1:])
	case "clear":
		return c.clear(args[1:])
	}
	return c.usageError("cli.usage.taint", "")
}

// openStore opens the state directory.
func (c taintCmd) openStore() (*taint.Store, int) {
	res, err := c.resolve(nil)
	if err != nil {
		return nil, c.fail(err)
	}
	dir, err := c.stateDir(res.Config)
	if err != nil {
		return nil, c.fail(err)
	}
	store, err := taint.Open(dir, taint.WithDecay(res.Config.TaintDecay()))
	if err != nil {
		return nil, c.fail(err)
	}
	return store, ExitOK
}

// flagSet reports whether the flag was given on the command line.
func flagSet(fs *flag.FlagSet, name string) bool {
	var set bool
	fs.Visit(func(f *flag.Flag) { set = set || f.Name == name })
	return set
}

func (c taintCmd) list(args []string) int {
	fs := c.newFlags("taint list")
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
	if len(entries) == 0 {
		c.printf(c.Out, "cli.taint.none")
		return ExitOK
	}
	c.printf(c.Out, "cli.taint.header")
	for _, e := range entries {
		c.printf(c.Out, "cli.taint.row", "id", e.ID[:shortID], "tier", padRight(tierLabel(e), tierWidth), "age", padRight(c.age(e), ageWidth), "decay", padRight(c.decayText(store, e), decayWidth), "sources", sourceList(e))
	}
	return ExitOK
}

func (c taintCmd) status(args []string) int {
	fs := c.newFlags("taint status")
	session := fs.String("session", "", "")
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
	var e taint.Entry
	if set := flagSet(fs, "session"); set {
		var ok bool
		if e, ok = store.Inspect(*session); !ok {
			c.printf(c.Out, "cli.taint.clean")
			return ExitOK
		}
	} else {
		entries, err := store.List()
		if err != nil {
			return c.fail(err)
		}
		switch len(entries) {
		case 0:
			c.printf(c.Out, "cli.taint.none")
			return ExitOK
		case 1:
			e = entries[0]
		default:
			return c.usageError("cli.usage.taint", c.Msg.Text("cli.taint.ambiguous", "count", itoa(len(entries))))
		}
	}
	c.printStatus(store, e)
	return ExitOK
}

func (c taintCmd) printStatus(store *taint.Store, e taint.Entry) {
	c.printf(c.Out, "cli.taint.status_head", "id", e.ID[:shortID], "tier", tierLabel(e), "age", c.age(e), "decay", c.decayText(store, e))
	if e.Err != nil {
		c.printf(c.Out, "cli.taint.status_damaged", "error", e.Err.Error())
	}
	for _, s := range e.State.Sources {
		c.printf(c.Out, "cli.taint.status_source", "kind", s.Kind, "ref", s.Ref, "tier", s.Tier.String())
	}
}

func (c taintCmd) clear(args []string) int {
	fs := c.newFlags("taint clear")
	session := fs.String("session", "", "")
	all := fs.Bool("all", false, "")
	yes := fs.Bool("yes", false, "")
	if done, code := c.parse(fs, args, "cli.usage.taint"); done {
		return code
	}
	if fs.NArg() > 0 || flagSet(fs, "session") == *all {
		return c.usageError("cli.usage.taint", "")
	}
	if c.refuseAgent("taint clear", c.guardConfig()) {
		return ExitFail
	}
	store, code := c.openStore()
	if store == nil {
		return code
	}
	// --yes skips the long question, not the terminal: a taint mark is what
	// holds back a session after untrusted input.
	if *yes && !c.confirmWeakening("taint clear") || !*yes && !c.confirmTaint(*all) {
		return ExitFail
	}
	return c.doClear(store, *session, *all)
}

func (c taintCmd) doClear(store *taint.Store, session string, all bool) int {
	if all {
		n, err := store.ClearAll()
		if err != nil {
			return c.fail(err)
		}
		c.printf(c.Out, "cli.taint.cleared_all", "count", itoa(n))
		return ExitOK
	}
	id, err := clearSession(store, session)
	if err != nil {
		return c.fail(err)
	}
	c.printf(c.Out, "cli.taint.cleared", "id", id[:shortID])
	return ExitOK
}

// clearSession ends the taint of one session and returns its hashed file id.
// ref is the id the host uses, which is the normal case, or the leading digits
// of the session hash that the dashboard shows, because the audit log keeps
// only the hash. The dashboard calls the same Release, so both remove the same
// files. A session with no state is not an error, as before.
func clearSession(store *taint.Store, ref string) (string, error) {
	if _, ok := store.Inspect(ref); !ok {
		switch id, err := store.Release(ref); {
		case err == nil:
			return id, nil
		case errors.Is(err, taint.ErrAmbiguousSession):
			return "", err
		}
	}
	return taint.SessionID(ref), store.Clear(ref)
}

// confirmTaint asks on the terminal itself, not on stdin: a pipe or a script
// that feeds stdin must not be able to answer for the person.
func (c taintCmd) confirmTaint(all bool) bool {
	if c.Tty == nil {
		c.printf(c.Err, "cli.taint.need_tty")
		return false
	}
	tty, err := c.Tty()
	if err != nil {
		c.printf(c.Err, "cli.taint.need_tty")
		return false
	}
	defer func() { _ = tty.Close() }()
	if all {
		c.print(c.Out, "cli.taint.confirm_all")
	} else {
		c.print(c.Out, "cli.taint.confirm_session")
	}
	if answer := readLine(tty); answer != "y" && answer != "yes" {
		c.printf(c.Err, "cli.taint.aborted")
		return false
	}
	return true
}

func readLine(r io.Reader) string {
	line, _ := bufio.NewReader(r).ReadString('\n')
	return strings.ToLower(strings.TrimSpace(line))
}

// tierLabel is the session tier, or "unreadable" for a damaged file.
func tierLabel(e taint.Entry) string {
	if e.Err != nil {
		return "unreadable"
	}
	return e.State.Tier.String()
}

func sourceList(e taint.Entry) string {
	parts := make([]string, 0, len(e.State.Sources))
	for _, s := range e.State.Sources {
		parts = append(parts, s.Kind+":"+s.Ref)
	}
	return strings.Join(parts, ", ")
}

// decayText says when the taint of a session drops or why it does not. A
// damaged state never decays, and a state without taint has nothing to drop.
func (c taintCmd) decayText(store *taint.Store, e taint.Entry) string {
	if e.Err != nil {
		return c.Msg.Text("cli.taint.decay_never", "why", taint.NeverUnknownAge)
	}
	plan, ok := store.DecayPlan(e.State)
	switch {
	case !ok:
		return c.Msg.Text("cli.taint.decay_none")
	case plan.Never != "":
		return c.Msg.Text("cli.taint.decay_never", "why", plan.Never)
	}
	return c.Msg.Text("cli.taint.decay_in", "in", humanDuration(max(plan.In, 0)))
}

// age renders the time since the session was last marked in the largest whole unit.
func (c taintCmd) age(e taint.Entry) string {
	return humanDuration(max(c.Now().Sub(e.Modified), 0))
}

// humanDuration renders d in the largest whole unit.
func humanDuration(d time.Duration) string {
	switch {
	case d >= 24*time.Hour:
		return itoa(int(d/(24*time.Hour))) + "d"
	case d >= time.Hour:
		return itoa(int(d/time.Hour)) + "h"
	case d >= time.Minute:
		return itoa(int(d/time.Minute)) + "m"
	}
	return itoa(int(d/time.Second)) + "s"
}
