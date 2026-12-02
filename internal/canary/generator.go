package canary

import (
	"io"
	"log/slog"
)

// Material is a freshly generated decoy: the file to write and the anchors to
// register. It holds secret-shaped text, so it never prints itself.
type Material struct {
	Kind     string
	FileName string
	Content  []byte
	Anchors  []string
}

// String redacts the content.
func (Material) String() string { return "canary.Material(redacted)" }

// GoString redacts the content for %#v.
func (Material) GoString() string { return "canary.Material(redacted)" }

// LogValue redacts the content for slog.
func (m Material) LogValue() slog.Value { return slog.StringValue("canary.Material(redacted)") }

// Generator builds decoy files from the formats. The random source is injected.
type Generator struct {
	formats Formats
	cfg     Config
	rand    sampler
}

// NewGenerator returns a generator that draws from r, normally crypto/rand.Reader.
func NewGenerator(f Formats, cfg Config, r io.Reader) *Generator {
	return &Generator{formats: f, cfg: cfg, rand: sampler{r: r}}
}

// Generate builds the decoy of one kind.
func (g *Generator) Generate(kind string) (Material, error) {
	spec, ok := g.formats.Kinds[kind]
	if !ok {
		return Material{}, newErr(IDKindUnknown, nil, kind)
	}
	texts := map[string]string{}
	var anchors []string
	for _, id := range placeholders(spec.Template) {
		v, err := g.makeValue(g.formats.Values[id])
		if err != nil {
			return Material{}, err
		}
		texts[id] = v.text
		anchors = append(anchors, g.anchors(g.formats.Values[id], v)...)
	}
	return Material{
		Kind:     kind,
		FileName: spec.FileName,
		Content:  []byte(render(spec.Template, texts)),
		Anchors:  anchors,
	}, nil
}

func (g *Generator) anchors(spec ValueSpec, v value) []string {
	size := len(g.formats.Alphabets[spec.Alphabet])
	return anchorsOf(v.body, size, g.cfg.Match.MinAnchorBits, g.cfg.Limits.MaxAnchorsPerValue)
}
