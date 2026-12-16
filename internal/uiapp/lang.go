package uiapp

import (
	"context"

	"github.com/lukassto/zaslon/internal/messages"
	"github.com/lukassto/zaslon/internal/uiapi"
)

// textLanguage is the language the texts of one request are worded in. What
// the page itself says (the lang parameter) wins, then the language the owner
// saved in the settings, then the Accept-Language header of the browser. A
// language that the catalog does not have counts as not said, and the answer
// is English, so a new language in the settings never breaks a page.
func (b *Backend) textLanguage(ctx context.Context) string {
	want := uiapi.LangFrom(ctx)
	if tag, ok := messages.Supported(want.Param); ok {
		return tag
	}
	if tag, ok := messages.Supported(b.language(b.readUI().Language)); ok {
		return tag
	}
	if tag, ok := messages.FromAcceptLanguage(want.Accept); ok {
		return tag
	}
	return messages.English
}

// msgFor words the texts of one request. Only the dashboard asks for another
// language: the guard commands that the backend runs stay English.
func (b *Backend) msgFor(ctx context.Context) messages.Messages {
	if l, ok := b.deps.Msg.(messages.Localizer); ok {
		return l.For(b.textLanguage(ctx))
	}
	return b.deps.Msg
}

// reword words a text again that a guard command rendered in English from the
// catalog. A text that no template of the configured set produced, a language
// without a translation and English itself come back unchanged.
func (b *Backend) reword(msg messages.Messages, text string) string {
	if r, ok := msg.(messages.Retranslator); ok && text != "" {
		return r.Retranslate(text, b.cfg.Texts.Retranslate...)
	}
	return text
}
