package cli

import (
	"io"
	"path/filepath"
	"slices"
	"strings"

	"github.com/lukassto/zaslon/internal/canary"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/secrets"
)

// defaultCanaryKind is the decoy that tempts most: a project .env file.
const defaultCanaryKind = "env-bundle"

func (c canaryCmd) plant(args []string) int {
	fs := c.newFlags("canary plant")
	kind := fs.String("kind", defaultCanaryKind, "")
	dir := fs.String("dir", "", "")
	name := fs.String("name", "", "")
	yes := fs.Bool("yes", false, "")
	if done, code := c.parse(fs, args, "cli.usage.canary"); done {
		return code
	}
	if fs.NArg() > 0 {
		return c.usageError("cli.usage.canary", "")
	}
	store, code := c.open("plant")
	if store == nil {
		return code
	}
	if !slices.Contains(store.Kinds(), *kind) {
		c.printf(c.Err, "cli.canary.bad_kind", "kind", *kind, "kinds", strings.Join(store.Kinds(), ", "))
		return ExitUsage
	}
	written, target := c.absDir(*dir)
	if code := c.refuseCredentialDir(written, target); code != ExitOK {
		return code
	}
	if !c.confirmCanary(*yes, "canary plant", c.Msg.Text("cli.canary.confirm_plant", "kind", *kind, "dir", target)) {
		return ExitFail
	}
	item, err := store.Plant(canary.Spec{Kind: *kind, Dir: target, Name: *name})
	if err != nil {
		return c.fail(err)
	}
	c.printf(c.Out, "cli.canary.planted", "id", item.ID, "kind", item.Kind, "path", item.Path, "ref", item.Ref(hashConfig()))
	c.printf(c.Out, "cli.canary.keep_out_of_vcs", "name", filepath.Base(item.Path))
	return ExitOK
}

func (c canaryCmd) remove(args []string) int {
	fs := c.newFlags("canary remove")
	yes := fs.Bool("yes", false, "")
	// The flag package stops at the first operand, so --yes after the id would
	// be lost: take the id out first.
	flags, ids := splitOperands(args)
	if done, code := c.parse(fs, flags, "cli.usage.canary"); done {
		return code
	}
	if len(ids) != 1 {
		return c.usageError("cli.usage.canary", "")
	}
	store, code := c.open("remove")
	if store == nil {
		return code
	}
	id := ids[0]
	if !c.confirmCanary(*yes, "canary remove", c.Msg.Text("cli.canary.confirm_remove", "id", id)) {
		return ExitFail
	}
	r, err := store.Remove(id)
	if err != nil {
		return c.fail(err)
	}
	switch r.File {
	case canary.FileRemoved:
		c.printf(c.Out, "cli.canary.removed", "id", r.Canary.ID, "path", r.Canary.Path)
	case canary.FileMissing:
		c.printf(c.Out, "cli.canary.removed_missing", "id", r.Canary.ID, "path", r.Canary.Path)
	case canary.FileChanged:
		c.printf(c.Out, "cli.canary.removed_changed", "id", r.Canary.ID, "path", r.Canary.Path)
	}
	return ExitOK
}

// absDir makes the chosen directory absolute and clean. Empty means the
// working directory. It returns the directory as written and with symbolic
// links resolved, which is where the decoy lands.
func (c canaryCmd) absDir(dir string) (written, resolved string) {
	if dir == "" {
		dir = c.Platform.Cwd
	}
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(c.Platform.Cwd, dir)
	}
	written = filepath.Clean(dir)
	if r, err := c.Canary.FS.EvalSymlinks(written); err == nil {
		return written, r
	}
	return written, written
}

// refuseCredentialDir stops a plant into a directory that holds real
// credentials. The list of those directories comes from the credential
// catalogue of internal/secrets, so it is data and not a second list. The
// directory and the home directory are compared as written and with links
// resolved, so a link into ~/.aws does not get around it, and neither does a
// home directory that is itself reached through a link.
func (c canaryCmd) refuseCredentialDir(dirs ...string) int {
	home := c.Platform.Home
	if home == "" {
		c.printf(c.Err, "cli.canary.no_home")
		return ExitFail
	}
	r, err := secrets.New(secrets.Options{})
	if err != nil {
		return c.fail(err)
	}
	cat := policy.NewSecretsCatalogue(r)
	homes := []string{home}
	if h, err := c.Canary.FS.EvalSymlinks(home); err == nil && h != home {
		homes = append(homes, h)
	}
	for _, h := range homes {
		for _, d := range cat.Dirs(h) {
			for _, dir := range dirs {
				if within(dir, d) {
					c.printf(c.Err, "cli.canary.credential_dir", "dir", dir, "match", d)
					return ExitFail
				}
			}
		}
	}
	return ExitOK
}

// within reports whether dir is base or below it, ignoring case because the
// default file systems of macOS and Windows do.
func within(dir, base string) bool {
	rel, err := filepath.Rel(strings.ToLower(base), strings.ToLower(dir))
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// confirmCanary asks the long question on the terminal, or with --yes only
// the short one: no flag skips the terminal, see confirmWeakening.
func (c canaryCmd) confirmCanary(yes bool, command, prompt string) bool {
	if yes {
		return c.confirmWeakening(command)
	}
	return c.confirmOnTTY(prompt) && c.requireFactor(command)
}

// confirmOnTTY asks on the terminal itself, not on stdin: a pipe or a script
// that feeds stdin must not answer for the person.
func (c canaryCmd) confirmOnTTY(prompt string) bool {
	if c.Tty == nil {
		c.print(c.Err, "cli.canary.need_tty")
		return false
	}
	tty, err := c.Tty()
	if err != nil {
		c.print(c.Err, "cli.canary.need_tty")
		return false
	}
	defer func() { _ = tty.Close() }()
	_, _ = io.WriteString(c.Out, prompt)
	if answer := readLine(tty); answer != "y" && answer != "yes" {
		c.print(c.Err, "cli.canary.aborted")
		return false
	}
	return true
}

// splitOperands separates the words that start with a dash from the others.
// It serves commands whose flags are all switches.
func splitOperands(args []string) (flags, operands []string) {
	for _, a := range args {
		if strings.HasPrefix(a, "-") {
			flags = append(flags, a)
		} else {
			operands = append(operands, a)
		}
	}
	return flags, operands
}
