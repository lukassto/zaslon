package notify

import (
	"testing"
	"time"
)

func TestRangesContain(t *testing.T) {
	d := DurationRange{Min: time.Second, Max: time.Minute}
	for v, want := range map[time.Duration]bool{0: false, time.Second: true, time.Minute: true, time.Hour: false} {
		if got := d.Contains(v); got != want {
			t.Errorf("DurationRange.Contains(%v) = %v", v, got)
		}
	}
	n := IntRange{Min: 1, Max: 3}
	for v, want := range map[int]bool{0: false, 1: true, 3: true, 4: false} {
		if got := n.Contains(v); got != want {
			t.Errorf("IntRange.Contains(%d) = %v", v, got)
		}
	}
}
