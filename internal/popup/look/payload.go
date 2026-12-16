package look

import (
	"fmt"
	"math"
	"strings"
)

const byteMax = 255

// Colors resolves every colour role (dark only) to #RRGGBB or #RRGGBBAA.
func (t *Tokens) Colors() map[string]string {
	out := make(map[string]string, len(t.Color))
	for name, ref := range t.Color {
		hexValue := strings.ToUpper(t.Palette[ref.Ref])
		if ref.Alpha != "" {
			// Round half to even, like the packaged reference, so 0.30 gives 4C.
			hexValue += fmt.Sprintf("%02X", int(math.RoundToEven(t.Alpha[ref.Alpha]*byteMax)))
		}
		out[name] = hexValue
	}
	return out
}

// payloadKeys are the tables the window script receives.
var payloadKeys = []string{"typography", "space", "radius", "size", "motion", "animation", "layout", "brand", "mark", "wordmark"} //nolint:gochecknoglobals // read-only table, never modified

// Payload returns the look as plain JSON data for the window script: resolved
// colours and the scales. The script reads fields that the file leaves out as
// null or zero, so shapes get their defaults here.
func (t *Tokens) Payload() map[string]any {
	out := map[string]any{"colors": t.Colors()}
	for _, k := range payloadKeys {
		out[k] = t.table[k]
	}
	out["mark"] = t.markPayload()
	return out
}

func (t *Tokens) markPayload() map[string]any {
	mark := map[string]any{}
	if src, ok := t.table["mark"].(map[string]any); ok {
		for k, v := range src {
			mark[k] = v
		}
	}
	shapes := make([]any, 0, len(t.Mark.Shapes))
	for _, shape := range tables(mark["shapes"]) {
		fillShape(shape)
		shapes = append(shapes, shape)
	}
	mark["shapes"] = shapes
	return mark
}

// fillShape adds the fields a shape may leave out, with the defaults the
// window script expects: no role, no clip, no outline.
func fillShape(shape map[string]any) {
	for _, k := range []string{"role", "clip"} {
		if _, ok := shape[k]; !ok {
			shape[k] = nil
		}
	}
	if _, ok := shape["stroke"]; !ok {
		shape["stroke"] = int64(0)
	}
}

// tables reads an array of tables, which the decoder returns as either of two types.
func tables(v any) []map[string]any {
	switch list := v.(type) {
	case []map[string]any:
		return list
	case []any:
		out := make([]map[string]any, 0, len(list))
		for _, item := range list {
			if m, ok := item.(map[string]any); ok {
				out = append(out, m)
			}
		}
		return out
	}
	return nil
}
