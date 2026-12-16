package uiapp

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"io"
	"path/filepath"
	"slices"
	"strings"

	"github.com/lukassto/zaslon/internal/uiapi"
)

// The allowlist of the logo sanitiser. Anything else is dropped or refused:
// scripts, links, images, styles, event handlers.
func svgElements() []string {
	return []string{"svg", "g", "path", "circle", "rect", "ellipse", "line", "polyline", "polygon", "defs", "lineargradient", "radialgradient", "stop", "title"}
}

func svgAttrs() []string {
	return []string{
		"d", "fill", "stroke", "viewbox", "width", "height", "cx", "cy", "r", "x", "y", "rx", "ry", "x1", "y1", "x2", "y2", "points", "transform",
		"opacity", "stroke-width", "stroke-linecap", "stroke-linejoin", "fill-rule", "clip-rule", "offset", "stop-color", "stop-opacity", "xmlns", "id", "fill-opacity", "stroke-opacity",
	}
}

func pngMagic() []byte { return []byte("\x89PNG\r\n\x1a\n") }

var errSVG = errors.New("the SVG holds something the logo does not allow")

// sanitiseSVG rebuilds an SVG from allowed elements and attributes only. A
// forbidden element ends the whole upload: a logo that needs a script is not a
// logo. An attribute value may use url(#id) and nothing else with url(.
func sanitiseSVG(in []byte) ([]byte, error) {
	dec := xml.NewDecoder(bytes.NewReader(in))
	dec.Strict = true
	dec.Entity = nil
	var out bytes.Buffer
	depth, root := 0, false
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, errSVG
		}
		if err := writeToken(&out, tok, &depth, &root); err != nil {
			return nil, err
		}
	}
	if !root || out.Len() == 0 {
		return nil, errSVG
	}
	return out.Bytes(), nil
}

// writeToken copies one allowed token and refuses any other.
func writeToken(out *bytes.Buffer, tok xml.Token, depth *int, root *bool) error {
	switch t := tok.(type) {
	case xml.StartElement:
		name := strings.ToLower(t.Name.Local)
		if !slices.Contains(svgElements(), name) || (*depth == 0 && name != "svg") {
			return errSVG
		}
		*depth++
		*root = true
		out.WriteString("<" + t.Name.Local)
		attrs, err := allowedAttrs(t.Attr)
		if err != nil {
			return err
		}
		out.WriteString(attrs + ">")
	case xml.EndElement:
		*depth--
		out.WriteString("</" + t.Name.Local + ">")
	case xml.CharData:
		out.WriteString(escapeAttr(strings.TrimSpace(string(t))))
	case xml.ProcInst, xml.Directive:
		return errSVG
	}
	return nil
}

func allowedAttrs(list []xml.Attr) (string, error) {
	var sb strings.Builder
	for _, a := range list {
		name := strings.ToLower(a.Name.Local)
		if strings.HasPrefix(name, "on") || name == "href" || name == "style" || badValue(a.Value) {
			return "", errSVG
		}
		if (a.Name.Space != "" && name != "xmlns") || !slices.Contains(svgAttrs(), name) {
			continue
		}
		sb.WriteString(" " + a.Name.Local + `="` + escapeAttr(a.Value) + `"`)
	}
	return sb.String(), nil
}

func badValue(v string) bool {
	low := strings.ToLower(v)
	if strings.Contains(low, "javascript:") || strings.Contains(low, "data:") || strings.Contains(low, "@import") {
		return true
	}
	i := strings.Index(low, "url(")
	return i >= 0 && !strings.HasPrefix(low[i:], "url(#")
}

func escapeAttr(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

func (b *Backend) logoPath() string {
	for _, n := range []string{"logo.svg", "logo.png"} {
		p := filepath.Join(b.deps.Paths.ConfigDir, n)
		if _, err := b.deps.Files.ReadFile(p); err == nil {
			return p
		}
	}
	return filepath.Join(b.deps.Paths.ConfigDir, "logo.svg")
}

// UploadLogo stores a logo after the proof of presence and returns it as a data
// URL for the page. The logo is only ever shown as an image.
func (b *Backend) UploadLogo(ctx context.Context, who *uiapi.Actor, contentType string, body []byte) (uiapi.LogoResult, error) {
	var name, mime string
	var data []byte
	switch {
	case strings.HasPrefix(contentType, "image/svg+xml"):
		clean, err := sanitiseSVG(body)
		if err != nil {
			return uiapi.LogoResult{}, uiapi.Fail(uiapi.CodeBadRequest, err.Error())
		}
		name, mime, data = "logo.svg", "image/svg+xml", clean
	case strings.HasPrefix(contentType, "image/png") && bytes.HasPrefix(body, pngMagic()):
		name, mime, data = "logo.png", "image/png", body
	default:
		return uiapi.LogoResult{}, uiapi.Fail(uiapi.CodeBadRequest, "a logo is an SVG or a PNG")
	}
	if err := b.deps.Prover.Prove(ctx, who, "change the dashboard logo"); err != nil {
		return uiapi.LogoResult{}, err
	}
	if err := b.deps.Files.WriteFile(filepath.Join(b.deps.Paths.ConfigDir, name), data, b.cfg.PolicyFileMode); err != nil {
		return uiapi.LogoResult{}, uiapi.Fail(uiapi.CodeUnavailable, "the logo could not be written")
	}
	b.auditChange("logo_save")
	return uiapi.LogoResult{DataURL: "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data), Note: "stored as " + name}, nil
}
