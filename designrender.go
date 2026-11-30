package main

// Pure rendering and hit-testing for the design canvas. No Fyne types here, so
// it is unit-testable without a window; designview.go wraps it in a widget.

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"sort"

	"golang.org/x/image/vector"

	"cut/internal/cutcore"
)

// viewXform maps design millimetres to canvas coordinates: x = scale*X + ox.
type viewXform struct{ scale, ox, oy float64 }

func (v viewXform) toScreen(p cutcore.Point) (x, y float64) {
	return v.scale*p.X + v.ox, v.scale*p.Y + v.oy
}

func (v viewXform) toDesign(x, y float64) cutcore.Point {
	return cutcore.Point{X: (x - v.ox) / v.scale, Y: (y - v.oy) / v.scale}
}

// fitView returns the transform that centres the design's bounds in a w×h
// canvas with a margin, at the largest scale that fits.
func fitView(d *cutcore.Design, w, h, margin float64) viewXform {
	lo, hi := d.Bounds()
	if math.IsInf(lo.X, 0) || hi.X <= lo.X && hi.Y <= lo.Y {
		return viewXform{scale: 1, ox: w / 2, oy: h / 2}
	}
	dw, dh := math.Max(hi.X-lo.X, 1e-6), math.Max(hi.Y-lo.Y, 1e-6)
	s := math.Min((w-2*margin)/dw, (h-2*margin)/dh)
	if s <= 0 {
		s = 1
	}
	return viewXform{
		scale: s,
		ox:    (w-s*(lo.X+hi.X))/2 + 0,
		oy:    (h-s*(lo.Y+hi.Y))/2 + 0,
	}
}

// luminance is the perceived brightness of c in 0..255.
func luminance(c color.Color) float64 {
	r, g, b, _ := c.RGBA()
	return (0.299*float64(r) + 0.587*float64(g) + 0.114*float64(b)) / 257
}

// contrastWith returns a light or dark line color that stands out against c.
func contrastWith(c color.Color) color.NRGBA {
	if luminance(c) < 128 {
		return color.NRGBA{235, 235, 235, 255}
	}
	return color.NRGBA{35, 35, 35, 255}
}

// unassignedFillFor tints toward the opposite of the background so pieces that
// have no material yet stay visible in both light and dark themes.
func unassignedFillFor(bg color.Color) color.NRGBA {
	if luminance(bg) < 128 {
		return color.NRGBA{255, 255, 255, 45}
	}
	return color.NRGBA{0, 0, 0, 45}
}

// renderDesign draws the design: closed outlines filled with their material
// color (grey while unassigned), biggest first so nested pieces show on top,
// then every outline as a thin line. Paths in highlight are drawn in red, heavier,
// with a red wash over closed pieces so even tiny dashes can be found.
func renderDesign(d *cutcore.Design, w, h int, v viewXform, bg color.Color, highlight map[int]bool) image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), image.NewUniform(bg), image.Point{}, draw.Src)
	if d == nil {
		return img
	}

	order := make([]int, 0, len(d.Paths))
	for i := range d.Paths {
		if d.Paths[i].Closed && len(d.Paths[i].Points) >= 3 {
			order = append(order, i)
		}
	}
	areas := make(map[int]float64, len(order))
	for _, i := range order {
		areas[i] = polyArea(d.Paths[i].Points)
	}
	sort.SliceStable(order, func(a, b int) bool { return areas[order[a]] > areas[order[b]] })

	for _, i := range order {
		p := &d.Paths[i]
		fill := color.Color(unassignedFillFor(bg))
		if p.Material != "" {
			fill = color.NRGBA{p.Color.R, p.Color.G, p.Color.B, 235}
		}
		fillPath(img, p.Points, v, fill)
		if highlight[i] {
			fillPath(img, p.Points, v, color.NRGBA{230, 30, 30, 110})
		}
	}

	for i := range d.Paths {
		p := &d.Paths[i]
		hl := highlight[i]
		if !p.Closed {
			// Open lines (fold/score) may cross any piece, so draw them with a
			// casing: a wide stroke in one tone, a thin core in the other.
			outer, core := contrastWith(bg), color.NRGBA{}
			core = contrastWith(outer)
			if p.Material != "" {
				core = color.NRGBA{p.Color.R, p.Color.G, p.Color.B, 255}
				outer = contrastWith(core)
			}
			if hl {
				core = color.NRGBA{230, 30, 30, 255}
			}
			for k := 1; k < len(p.Points); k++ {
				x0, y0 := v.toScreen(p.Points[k-1])
				x1, y1 := v.toScreen(p.Points[k])
				if hl {
					line(img, x0-2, y0-2, x1-2, y1-2, color.NRGBA{255, 255, 255, 255}, 6)
					line(img, x0-1, y0-1, x1-1, y1-1, color.NRGBA{230, 30, 30, 255}, 4)
					continue
				}
				line(img, x0-1, y0-1, x1-1, y1-1, outer, 3)
				line(img, x0, y0, x1, y1, core, 1)
			}
			continue
		}
		stroke := contrastWith(bg)
		if p.Material != "" {
			stroke = contrastWith(color.NRGBA{p.Color.R, p.Color.G, p.Color.B, 255})
		}
		thick := 1
		if hl {
			stroke, thick = color.NRGBA{230, 30, 30, 255}, 2
		}
		for k := 1; k < len(p.Points); k++ {
			x0, y0 := v.toScreen(p.Points[k-1])
			x1, y1 := v.toScreen(p.Points[k])
			line(img, x0, y0, x1, y1, stroke, thick)
		}
		if len(p.Points) > 2 {
			x0, y0 := v.toScreen(p.Points[len(p.Points)-1])
			x1, y1 := v.toScreen(p.Points[0])
			line(img, x0, y0, x1, y1, stroke, thick)
		}
	}
	return img
}

// line draws a clipped line by stepping one pixel at a time.
func line(img *image.NRGBA, x0, y0, x1, y1 float64, c color.NRGBA, thick int) {
	b := img.Bounds()
	if (x0 < -1e6 || x0 > 1e6 || y0 < -1e6 || y0 > 1e6) || (x1 < -1e6 || x1 > 1e6 || y1 < -1e6 || y1 > 1e6) {
		return
	}
	n := int(math.Ceil(math.Max(math.Abs(x1-x0), math.Abs(y1-y0))))
	if n < 1 {
		n = 1
	}
	if n > 20000 {
		return // far off-screen segment from a huge zoom; skip
	}
	for k := 0; k <= n; k++ {
		t := float64(k) / float64(n)
		px, py := int(math.Round(x0+(x1-x0)*t)), int(math.Round(y0+(y1-y0)*t))
		for dx := 0; dx < thick; dx++ {
			for dy := 0; dy < thick; dy++ {
				if q := image.Pt(px+dx, py+dy); q.In(b) {
					img.SetNRGBA(q.X, q.Y, c)
				}
			}
		}
	}
}

func polyArea(pts []cutcore.Point) float64 {
	var s float64
	for i, j := 0, len(pts)-1; i < len(pts); j, i = i, i+1 {
		s += pts[j].X*pts[i].Y - pts[i].X*pts[j].Y
	}
	return math.Abs(s) / 2
}

// hitTest returns the path under a canvas point: an open line (fold/score)
// within tolPx pixels first, otherwise the smallest closed outline containing
// the point. It returns -1 when nothing is hit.
func hitTest(d *cutcore.Design, v viewXform, x, y, tolPx float64) int {
	if d == nil {
		return -1
	}
	pt := v.toDesign(x, y)
	if id := d.NearestOpen(pt, tolPx/v.scale); id >= 0 {
		return id
	}
	return d.PieceAt(pt)
}

// fillPath fills a closed polygon. The coverage buffer is sized to the
// polygon's own on-screen box (clipped to the image), not the whole canvas:
// allocating a full-window buffer per piece made redraws take most of a second.
func fillPath(img *image.NRGBA, pts []cutcore.Point, v viewXform, c color.Color) {
	if len(pts) < 3 {
		return
	}
	minX, minY := math.Inf(1), math.Inf(1)
	maxX, maxY := math.Inf(-1), math.Inf(-1)
	sx := make([]float64, len(pts))
	sy := make([]float64, len(pts))
	for i, pt := range pts {
		sx[i], sy[i] = v.toScreen(pt)
		minX, maxX = math.Min(minX, sx[i]), math.Max(maxX, sx[i])
		minY, maxY = math.Min(minY, sy[i]), math.Max(maxY, sy[i])
	}
	box := image.Rect(int(math.Floor(minX))-1, int(math.Floor(minY))-1, int(math.Ceil(maxX))+1, int(math.Ceil(maxY))+1).
		Intersect(img.Bounds())
	if box.Empty() {
		return
	}
	r := vector.NewRasterizer(box.Dx(), box.Dy())
	for i := range pts {
		x, y := float32(sx[i]-float64(box.Min.X)), float32(sy[i]-float64(box.Min.Y))
		if i == 0 {
			r.MoveTo(x, y)
		} else {
			r.LineTo(x, y)
		}
	}
	r.ClosePath()
	r.Draw(img, box, image.NewUniform(c), image.Point{})
}
