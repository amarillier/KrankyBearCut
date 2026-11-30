package cutcore

import (
	"bytes"
	"encoding/base64"
	"encoding/xml"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"math"
	"strconv"
	"strings"
)

// affine is a 2D transform [a c e; b d f].
type affine struct{ a, b, c, d, e, f float64 }

var identity = affine{1, 0, 0, 1, 0, 0}

// mul returns m applied after n (i.e. m * n): child transform n, parent m.
func (m affine) mul(n affine) affine {
	return affine{
		m.a*n.a + m.c*n.b, m.b*n.a + m.d*n.b,
		m.a*n.c + m.c*n.d, m.b*n.c + m.d*n.d,
		m.a*n.e + m.c*n.f + m.e, m.b*n.e + m.d*n.f + m.f,
	}
}

func (m affine) apply(p Point) Point {
	return Point{m.a*p.X + m.c*p.Y + m.e, m.b*p.X + m.d*p.Y + m.f}
}

func parseTransform(s string) affine {
	t := identity
	for s = strings.TrimSpace(s); s != ""; {
		open := strings.Index(s, "(")
		closeIdx := strings.Index(s, ")")
		if open < 0 || closeIdx < open {
			break
		}
		name := strings.TrimSpace(s[:open])
		v := numbers(s[open+1 : closeIdx])
		s = strings.TrimLeft(s[closeIdx+1:], ", \t\r\n")
		var n affine
		switch {
		case name == "matrix" && len(v) == 6:
			n = affine{v[0], v[1], v[2], v[3], v[4], v[5]}
		case name == "translate" && len(v) >= 1:
			n = affine{1, 0, 0, 1, v[0], pick(v, 1, 0)}
		case name == "scale" && len(v) >= 1:
			n = affine{v[0], 0, 0, pick(v, 1, v[0]), 0, 0}
		case name == "rotate" && len(v) >= 1:
			sin, cos := math.Sincos(v[0] * math.Pi / 180)
			n = affine{cos, sin, -sin, cos, 0, 0}
			if len(v) == 3 {
				n = affine{1, 0, 0, 1, v[1], v[2]}.mul(n).mul(affine{1, 0, 0, 1, -v[1], -v[2]})
			}
		default:
			continue
		}
		t = t.mul(n)
	}
	return t
}

func pick(v []float64, i int, def float64) float64 {
	if i < len(v) {
		return v[i]
	}
	return def
}

// numbers extracts all numeric literals from s.
func numbers(s string) []float64 {
	var out []float64
	for i := 0; i < len(s); {
		if c := s[i]; c == '-' || c == '+' || c == '.' || (c >= '0' && c <= '9') {
			j := i + 1
			seenDot := c == '.'
			for j < len(s) {
				d := s[j]
				if d >= '0' && d <= '9' {
					j++
				} else if d == '.' && !seenDot {
					seenDot = true
					j++
				} else if (d == 'e' || d == 'E') && j+1 < len(s) &&
					(s[j+1] == '-' || s[j+1] == '+' || (s[j+1] >= '0' && s[j+1] <= '9')) {
					j += 2
				} else {
					break
				}
			}
			if f, err := strconv.ParseFloat(s[i:j], 64); err == nil {
				out = append(out, f)
			}
			i = j
		} else {
			i++
		}
	}
	return out
}

// svgNode is a generic XML tree node.
type svgNode struct {
	Name     string
	Attr     map[string]string
	Children []*svgNode
}

func parseXML(r io.Reader) (*svgNode, error) {
	dec := xml.NewDecoder(r)
	dec.Strict = false
	dec.Entity = xml.HTMLEntity
	var stack []*svgNode
	var root *svgNode
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			n := &svgNode{Name: t.Name.Local, Attr: map[string]string{}}
			for _, a := range t.Attr {
				n.Attr[a.Name.Local] = a.Value // "href" for both href and xlink:href
			}
			if len(stack) > 0 {
				p := stack[len(stack)-1]
				p.Children = append(p.Children, n)
			} else {
				root = n
			}
			stack = append(stack, n)
		case xml.EndElement:
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		}
	}
	if root == nil || root.Name != "svg" {
		return nil, fmt.Errorf("not an SVG document")
	}
	return root, nil
}

// SVGOptions tunes ImportSVG. The zero value is sensible.
type SVGOptions struct {
	// Flatness is the curve flattening tolerance in mm (default 0.05).
	Flatness float64
	// StitchGap, if > 0, joins open paths whose ends are within this many mm
	// and roughly collinear, to recover outlines drawn as dashed lines.
	// Silhouette Studio exports cut lines this way. Use -1 to disable;
	// 0 picks automatic detection (see StitchAuto).
	StitchGap float64
}

// ImportSVG reads an SVG into a Design in millimetres. Stroked paths take
// their stroke color; unstroked filled paths take their fill color; paths with
// neither are ignored (clip regions). Embedded images are ignored.
func ImportSVG(r io.Reader, opt SVGOptions) (*Design, error) {
	root, err := parseXML(r)
	if err != nil {
		return nil, err
	}
	if opt.Flatness <= 0 {
		opt.Flatness = 0.05
	}

	// Collect id -> path nodes from anywhere (Studio puts them in <defs>).
	defs := map[string]*svgNode{}
	var collect func(*svgNode)
	collect = func(n *svgNode) {
		if id := n.Attr["id"]; id != "" {
			defs[id] = n
		}
		for _, c := range n.Children {
			collect(c)
		}
	}
	collect(root)

	scale := svgUnitScale(root)
	d := &Design{}
	var walk func(n *svgNode, t affine, depth int)
	walk = func(n *svgNode, t affine, depth int) {
		if depth > 32 {
			return
		}
		switch n.Name {
		case "defs", "clipPath", "mask", "symbol", "metadata", "title", "desc":
			return
		}
		if tr := n.Attr["transform"]; tr != "" {
			t = t.mul(parseTransform(tr))
		}
		switch n.Name {
		case "image":
			addImage(d, n, t)
			return
		case "path", "rect", "circle", "ellipse", "line", "polyline", "polygon":
			addShape(d, n, t, opt.Flatness)
		case "use":
			ref := strings.TrimPrefix(n.Attr["href"], "#")
			if tgt := defs[ref]; tgt != nil {
				// The referenced node's own transform is applied by walk.
				walk(tgt, t, depth+1)
			}
			return
		}
		for _, c := range n.Children {
			walk(c, t, depth+1)
		}
	}
	rootT := affine{scale.x, 0, 0, scale.y, -scale.ox * scale.x, -scale.oy * scale.y}
	for _, c := range root.Children {
		walk(c, rootT, 0)
	}

	switch {
	case opt.StitchGap > 0:
		d.Paths = Stitch(d.Paths, opt.StitchGap)
	case opt.StitchGap == 0:
		d.Paths = StitchAuto(d.Paths)
	}
	for i := range d.Paths {
		d.Paths[i].ID = i
	}
	d.Analyze()
	return d, nil
}

type unitScale struct{ x, y, ox, oy float64 }

// svgUnitScale maps viewBox user units to millimetres.
func svgUnitScale(root *svgNode) unitScale {
	s := unitScale{1, 1, 0, 0}
	w, wOK := lengthMM(root.Attr["width"])
	h, hOK := lengthMM(root.Attr["height"])
	vb := numbers(root.Attr["viewBox"])
	if len(vb) == 4 && vb[2] > 0 && vb[3] > 0 {
		s.ox, s.oy = vb[0], vb[1]
		if wOK {
			s.x = w / vb[2]
		} else {
			s.x = 25.4 / 96
		}
		if hOK {
			s.y = h / vb[3]
		} else {
			s.y = s.x
		}
		return s
	}
	// No viewBox: user units are px (96 dpi) unless width/height carry units.
	s.x, s.y = 25.4/96, 25.4/96
	return s
}

func lengthMM(v string) (float64, bool) {
	v = strings.TrimSpace(v)
	if v == "" || strings.HasSuffix(v, "%") {
		return 0, false
	}
	n := numbers(v)
	if len(n) == 0 {
		return 0, false
	}
	unit := strings.TrimLeft(v, "+-.0123456789eE")
	switch strings.TrimSpace(unit) {
	case "mm":
		return n[0], true
	case "cm":
		return n[0] * 10, true
	case "in":
		return n[0] * 25.4, true
	case "pt":
		return n[0] * 25.4 / 72, true
	case "pc":
		return n[0] * 25.4 / 6, true
	case "", "px":
		return n[0] * 25.4 / 96, true
	}
	return 0, false
}

func addShape(d *Design, n *svgNode, t affine, flat float64) {
	col, ok := shapeColor(n)
	if !ok {
		return
	}
	var subs []subpath
	switch n.Name {
	case "path":
		subs = parsePathData(n.Attr["d"], flat/maxScale(t))
	case "rect":
		x, y, w, h := attrF(n, "x"), attrF(n, "y"), attrF(n, "width"), attrF(n, "height")
		subs = []subpath{{pts: []Point{{x, y}, {x + w, y}, {x + w, y + h}, {x, y + h}}, closed: true}}
	case "circle", "ellipse":
		rx, ry := attrF(n, "rx"), attrF(n, "ry")
		if n.Name == "circle" {
			rx = attrF(n, "r")
			ry = rx
		}
		cx, cy := attrF(n, "cx"), attrF(n, "cy")
		steps := int(math.Max(24, math.Ceil(math.Pi/math.Acos(1-math.Min(0.5, flat/maxScale(t)/math.Max(math.Max(rx, ry), 1e-9))))))
		pts := make([]Point, steps)
		for i := range pts {
			a := 2 * math.Pi * float64(i) / float64(steps)
			pts[i] = Point{cx + rx*math.Cos(a), cy + ry*math.Sin(a)}
		}
		subs = []subpath{{pts: pts, closed: true}}
	case "line":
		subs = []subpath{{pts: []Point{{attrF(n, "x1"), attrF(n, "y1")}, {attrF(n, "x2"), attrF(n, "y2")}}}}
	case "polyline", "polygon":
		v := numbers(n.Attr["points"])
		var pts []Point
		for i := 0; i+1 < len(v); i += 2 {
			pts = append(pts, Point{v[i], v[i+1]})
		}
		subs = []subpath{{pts: pts, closed: n.Name == "polygon"}}
	}
	for _, sp := range subs {
		if len(sp.pts) < 2 {
			continue
		}
		p := Path{Closed: sp.closed, Color: col, Layer: "svg", Points: make([]Point, len(sp.pts))}
		for i, pt := range sp.pts {
			p.Points[i] = t.apply(pt)
		}
		d.Paths = append(d.Paths, p)
	}
}

func maxScale(t affine) float64 {
	s := math.Max(math.Hypot(t.a, t.b), math.Hypot(t.c, t.d))
	if s <= 0 {
		return 1
	}
	return s
}

func attrF(n *svgNode, k string) float64 {
	if v := numbers(n.Attr[k]); len(v) > 0 {
		return v[0]
	}
	return 0
}

// shapeColor chooses the cut color for a shape: stroke, else fill, else skip.
func shapeColor(n *svgNode) (Color, bool) {
	style := map[string]string{}
	for _, kv := range strings.Split(n.Attr["style"], ";") {
		if k, v, ok := strings.Cut(kv, ":"); ok {
			style[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
	}
	get := func(k string) string {
		if v, ok := style[k]; ok {
			return v
		}
		return n.Attr[k]
	}
	if c, ok := parseColor(get("stroke")); ok {
		return c, true
	}
	fill := get("fill")
	if fill == "" && n.Name != "line" && n.Name != "polyline" {
		return Color{}, true // SVG default fill is black
	}
	return parseColor(fill)
}

func parseColor(s string) (Color, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	switch {
	case s == "" || s == "none" || s == "transparent" || strings.HasPrefix(s, "url("):
		return Color{}, false
	case s[0] == '#' && len(s) == 7:
		v, err := strconv.ParseUint(s[1:], 16, 32)
		if err != nil {
			return Color{}, false
		}
		return Color{uint8(v >> 16), uint8(v >> 8), uint8(v)}, true
	case s[0] == '#' && len(s) == 4:
		v, err := strconv.ParseUint(s[1:], 16, 16)
		if err != nil {
			return Color{}, false
		}
		return Color{uint8(v>>8&15) * 17, uint8(v>>4&15) * 17, uint8(v&15) * 17}, true
	case strings.HasPrefix(s, "rgb("):
		v := numbers(s)
		if len(v) >= 3 {
			return Color{uint8(v[0]), uint8(v[1]), uint8(v[2])}, true
		}
		return Color{}, false
	}
	named := map[string]Color{
		"black": {0, 0, 0}, "white": {255, 255, 255}, "red": {255, 0, 0},
		"green": {0, 128, 0}, "blue": {0, 0, 255}, "yellow": {255, 255, 0},
		"gray": {128, 128, 128}, "grey": {128, 128, 128}, "orange": {255, 165, 0},
		"purple": {128, 0, 128}, "cyan": {0, 255, 255}, "magenta": {255, 0, 255},
	}
	c, ok := named[s]
	return c, ok
}

// addImage records an embedded raster (data: URI) with its placement in mm.
// Studio puts the source picture of a design here; it is used only to
// suggest piece colors, never cut.
func addImage(d *Design, n *svgNode, t affine) {
	href := n.Attr["href"]
	_, b64, ok := strings.Cut(href, ";base64,")
	if !strings.HasPrefix(href, "data:image/") || !ok {
		return
	}
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return
	}
	b := img.Bounds()
	w, h := attrF(n, "width"), attrF(n, "height")
	if w <= 0 || h <= 0 {
		w, h = float64(b.Dx()), float64(b.Dy())
	}
	local := affine{w / float64(b.Dx()), 0, 0, h / float64(b.Dy()), attrF(n, "x"), attrF(n, "y")}
	d.Images = append(d.Images, RefImage{Img: img, t: t.mul(local)})
}
