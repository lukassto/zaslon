package banner

import "strconv"

// ANSI 256 colour cube: indexes start at 16, each channel has 6 levels.
const (
	cubeBase   = 16
	cubeLevels = 5
	cubeStride = 6
)

func lerp(a, b rgb, t float64) rgb {
	f := func(x, y uint8) uint8 { return uint8(float64(x) + (float64(y)-float64(x))*t + 0.5) }
	return rgb{f(a.r, b.r), f(a.g, b.g), f(a.b, b.b)}
}

// gradient maps t in 0..1 onto the three stops.
func (t *theme) gradient(pos float64) rgb {
	if pos < 0.5 {
		return lerp(t.stops[0], t.stops[1], pos*2)
	}
	return lerp(t.stops[1], t.stops[2], (pos-0.5)*2)
}

func dim(c rgb, f float64) rgb {
	return rgb{uint8(float64(c.r) * f), uint8(float64(c.g) * f), uint8(float64(c.b) * f)}
}

// esc returns the foreground sequence for c in mode m, empty without colour.
func (t *theme) esc(m Mode, c rgb) string {
	switch m {
	case TrueColor:
		s := t.ansi.TrueColor
		return s.Prefix + strconv.Itoa(int(c.r)) + s.Separator + strconv.Itoa(int(c.g)) + s.Separator + strconv.Itoa(int(c.b)) + s.Suffix
	case ANSI256:
		q := func(v uint8) int { return int(float64(v)/255*cubeLevels + 0.5) }
		idx := cubeBase + cubeStride*cubeStride*q(c.r) + cubeStride*q(c.g) + q(c.b)
		return t.ansi.Color256.Prefix + strconv.Itoa(idx) + t.ansi.Color256.Suffix
	case None:
	}
	return ""
}
