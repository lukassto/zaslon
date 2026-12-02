package app

import (
	"context"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/lukassto/zaslon/internal/blast"
	"github.com/lukassto/zaslon/internal/messages"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/shell"
)

// Blast turns a rule's blast kind into one line of numbers for the reason of
// an ask or deny. It runs only for a verdict that needs a human and only for
// a rule that names a kind. Any failure, including the time budget running
// out, yields no line: the verdict never depends on it.
type Blast struct {
	m      blast.Measurer
	budget time.Duration
	msg    messages.Messages

	once sync.Once
	tbl  blastTable
	err  error
}

// NewBlast returns a Blast over the measurer. A zero or negative budget turns
// the line off.
func NewBlast(m blast.Measurer, budget time.Duration, msg messages.Messages) *Blast {
	return &Blast{m: m, budget: budget, msg: msg}
}

// Line measures and renders. It returns "" when there is nothing to say.
func (b *Blast) Line(ctx context.Context, kind string, call policy.Call, an shell.Analysis) string {
	if !b.ready(kind, an) {
		return ""
	}
	ctx, cancel := context.WithTimeout(ctx, b.budget)
	defer cancel()
	switch kind {
	case blast.KindPathTree:
		return b.pathTree(ctx, call, an)
	case blast.KindFileOverwrite:
		return b.overwrite(call, an)
	case blast.KindGitDirty:
		return b.gitDirty(ctx, call, an)
	case blast.KindGitRewrite:
		return b.gitRewrite(ctx, call, an)
	}
	return ""
}

// ready reports whether a line can be measured at all: the feature is on, the
// kind is known, the data loaded and the command was read.
func (b *Blast) ready(kind string, an shell.Analysis) bool {
	if b == nil || b.budget <= 0 || !blast.Valid(kind) || b.m.FS == nil || an.Unparseable {
		return false
	}
	b.once.Do(func() { b.tbl, b.err = loadBlastTable(blastYAML) })
	return b.err == nil
}

func (b *Blast) pathTree(ctx context.Context, call policy.Call, an shell.Analysis) string {
	req, ok := b.treeRequestOf(call, an)
	if !ok {
		return ""
	}
	targets, capped, err := b.m.Expand(req.targets)
	if err != nil {
		return ""
	}
	res, err := b.m.Tree(ctx, targets, req.recursive)
	if err != nil {
		return ""
	}
	res.AtLeast = res.AtLeast || capped
	return b.msg.Text(req.message,
		"cmd", req.cmd, "count", b.number(res.Files, res.AtLeast),
		"noun", b.noun(res.Files), "size", b.size(res.Bytes),
		"target", b.targetMore(b.show(req.targets[0], call), len(req.targets)-1))
}

func (b *Blast) overwrite(call policy.Call, an shell.Analysis) string {
	target := b.writeTarget(call, an)
	if target == "" {
		return ""
	}
	res, err := b.m.Overwrite(target)
	if err != nil {
		return ""
	}
	if !res.Exists {
		return b.msg.Text("blast.overwrite.new", "target", b.show(target, call))
	}
	return b.msg.Text("blast.overwrite.exists", "target", b.show(target, call), "size", b.size(res.Size), "age", b.age(res.Age))
}

func (b *Blast) gitDirty(ctx context.Context, call policy.Call, an shell.Analysis) string {
	req, ok := b.gitRequestOf(call, an)
	if !ok || b.m.Git == nil {
		return ""
	}
	res, err := b.m.Dirty(ctx, req.dir, req.repo...)
	if err != nil {
		return ""
	}
	g := b.tbl.Git
	for _, v := range g.CleanVerbs {
		if req.verb == v {
			return b.msg.Text(g.CleanMessage, "count", b.number(res.Untracked, res.AtLeast), "noun", b.noun(res.Untracked))
		}
	}
	return b.msg.Text(g.DiscardMessage, "count", b.number(res.Modified, res.AtLeast), "noun", b.noun(res.Modified))
}

func (b *Blast) gitRewrite(ctx context.Context, call policy.Call, an shell.Analysis) string {
	req, ok := b.gitRequestOf(call, an)
	if !ok || b.m.Git == nil || req.verb != b.tbl.Git.PushVerb {
		return ""
	}
	p, ok := b.pushRef(req)
	if !ok {
		return ""
	}
	res, err := b.m.Rewrite(ctx, req.dir, p.src, p.remote, p.branch, req.repo...)
	if err != nil {
		return ""
	}
	return b.msg.Text("blast.rewrite", "count", b.number(res.Commits, res.AtLeast),
		"noun", b.commitNoun(res.Commits), "ref", p.remote+"/"+p.branch)
}

// show renders a path for people: relative to the working directory with a
// leading "./", under the home directory with "~", else as it is.
func (b *Blast) show(p string, call policy.Call) string {
	if call.Cwd != "" {
		if p == call.Cwd {
			return "."
		}
		if rest, ok := strings.CutPrefix(p, strings.TrimSuffix(call.Cwd, "/")+"/"); ok {
			return "./" + rest
		}
	}
	if call.Home != "" {
		if p == call.Home {
			return "~"
		}
		if rest, ok := strings.CutPrefix(p, strings.TrimSuffix(call.Home, "/")+"/"); ok {
			return path.Join("~", rest)
		}
	}
	return p
}
