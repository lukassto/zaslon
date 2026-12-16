package look

import (
	"errors"
	"fmt"
	"slices"
)

const (
	maxMarkShapes   = 12
	maxMarkPoints   = 24
	minPolyPoints   = 3
	maxGlyphPoints  = 96
	maxGlyphs       = 12
	maxClipPolygons = 4
)

// ContentUnits is how many grid units the drawn box (viewbox minus the insets) is wide.
func (m Mark) ContentUnits() int { return (m.Viewbox - 2*m.Inset) / m.Unit }

// BrandLayout returns the layout chosen by layout.brand_variant.
func (t *Tokens) BrandLayout() BrandLayout { return t.Brand[t.Layout.BrandVariant] }

func (t *Tokens) validateBrand() error {
	if _, ok := t.Brand[t.Layout.BrandVariant]; !ok {
		return errors.New("layout.brand_variant must be a, b or c")
	}
	if t.Mark.Unit <= 0 || t.Mark.Viewbox <= 0 {
		return nil // validateMark reports it
	}
	units := t.Mark.ContentUnits()
	for _, name := range []string{"a", "b", "c"} {
		if err := t.Brand[name].check(name, units); err != nil {
			return err
		}
	}
	return nil
}

func (l BrandLayout) check(name string, units int) error {
	if l.HeaderMark <= 0 || l.FooterMark <= 0 {
		return fmt.Errorf("brand.%s is missing or has no mark size", name)
	}
	if (2*l.HeaderMark)%units != 0 || (2*l.FooterMark)%units != 0 {
		return fmt.Errorf("brand.%s: twice a mark size must be a multiple of %d", name, units)
	}
	if (l.Footer == "strip") != (l.StripHeight > 0) {
		return fmt.Errorf("brand.%s: strip_height must be set exactly when footer is strip", name)
	}
	if !l.knownValues() {
		return fmt.Errorf("brand.%s: footer or word is not a known value", name)
	}
	return nil
}

func (l BrandLayout) knownValues() bool {
	return slices.Contains([]string{"none", "line", "strip"}, l.Footer) && slices.Contains([]string{"text", "drawn"}, l.Word)
}

func (t *Tokens) validateMark() error {
	m := t.Mark
	if m.Unit <= 0 || m.Viewbox-2*m.Inset < m.Unit || (m.Viewbox-2*m.Inset)%m.Unit != 0 || len(m.Shapes) == 0 || len(m.Shapes) > maxMarkShapes {
		return errors.New("mark: the viewbox minus both insets must be a whole number of units, with 1 to 12 shapes")
	}
	low, high := float64(m.Inset), float64(m.Viewbox-m.Inset)
	for i, s := range m.Shapes {
		if err := s.check(m, low, high); err != nil {
			return fmt.Errorf("mark.shapes[%d]: %w", i, err)
		}
	}
	return nil
}

func (s MarkShape) check(m Mark, low, high float64) error {
	if s.Opacity <= 0 || s.Opacity > 1 || s.Stroke < 0 || !validRole(s.Role) {
		return errors.New("opacity, stroke or role is invalid")
	}
	if _, ok := m.Clips[s.Clip]; s.Clip != "" && !ok {
		return errors.New("names an unknown clip")
	}
	for _, p := range s.Corners() {
		if !within(p[0], low, high) || !within(p[1], low, high) {
			return errors.New("must lie inside the viewbox, inside the inset")
		}
	}
	return s.checkKind()
}

func validRole(role string) bool { return role == "" || role == "front" || role == "plate" }

func within(v, low, high float64) bool { return v >= low && v <= high }

func (s MarkShape) checkKind() error {
	if s.Kind == "polygon" {
		if len(s.Points) < minPolyPoints || len(s.Points) > maxMarkPoints {
			return errors.New("a polygon needs 3 to 24 points")
		}
		return nil
	}
	if s.Kind != "rect" || s.W <= 0 || s.H <= 0 {
		return errors.New("kind must be polygon or rect")
	}
	return nil
}

// Corners returns the corner points of the shape.
func (s MarkShape) Corners() [][]float64 {
	if s.Kind != "rect" {
		return s.Points
	}
	x, y, w, h := float64(s.X), float64(s.Y), float64(s.W), float64(s.H)
	return [][]float64{{x, y}, {x + w, y}, {x + w, y + h}, {x, y + h}}
}

func (t *Tokens) validateWordmark() error {
	w := t.Wordmark
	if w.Cap <= 0 || w.Gap < 0 || len(w.Glyphs) == 0 || len(w.Glyphs) > maxGlyphs {
		return errors.New("wordmark: cap, gap or the glyph count is out of range")
	}
	for _, g := range w.Glyphs {
		if err := checkGlyph(g); err != nil {
			return err
		}
	}
	return nil
}

func checkGlyph(g [][][]float64) error {
	if len(g) == 0 || len(g) > maxClipPolygons {
		return errors.New("wordmark: a glyph needs one to four polygons")
	}
	for _, poly := range g {
		if len(poly) < minPolyPoints || len(poly) > maxGlyphPoints {
			return errors.New("wordmark: a glyph polygon needs 3 to 96 points")
		}
	}
	return nil
}
