package shell

// addCommand appends a command and places it in its pipeline.
func (b *builder) addCommand(cmd Command, c ctx) int {
	if len(b.a.Commands) >= b.lim.MaxCommands {
		b.abort(noteTooManyCommands)
	}
	pipe, pos := c.pipe, c.pos
	if pipe < 0 {
		pipe, pos = len(b.a.Pipelines), 0
		b.a.Pipelines = append(b.a.Pipelines, nil)
	}
	idx := len(b.a.Commands)
	cmd.Pipeline, cmd.Position = pipe, pos
	if cmd.Sub == "" {
		cmd.Sub = c.sub
	}
	b.a.Commands = append(b.a.Commands, cmd)
	b.a.Pipelines[pipe] = append(b.a.Pipelines[pipe], idx)
	return idx
}

// nullCommand records a statement that has redirections or assignments but no
// command word. Bash runs the null command ":" for it, which still opens the
// files. A bare assignment (NAME=value alone) is recorded the same way: it
// changes the environment of every later command in the line, so rules on
// assignments see it like a prefix assignment of the null command.
func (b *builder) nullCommand(rs []Redirect, assigns assigned, c ctx, rawSrc string) {
	if len(rs) == 0 && len(assigns.texts) == 0 {
		return
	}
	cmd := Command{
		Name: ":", Path: ":", Redirects: rs, Assigns: assigns.texts, UnknownAssigns: assigns.unknown, Wrappers: chainCopy(c.chain), WrapperOpts: optsCopy(c.wopts), Raw: rawSrc,
		Dynamic: unknownTarget(rs),
	}
	b.addCommand(cmd, c)
}

func chainCopy(chain []string) []string {
	if len(chain) == 0 {
		return nil
	}
	return append([]string(nil), chain...)
}

func isDup(op string) bool { return op == "<&" || op == ">&" }

// unknownTarget reports whether a redirect target of a file is unknown. A
// duplication such as 2>&$fd is left out: it names no file.
func unknownTarget(rs []Redirect) bool {
	for _, r := range rs {
		if r.Dynamic && !isDup(r.Op) {
			return true
		}
	}
	return false
}
