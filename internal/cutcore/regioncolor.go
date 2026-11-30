package cutcore

import (
	"image"
	"math"
	"sort"
)

// RefImage is a reference picture placed in design space. It is never cut; it
// only lets the app suggest a material color for each outline.
type RefImage struct {
	Img image.Image
	t   affine // image pixels -> mm
}

// NewRefImage places img so its pixel (0,0) is at origin and one pixel is
// mmPerPx wide.
func NewRefImage(img image.Image, origin Point, mmPerPx float64) RefImage {
	return RefImage{Img: img, t: affine{mmPerPx, 0, 0, mmPerPx, origin.X, origin.Y}}
}

// At returns the picture's color at design point p, if p lies on the picture.
func (r RefImage) At(p Point) (Color, bool) {
	det := r.t.a*r.t.d - r.t.b*r.t.c
	if det == 0 {
		return Color{}, false
	}
	dx, dy := p.X-r.t.e, p.Y-r.t.f
	x := (r.t.d*dx - r.t.c*dy) / det
	y := (-r.t.b*dx + r.t.a*dy) / det
	b := r.Img.Bounds()
	ix, iy := b.Min.X+int(math.Floor(x)), b.Min.Y+int(math.Floor(y))
	if ix < b.Min.X || iy < b.Min.Y || ix >= b.Max.X || iy >= b.Max.Y {
		return Color{}, false
	}
	cr, cg, cb, _ := r.Img.At(ix, iy).RGBA()
	return Color{uint8(cr >> 8), uint8(cg >> 8), uint8(cb >> 8)}, true
}

// RegionColor suggests a color for closed path i from the reference picture:
// the per-channel median of picture samples inside the outline, excluding
// holes (child outlines) and a band along the edge where the picture is
// blurred or mixed with the neighbour. ok is false when the outline does not
// overlap the picture (enough). Analyze must have been run.
func (d *Design) RegionColor(i int) (c Color, ok bool) {
	p := &d.Paths[i]
	if !p.Closed || len(p.Points) < 3 || len(d.Images) == 0 {
		return Color{}, false
	}
	var holes [][]Point
	for j := range d.Paths {
		if q := &d.Paths[j]; q.Parent == p.ID && q.Closed && j != i {
			holes = append(holes, q.Points)
		}
	}
	lo, hi := pathBounds(p.Points)
	step := math.Max(0.4, math.Sqrt(area(p.Points)/900))
	inset := math.Min(1.0, step*2)
	var rs, gs, bs []int
	collect := func(minEdge float64) {
		rs, gs, bs = rs[:0], gs[:0], bs[:0]
		for y := lo.Y + step/2; y < hi.Y; y += step {
			for x := lo.X + step/2; x < hi.X; x += step {
				pt := Point{x, y}
				if !contains(p.Points, pt) || edgeDist(p.Points, pt) < minEdge {
					continue
				}
				skip := false
				for _, h := range holes {
					if contains(h, pt) {
						skip = true
						break
					}
				}
				if skip {
					continue
				}
				for _, img := range d.Images {
					if col, hit := img.At(pt); hit {
						rs, gs, bs = append(rs, int(col.R)), append(gs, int(col.G)), append(bs, int(col.B))
						break
					}
				}
			}
		}
	}
	collect(inset)
	if len(rs) < 8 {
		collect(0) // thin piece: no room for an inset band
	}
	if len(rs) < 8 {
		return Color{}, false
	}
	med := func(v []int) uint8 { sort.Ints(v); return uint8(v[len(v)/2]) }
	return Color{med(rs), med(gs), med(bs)}, true
}

func pathBounds(pts []Point) (lo, hi Point) {
	lo, hi = Point{math.Inf(1), math.Inf(1)}, Point{math.Inf(-1), math.Inf(-1)}
	for _, p := range pts {
		lo.X, lo.Y = math.Min(lo.X, p.X), math.Min(lo.Y, p.Y)
		hi.X, hi.Y = math.Max(hi.X, p.X), math.Max(hi.Y, p.Y)
	}
	return
}

// edgeDist is the distance from pt to the polygon's boundary.
func edgeDist(poly []Point, pt Point) float64 {
	best := math.Inf(1)
	for i, j := 0, len(poly)-1; i < len(poly); j, i = i, i+1 {
		a, b := poly[j], poly[i]
		vx, vy := b.X-a.X, b.Y-a.Y
		l2 := vx*vx + vy*vy
		t := 0.0
		if l2 > 0 {
			t = math.Max(0, math.Min(1, ((pt.X-a.X)*vx+(pt.Y-a.Y)*vy)/l2))
		}
		best = math.Min(best, math.Hypot(pt.X-a.X-t*vx, pt.Y-a.Y-t*vy))
	}
	return best
}

// ColorFromImage recolors every closed outline whose region overlaps the
// reference picture and returns how many were recolored. Outlines the picture
// does not cover keep their color.
func (d *Design) ColorFromImage() int {
	n := 0
	for i := range d.Paths {
		if c, ok := d.RegionColor(i); ok {
			d.Paths[i].Color = c
			n++
		}
	}
	return n
}
