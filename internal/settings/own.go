package settings

import (
	"bytes"
	"encoding/json"
)

// location says where settings["hooks"][event] is, and which of the two
// levels exist.
type location struct {
	root, hooks, array span
	hasHooks, hasArray bool
}

func (c *Config) locate(doc []byte, event string) (location, error) {
	loc := location{root: rootValue(doc)}
	hm, ok, err := findMember(doc, loc.root, "hooks")
	if err != nil {
		return loc, c.describe(err)
	}
	if !ok {
		return loc, nil
	}
	if !isKind(doc, hm.val, '{') {
		return loc, c.describe(&shapeError{where: "hooks"})
	}
	loc.hasHooks, loc.hooks = true, hm.val
	em, ok, err := findMember(doc, hm.val, event)
	if err != nil {
		return loc, c.describe(err)
	}
	if !ok {
		return loc, nil
	}
	if !isKind(doc, em.val, '[') {
		return loc, c.describe(&shapeError{where: "hooks." + event, array: true})
	}
	loc.hasArray, loc.array = true, em.val
	return loc, nil
}

// ownIn describes where Zaslon entries sit in an event array.
type ownIn struct {
	group      span
	ownCount   int
	otherCount int
	exact      bool
}

// countOwn counts Zaslon and other hooks in one matcher group.
func (c *Config) countOwn(doc []byte, hooks span, arg string) (own, other int) {
	for _, h := range elements(doc, hooks) {
		if a, ok := c.ownArg(doc[h.start:h.end]); ok && a == arg {
			own++
		} else {
			other++
		}
	}
	return own, other
}

func (c *Config) findOwn(doc []byte, array span, arg string, want any) ([]ownIn, error) {
	wantJSON, _ := json.Marshal(want)
	var out []ownIn
	for _, el := range elements(doc, array) {
		if !isKind(doc, el, '{') {
			continue
		}
		hm, ok, err := findMember(doc, el, "hooks")
		if err != nil {
			return nil, c.describe(err)
		}
		if !ok || !isKind(doc, hm.val, '[') {
			continue
		}
		own, other := c.countOwn(doc, hm.val, arg)
		if own == 0 {
			continue
		}
		exact := own == 1 && other == 0 && sameJSON(doc[el.start:el.end], wantJSON)
		out = append(out, ownIn{group: el, ownCount: own, otherCount: other, exact: exact})
	}
	return out, nil
}

// sameJSON compares two documents ignoring whitespace but not key order,
// because the key order is part of what the installer wrote.
func sameJSON(a, b []byte) bool {
	ca, errA := compactJSON(a)
	cb, errB := compactJSON(b)
	return errA == nil && errB == nil && bytes.Equal(ca, cb)
}

func (c *Config) installEvent(doc []byte, ev Event, opts Options) ([]byte, error) {
	group := c.Group(opts, ev.Arg)
	loc, err := c.locate(doc, ev.Event)
	if err != nil {
		return nil, err
	}
	switch {
	case !loc.hasHooks:
		return insertMember(doc, loc.root, "hooks", map[string][]any{ev.Event: {group}}, true)
	case !loc.hasArray:
		return insertMember(doc, loc.hooks, ev.Event, []any{group}, false)
	}
	return c.mergeGroup(doc, loc, ev, group)
}

// mergeGroup brings the event array that exists to the wanted state: nothing
// to do when it is already right, a replacement in place when only our own
// group is out of date, otherwise our entries are removed and the group is
// appended.
func (c *Config) mergeGroup(doc []byte, loc location, ev Event, group any) ([]byte, error) {
	owns, err := c.findOwn(doc, loc.array, ev.Arg, group)
	if err != nil {
		return nil, err
	}
	switch {
	case len(owns) == 1 && owns[0].exact:
		return doc, nil
	case len(owns) == 1 && owns[0].otherCount == 0:
		text, err := render(group, layoutOf(doc, loc.array, elements(doc, loc.array), false))
		if err != nil {
			return nil, err
		}
		return splice(doc, owns[0].group, text), nil
	case len(owns) > 0:
		return c.reinstall(doc, ev, group)
	}
	return appendElement(doc, loc.array, group)
}

// reinstall removes our scattered entries and adds the group again.
func (c *Config) reinstall(doc []byte, ev Event, group any) ([]byte, error) {
	doc, err := c.removeOwn(doc, ev.Event, ev.Arg)
	if err != nil {
		return nil, err
	}
	loc, err := c.locate(doc, ev.Event)
	if err != nil {
		return nil, err
	}
	if !loc.hasArray {
		return insertMember(doc, loc.hooks, ev.Event, []any{group}, false)
	}
	return appendElement(doc, loc.array, group)
}

// removeOwn removes all Zaslon hooks of one subcommand from an event array
// and drops matcher groups that become empty. An empty event array is left
// for the caller.
func (c *Config) removeOwn(doc []byte, event, arg string) ([]byte, error) {
	for {
		loc, err := c.locate(doc, event)
		if err != nil || !loc.hasArray {
			return doc, err
		}
		owns, err := c.findOwn(doc, loc.array, arg, nil)
		if err != nil || len(owns) == 0 {
			return doc, err
		}
		doc = c.removeFirst(doc, loc.array, owns[0], arg)
	}
}

// removeFirst removes one group, or the first own hook of a mixed group.
func (c *Config) removeFirst(doc []byte, array span, g ownIn, arg string) []byte {
	if g.otherCount == 0 {
		els := elements(doc, array)
		return removeChild(doc, array, els, spanIndex(els, g.group))
	}
	hm, _, _ := findMember(doc, g.group, "hooks")
	hs := elements(doc, hm.val)
	for i, h := range hs {
		if a, ok := c.ownArg(doc[h.start:h.end]); ok && a == arg {
			return removeChild(doc, hm.val, hs, i)
		}
	}
	return doc
}

func spanIndex(list []span, s span) int {
	for i, x := range list {
		if x == s {
			return i
		}
	}
	return -1
}

// ownArg reports whether a hook object is Zaslon's own and for which
// subcommand.
func (c *Config) ownArg(raw []byte) (string, bool) {
	h, ok := parseHook(raw)
	if !ok || h.Type != c.Hook.Type {
		return "", false
	}
	_, arg, ok := c.ParseOwn(h.Command, h.Args)
	return arg, ok
}
