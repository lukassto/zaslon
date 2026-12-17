package look

import "github.com/lukassto/zaslon/internal/popup/assets"

// Layout is the [layout] table.
type Layout struct {
	BrandVariant string `toml:"brand_variant"`
}

// BrandLayout is one of [brand.a], [brand.b] and [brand.c].
type BrandLayout struct {
	HeaderMark  int    `toml:"header_mark" json:"header_mark"`
	HeaderWord  bool   `toml:"header_word" json:"header_word"`
	Footer      string `toml:"footer" json:"footer"`
	FooterMark  int    `toml:"footer_mark" json:"footer_mark"`
	Word        string `toml:"word" json:"word"`
	StripHeight int    `toml:"strip_height" json:"strip_height"`
}

// Spacing is the [space] table: a multiple of four each.
type Spacing struct {
	S1 int `toml:"s1"`
	S2 int `toml:"s2"`
	S3 int `toml:"s3"`
	S4 int `toml:"s4"`
	S5 int `toml:"s5"`
}

// Radius is the [radius] table.
type Radius struct {
	Control int `toml:"control"`
	Small   int `toml:"small"`
}

// MarkShape is one shape of the mark: a polygon (Points) or a rect.
type MarkShape struct {
	Kind    string      `toml:"kind"`
	X       int         `toml:"x"`
	Y       int         `toml:"y"`
	W       int         `toml:"w"`
	H       int         `toml:"h"`
	Points  [][]float64 `toml:"points"`
	Opacity float64     `toml:"opacity"`
	Role    string      `toml:"role"`
	Stroke  int         `toml:"stroke"`
	Clip    string      `toml:"clip"`
}

// Mark is the [mark] table.
type Mark struct {
	Viewbox int                      `toml:"viewbox"`
	Inset   int                      `toml:"inset"`
	Unit    int                      `toml:"unit"`
	Shapes  []MarkShape              `toml:"shapes"`
	Clips   map[string][][][]float64 `toml:"clips"`
}

// Wordmark is the [wordmark] table: the letters of the horizontal lockup.
type Wordmark struct {
	Cap    int             `toml:"cap"`
	Gap    int             `toml:"gap"`
	Glyphs [][][][]float64 `toml:"glyphs"`
}

// Tokens is the whole look.
type Tokens struct {
	Palette    map[string]string      `toml:"palette"`
	Alpha      map[string]float64     `toml:"alpha"`
	Color      map[string]ColorRef    `toml:"color"`
	Typography map[string]TypeStyle   `toml:"typography"`
	Space      Spacing                `toml:"space"`
	Radius     Radius                 `toml:"radius"`
	Size       Size                   `toml:"size"`
	Motion     Motion                 `toml:"motion"`
	Animation  Animation              `toml:"animation"`
	Sound      Sound                  `toml:"sound"`
	Layout     Layout                 `toml:"layout"`
	Brand      map[string]BrandLayout `toml:"brand"`
	Mark       Mark                   `toml:"mark"`
	Wordmark   Wordmark               `toml:"wordmark"`

	table map[string]any
}

// MarkFile is the name the mark file goes by in messages.
const MarkFile = "data/zaslon-mark.svg"

// MarkSVG returns the text of the packaged mark.
func MarkSVG() string { return string(assets.MarkSVG) }
