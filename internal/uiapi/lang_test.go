package uiapi

import (
	"context"
	"testing"
)

func TestLangRoundTripsThroughTheContext(t *testing.T) {
	if got := LangFrom(context.Background()); got != (Lang{}) {
		t.Errorf("an empty context holds %+v", got)
	}
	want := Lang{Param: "ru", Accept: "de;q=0.5"}
	if got := LangFrom(WithLang(context.Background(), want)); got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}
