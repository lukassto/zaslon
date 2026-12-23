package shell

import "mvdan.cc/sh/v3/syntax"

// redirects resolves redirections. Heredoc and here-string bodies are
// recorded, not executed.
func (b *builder) redirects(rs []*syntax.Redirect, c ctx) []Redirect {
	out := make([]Redirect, 0, len(rs))
	for _, r := range rs {
		b.scan(r, c)
		out = append(out, b.redirect(r, c))
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// redirect resolves one redirection.
func (b *builder) redirect(r *syntax.Redirect, c ctx) Redirect {
	red := Redirect{Op: r.Op.String()}
	if r.N != nil {
		red.FD = r.N.Value
	}
	if r.Op == syntax.Hdoc || r.Op == syntax.DashHdoc {
		red.Target = b.wordSrc(r.Word)
		red.Body, red.BodyDynamic = b.heredocBody(r, c.sc)
		return red
	}
	if r.Op == syntax.WordHdoc {
		b.hereString(&red, r, c)
		return red
	}
	b.fileTarget(&red, r, c)
	return red
}

// hereString resolves the word of <<<. It is both the target and the body.
func (b *builder) hereString(red *Redirect, r *syntax.Redirect, c ctx) {
	text, ok := b.joinWord(r.Word, c.sc)
	if !ok {
		text, red.BodyDynamic = b.wordSrc(r.Word), true
	}
	red.Target, red.Body = text, text
}

// fileTarget resolves the target of every other redirection. A glob in the
// target makes it depend on the file system.
func (b *builder) fileTarget(red *Redirect, r *syntax.Redirect, c ctx) {
	text, ok := b.joinWord(r.Word, c.sc)
	switch {
	case !ok:
		text, red.Dynamic = b.wordSrc(r.Word), true
		b.noteRedirect()
	case hasGlob(r.Word):
		red.Dynamic = true
		b.noteRedirect()
	}
	red.Target = text
}

// noteRedirect records that a redirect target is unknown.
func (b *builder) noteRedirect() {
	b.note(noteRedirectDynamic)
	b.a.RedirectNote = b.cfg.notes[noteRedirectDynamic]
}
