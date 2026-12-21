package cli

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/lukassto/zaslon/internal/doctor"
	"github.com/lukassto/zaslon/internal/settings"
	"github.com/lukassto/zaslon/internal/steps"
)

// hookRef is one hook command of the host settings under its event.
type hookRef struct{ event, command string }

// settingsHooks lists the hook commands of a settings file. An empty file has
// none. A file that is not JSON is an error, and the caller then shows the
// full diff instead.
func settingsHooks(data []byte) ([]hookRef, error) {
	if len(data) == 0 {
		return nil, nil
	}
	var doc struct {
		Hooks map[string][]struct {
			Hooks []struct {
				Command string `json:"command"`
			} `json:"hooks"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("settings are not JSON: %w", err)
	}
	var refs []hookRef
	for event, groups := range doc.Hooks {
		for _, g := range groups {
			for _, h := range g.Hooks {
				refs = append(refs, hookRef{event, h.Command})
			}
		}
	}
	sort.Slice(refs, func(i, j int) bool {
		if refs[i].event != refs[j].event {
			return refs[i].event < refs[j].event
		}
		return refs[i].command < refs[j].command
	})
	return refs, nil
}

// hookChanges are the hook commands the plan adds and removes. ok is false
// when the files cannot be compared or the plan changes no hook, so that the
// full diff is shown instead and nothing the person confirms is hidden.
func hookChanges(plan *settings.Plan) (added, removed []hookRef, ok bool) {
	before, err1 := settingsHooks(plan.Before)
	after, err2 := settingsHooks(plan.After)
	if err1 != nil || err2 != nil {
		return nil, nil, false
	}
	for _, r := range after {
		if !slices.Contains(before, r) {
			added = append(added, r)
		}
	}
	for _, r := range before {
		if !slices.Contains(after, r) {
			removed = append(removed, r)
		}
	}
	return added, removed, len(added)+len(removed) > 0
}

// showCompactPlan tells in a few dim lines what the plan changes: how many
// hooks go in or out of which file, one line per command, and the notes of the
// scope as one amber line each. It reports false when the plan has to be shown
// as a diff.
func (c shared) showCompactPlan(sv *steps.View, plan *settings.Plan, scope string) bool {
	added, removed, ok := hookChanges(plan)
	if !ok {
		return false
	}
	if settings.Scope(scope) == settings.ScopeManaged {
		c.line(c.Out, sv.Tail(c.Msg.Text("cli.managed.target", "path", c.tilde(plan.Target)), ""))
	}
	c.hookBlock(sv, added, "cli.setup.plan_add_one", "cli.setup.plan_add_many", plan.Path)
	c.hookBlock(sv, removed, "cli.setup.plan_remove_one", "cli.setup.plan_remove_many", plan.Path)
	for _, n := range plan.Notes {
		c.line(c.Out, sv.Note(doctor.Clean(n), ""))
	}
	return true
}

// hookBlock is one count line and one line per hook command.
func (c shared) hookBlock(sv *steps.View, refs []hookRef, one, many, path string) {
	if len(refs) == 0 {
		return
	}
	key := many
	if len(refs) == 1 {
		key = one
	}
	c.line(c.Out, sv.Tail(c.Msg.Text(key, "count", strconv.Itoa(len(refs)), "path", c.tilde(path)), ""))
	width := 0
	for _, r := range refs {
		width = max(width, utf8.RuneCountInString(doctor.Clean(r.event)))
	}
	for _, r := range refs {
		event := doctor.Clean(r.event)
		pad := strings.Repeat(" ", width-utf8.RuneCountInString(event))
		c.line(c.Out, sv.Tail("  "+event+pad+" "+c.Msg.Text("cli.setup.plan_hook", "command", c.shortHome(doctor.Clean(r.command))), ""))
	}
}

// askAdd is the question of init on a colour terminal, in the style of
// `zaslon update`. It is asked exactly where the full-diff question is asked
// and means the same: only y or yes continues.
func (c shared) askAdd(sv *steps.View) bool {
	if !c.Platform.StdinTTY {
		c.printf(c.Err, "cli.settings.need_yes")
		return false
	}
	c.line(c.Out, "")
	_, _ = io.WriteString(c.Out, sv.Tail(c.Msg.Text("cli.setup.confirm_add"), ""))
	line, _ := bufio.NewReader(c.In).ReadString('\n')
	return c.accepted(line)
}
