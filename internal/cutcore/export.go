package cutcore

import (
	"fmt"
	"io"
	"strings"
)

// WriteDXF writes ordered paths as a minimal ASCII DXF using only LWPOLYLINE
// entities, which Silhouette Studio (Basic Edition included) imports as cut
// lines. Units are mm. Y is flipped because DXF is Y-up while Design is Y-down.
// Each color becomes its own layer, so Studio can cut by layer or line color.
func WriteDXF(w io.Writer, order []Path) error { return WriteDXFPage(w, order, 0) }

// WriteDXFPage is WriteDXF for a page pageH mm tall: Y is flipped against the
// page height, so a layout built top-left on a mat lands in the positive
// quadrant, like the mat. With pageH <= 0 it just negates Y.
func WriteDXFPage(w io.Writer, order []Path, pageH float64) error {
	var b strings.Builder
	g := func(code int, val any) { fmt.Fprintf(&b, "%d\n%v\n", code, val) }

	g(0, "SECTION")
	g(2, "HEADER")
	g(9, "$INSUNITS")
	g(70, 4) // millimetres
	g(0, "ENDSEC")
	g(0, "SECTION")
	g(2, "ENTITIES")
	for _, p := range order {
		if len(p.Points) < 2 {
			continue
		}
		g(0, "LWPOLYLINE")
		g(8, layerName(p))
		g(62, aciFor(p.Color))
		g(90, len(p.Points))
		if p.Closed {
			g(70, 1)
		} else {
			g(70, 0)
		}
		for _, pt := range p.Points {
			g(10, fmt.Sprintf("%.4f", pt.X))
			g(20, fmt.Sprintf("%.4f", pageH-pt.Y))
		}
	}
	g(0, "ENDSEC")
	g(0, "EOF")
	_, err := io.WriteString(w, b.String())
	return err
}

// WriteSVG writes ordered paths as SVG (mm user units), one <path> per cut in
// cutting order, stroked in its own color, for Designer Edition and above.
func WriteSVG(w io.Writer, order []Path) error { return WriteSVGPage(w, order, 0, 0) }

// WriteSVGPage is WriteSVG for a page of pageW x pageH mm: the SVG is exactly
// the page (viewBox from the origin), so pieces keep their mat positions. With
// no page size it fits the artwork's bounds.
func WriteSVGPage(w io.Writer, order []Path, pageW, pageH float64) error {
	d := &Design{Paths: order}
	min, max := d.Bounds()
	if len(order) == 0 {
		min, max = Point{}, Point{}
	}
	if pageW > 0 && pageH > 0 {
		min, max = Point{}, Point{pageW, pageH}
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%.3fmm" height="%.3fmm" viewBox="%.3f %.3f %.3f %.3f">`+"\n",
		max.X-min.X, max.Y-min.Y, min.X, min.Y, max.X-min.X, max.Y-min.Y)
	for i, p := range order {
		if len(p.Points) < 2 {
			continue
		}
		var s strings.Builder
		for j, pt := range p.Points {
			c := 'L'
			if j == 0 {
				c = 'M'
			}
			fmt.Fprintf(&s, "%c%.3f %.3f", c, pt.X, pt.Y)
		}
		if p.Closed {
			s.WriteString("Z")
		}
		fmt.Fprintf(&b, `<path id="cut%d" d="%s" fill="none" stroke="#%02x%02x%02x" stroke-width="0.1"/>`+"\n",
			i+1, s.String(), p.Color.R, p.Color.G, p.Color.B)
	}
	b.WriteString("</svg>\n")
	_, err := io.WriteString(w, b.String())
	return err
}

// WriteCutList writes a CSV cut list: order, color, layer, closed, depth, points, length.
func WriteCutList(w io.Writer, order []Path) error {
	var b strings.Builder
	b.WriteString("order,color,layer,closed,depth,points,length_mm\n")
	for i, p := range order {
		fmt.Fprintf(&b, "%d,#%02x%02x%02x,%s,%t,%d,%d,%.2f\n",
			i+1, p.Color.R, p.Color.G, p.Color.B, p.Layer, p.Closed, p.Depth, len(p.Points), p.Length())
	}
	_, err := io.WriteString(w, b.String())
	return err
}

func layerName(p Path) string {
	return fmt.Sprintf("C%02X%02X%02X", p.Color.R, p.Color.G, p.Color.B)
}

// aciFor maps a color to the nearest of a few AutoCAD Color Index values so
// DXF viewers show distinct colors; the layer name carries the exact color.
func aciFor(c Color) int {
	table := []struct {
		aci int
		c   Color
	}{
		{1, Color{255, 0, 0}}, {2, Color{255, 255, 0}}, {3, Color{0, 255, 0}},
		{4, Color{0, 255, 255}}, {5, Color{0, 0, 255}}, {6, Color{255, 0, 255}},
		{7, Color{255, 255, 255}}, {8, Color{128, 128, 128}}, {0, Color{0, 0, 0}},
	}
	best, bd := 7, 1<<30
	for _, t := range table {
		dr, dg, db := int(c.R)-int(t.c.R), int(c.G)-int(t.c.G), int(c.B)-int(t.c.B)
		if d := dr*dr + dg*dg + db*db; d < bd {
			best, bd = t.aci, d
		}
	}
	if best == 0 {
		return 7 // ACI 0 means BYBLOCK; use 7 (white/black) for black
	}
	return best
}
