// Package cutcore is the GUI-free core of KrankyBear Cut: a normalized
// path model, grouping, cut sequencing and DXF/SVG export. Importers
// (SVG, DXF, raster tracing) produce a Design; everything else consumes it.
package cutcore

import (
	"fmt"
	"math"
)

// Point is a position in millimetres, Y increasing downward (SVG convention).
type Point struct{ X, Y float64 }

// Color is an sRGB color.
type Color struct{ R, G, B uint8 }

// Path is one cuttable polyline. Curves are flattened by importers, because
// Silhouette Studio's DXF import only understands simple entities anyway.
type Path struct {
	ID     int
	Points []Point
	Closed bool
	Color  Color
	Layer  string
	// Material is the user-assigned material name (e.g. "red cardstock").
	// Paths with the same material are cut in one pass. Empty means: group by Color.
	Material string
	// OrigColor is the imported color, remembered while a material is assigned
	// so Unassign can restore it.
	OrigColor Color

	// Filled by Analyze.
	Depth  int // number of closed paths that contain this one
	Parent int // ID of the innermost containing path, or -1
}

// Design is the normalized model every importer produces.
type Design struct {
	Paths  []Path
	Images []RefImage // reference pictures (color hints only), may be empty
}

// Bounds returns the bounding box of all path points. A nil or empty design
// gives an inverted (infinite) box, which callers treat as "nothing to show".
func (d *Design) Bounds() (min, max Point) {
	min = Point{math.Inf(1), math.Inf(1)}
	max = Point{math.Inf(-1), math.Inf(-1)}
	if d == nil {
		return
	}
	for _, p := range d.Paths {
		for _, pt := range p.Points {
			min.X, min.Y = math.Min(min.X, pt.X), math.Min(min.Y, pt.Y)
			max.X, max.Y = math.Max(max.X, pt.X), math.Max(max.Y, pt.Y)
		}
	}
	return
}

// GroupKey identifies the cutting pass a path belongs to: its assigned
// material, or else its color.
func (p *Path) GroupKey() string {
	if p.Material != "" {
		return "m:" + p.Material
	}
	return fmt.Sprintf("c:%02x%02x%02x", p.Color.R, p.Color.G, p.Color.B)
}

// Length is the path length in mm, including the closing segment if Closed.
func (p *Path) Length() float64 {
	var l float64
	for i := 1; i < len(p.Points); i++ {
		l += dist(p.Points[i-1], p.Points[i])
	}
	if p.Closed && len(p.Points) > 2 {
		l += dist(p.Points[len(p.Points)-1], p.Points[0])
	}
	return l
}

func dist(a, b Point) float64 { return math.Hypot(a.X-b.X, a.Y-b.Y) }

// contains reports whether pt lies inside closed polygon poly (even-odd rule).
func contains(poly []Point, pt Point) bool {
	in := false
	for i, j := 0, len(poly)-1; i < len(poly); j, i = i, i+1 {
		a, b := poly[i], poly[j]
		if (a.Y > pt.Y) != (b.Y > pt.Y) &&
			pt.X < (b.X-a.X)*(pt.Y-a.Y)/(b.Y-a.Y)+a.X {
			in = !in
		}
	}
	return in
}

// area is the absolute polygon area, used to pick the innermost container.
func area(poly []Point) float64 {
	var s float64
	for i, j := 0, len(poly)-1; i < len(poly); j, i = i, i+1 {
		s += poly[j].X*poly[i].Y - poly[i].X*poly[j].Y
	}
	return math.Abs(s) / 2
}

// Analyze fills Depth and Parent for every path. A path is "inside" another
// when its first point lies within a different closed path.
func (d *Design) Analyze() {
	for i := range d.Paths {
		p := &d.Paths[i]
		p.Depth, p.Parent = 0, -1
		if len(p.Points) == 0 {
			continue
		}
		best := math.Inf(1)
		for j := range d.Paths {
			q := &d.Paths[j]
			if i == j || !q.Closed || len(q.Points) < 3 {
				continue
			}
			if contains(q.Points, p.Points[0]) {
				p.Depth++
				if a := area(q.Points); a < best {
					best, p.Parent = a, q.ID
				}
			}
		}
	}
}
