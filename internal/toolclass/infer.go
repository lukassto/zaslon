package toolclass

import "slices"

// Reasons an input has no class, as stable codes for messages.
const (
	ReasonMixed   = "mixed"
	ReasonBad     = "bad_value"
	ReasonUnknown = "unknown_field"
)

// Inference is what the input keys of one call say.
type Inference struct {
	// Class is "" when the input fits no class.
	Class string
	// Reason is one of the Reason codes when Class is empty.
	Reason string
	// Target is the value of the field that names what the call touches.
	Target string
}

// Infer reads the class of a call from its input. Only keys and the value
// types decide, never what a value says. A target field must hold a non empty
// string. Any other field must hold a flag, a number or null, except the
// describing fields, which may hold a string. A string or a nested value in
// any other field is something the guard cannot judge, so the shape is unknown.
func (c Config) Infer(input map[string]any) Inference {
	var found []string
	var inf Inference
	for key, v := range input {
		name, isTarget := c.classOf(key)
		switch {
		case isTarget:
			s, ok := v.(string)
			if !ok || s == "" {
				return Inference{Reason: ReasonBad}
			}
			found = append(found, key)
			inf.Class, inf.Target = name, s
		case c.fits(key, v):
		default:
			return Inference{Reason: ReasonUnknown}
		}
	}
	switch {
	case len(found) > 1:
		return Inference{Reason: ReasonMixed}
	case len(found) == 0:
		return Inference{Class: ClassNone}
	}
	return inf
}

// classOf returns the class that names a field as its target.
func (c Config) classOf(field string) (string, bool) {
	for name, cl := range c.Classes {
		if slices.Contains(cl.Fields, field) {
			return name, true
		}
	}
	return "", false
}

// fits says whether a field that names no target is harmless to the shape.
func (c Config) fits(key string, v any) bool {
	switch v.(type) {
	case nil, bool, float64, int, int64:
		return true
	case string:
		return slices.Contains(c.DescribingField, key)
	}
	return false
}

// ShapeWord is the class word of the shape of a call: the class, or "other".
func (i Inference) ShapeWord() string {
	if i.Class == "" {
		return ShapeOther
	}
	return i.Class
}

// Shape is the shape of a call of the tool in the audit log: the tool name and
// the class word, never a value of the input.
func (i Inference) Shape(tool string) string { return tool + " " + i.ShapeWord() }
