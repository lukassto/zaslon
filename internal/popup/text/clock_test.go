package text

import (
	"testing"

	"github.com/lukassto/zaslon/internal/popup/assets"
)

func TestClockFormatsMinutesAndSeconds(t *testing.T) {
	tests := map[int]string{0: "0:00", 9: "0:09", 59: "0:59", 60: "1:00", 90: "1:30", 299: "4:59", 300: "5:00", 3600: "60:00", -5: "0:00"}
	for seconds, want := range tests {
		if got := Clock(seconds); got != want {
			t.Errorf("Clock(%d) = %q, want %q", seconds, got, want)
		}
	}
}

func TestWaitNamesTheWholeWait(t *testing.T) {
	m, err := LoadCatalog(assets.MessagesTOML)
	if err != nil {
		t.Fatal(err)
	}
	tests := map[int]string{300: "5 min", 60: "1 min", 120: "2 min", 90: "90 s", 45: "45 s", 1: "1 s"}
	for seconds, want := range tests {
		if got := m.Wait(seconds); got != want {
			t.Errorf("Wait(%d) = %q, want %q", seconds, got, want)
		}
	}
}
