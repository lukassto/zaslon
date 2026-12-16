package uiapi

import "context"

// Lang is what a request says about the language of the reader. The server
// reads it from the request and the backend decides, because only the backend
// knows the language that the owner saved in the settings.
type Lang struct {
	// Param is the lang query parameter, the language the page itself shows.
	Param string
	// Accept is the Accept-Language header of the request.
	Accept string
}

type langKey struct{}

// WithLang returns a context that carries the language wish of a request.
func WithLang(ctx context.Context, l Lang) context.Context {
	return context.WithValue(ctx, langKey{}, l)
}

// LangFrom returns the language wish of a request, empty when there is none.
func LangFrom(ctx context.Context) Lang {
	l, _ := ctx.Value(langKey{}).(Lang)
	return l
}
