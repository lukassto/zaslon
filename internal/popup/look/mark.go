package look

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var (
	viewboxRe = regexp.MustCompile(`viewBox="0 0 (\d+) \d+"`)
	elementRe = regexp.MustCompile(`<(rect|polygon)\b([^>]*)/?>`)
	attrRe    = regexp.MustCompile(`([\w-]+)="([^"]*)"`)
	numberRe  = regexp.MustCompile(`-?\d+(?:\.\d+)?`)
	clipRe    = regexp.MustCompile(`<clipPath id="([\w-]+)"><path clip-rule="evenodd" d="([^"]*)"/></clipPath>`)
)

func floats(s string) []float64 {
	numbers := numberRe.FindAllString(s, -1)
	out := make([]float64, 0, len(numbers))
	for _, n := range numbers {
		f, _ := strconv.ParseFloat(n, 64)
		out = append(out, f)
	}
	return out
}

func pairs(nums []float64) [][]float64 {
	out := make([][]float64, 0)
	for i := 0; i+1 < len(nums); i += 2 {
		out = append(out, []float64{nums[i], nums[i+1]})
	}
	return out
}

func attrFloat(attrs map[string]string, key string, def float64) float64 {
	if v, ok := attrs[key]; ok {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			return f
		}
	}
	return def
}

// shapeKey writes a shape in a comparable form: kind, geometry, opacity, stroke, clip.
func shapeKey(kind string, geometry any, opacity float64, stroke int, clip string) string {
	return fmt.Sprintf("%s|%v|%v|%d|%s", kind, geometry, opacity, stroke, clip)
}

func fileShapes(svg string) []string {
	elements := elementRe.FindAllStringSubmatch(svg, -1)
	out := make([]string, 0, len(elements))
	for _, m := range elements {
		attrs := map[string]string{}
		for _, a := range attrRe.FindAllStringSubmatch(m[2], -1) {
			attrs[a[1]] = a[2]
		}
		stroke := int(attrFloat(attrs, "stroke-width", 0))
		opacityKey := "fill-opacity"
		if stroke != 0 {
			opacityKey = "stroke-opacity"
		}
		clip := strings.TrimSuffix(strings.TrimPrefix(attrs["clip-path"], "url(#"), ")")
		var geometry any
		if m[1] == "rect" {
			geometry = []float64{attrFloat(attrs, "x", -1), attrFloat(attrs, "y", -1), attrFloat(attrs, "width", -1), attrFloat(attrs, "height", -1)}
		} else {
			geometry = pairs(floats(attrs["points"]))
		}
		out = append(out, shapeKey(m[1], geometry, attrFloat(attrs, opacityKey, 1), stroke, clip))
	}
	return out
}

func tokenShapes(t *Tokens) []string {
	out := make([]string, 0, len(t.Mark.Shapes))
	for _, s := range t.Mark.Shapes {
		var geometry any
		if s.Kind == "rect" {
			geometry = []float64{float64(s.X), float64(s.Y), float64(s.W), float64(s.H)}
		} else {
			geometry = s.Points
		}
		out = append(out, shapeKey(s.Kind, geometry, s.Opacity, s.Stroke, s.Clip))
	}
	return out
}

func fileClips(svg string) map[string][][][]float64 {
	out := map[string][][][]float64{}
	for _, m := range clipRe.FindAllStringSubmatch(svg, -1) {
		var polys [][][]float64
		for _, sub := range strings.Split(m[2], "Z")[1:] {
			if nums := floats(sub); len(nums) > 0 {
				polys = append(polys, pairs(nums))
			}
		}
		out[m[1]] = polys
	}
	return out
}

// MarkProblem says how the mark file and the geometry token differ, or ""
// when they agree: "viewBox", "shapes" or "clips".
func MarkProblem(t *Tokens, svg string) string {
	box := viewboxRe.FindStringSubmatch(svg)
	if box == nil || box[1] != strconv.Itoa(t.Mark.Viewbox) {
		return "viewBox"
	}
	if fmt.Sprint(fileShapes(svg)) != fmt.Sprint(tokenShapes(t)) {
		return "shapes"
	}
	if fmt.Sprint(fileClips(svg)) != fmt.Sprint(t.Mark.Clips) {
		return "clips"
	}
	return ""
}
