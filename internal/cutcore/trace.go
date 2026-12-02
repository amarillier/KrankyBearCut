package cutcore

// Raster-to-outline: pick a region of a picture by clicking a color, then
// trace its boundary into closed cut paths (one outer outline plus a path for
// each hole). This is how a picture with colors but no outlines (public
// domain art, AI images) becomes cuttable shapes.

import (
	"image"
	"image/color"
	"math"
	"sort"
)

// Mask is a per-pixel yes/no over an image's bounds.
type Mask struct {
	Rect image.Rectangle
	Bits []bool
}

func newMask(r image.Rectangle) *Mask { return &Mask{Rect: r, Bits: make([]bool, r.Dx()*r.Dy())} }

func (m *Mask) idx(x, y int) int { return (y-m.Rect.Min.Y)*m.Rect.Dx() + (x - m.Rect.Min.X) }

// At reports whether pixel (x,y) is in the mask (false outside the bounds).
func (m *Mask) At(x, y int) bool {
	if !(image.Point{X: x, Y: y}).In(m.Rect) {
		return false
	}
	return m.Bits[m.idx(x, y)]
}

func (m *Mask) set(x, y int) { m.Bits[m.idx(x, y)] = true }

// Count is the number of pixels in the mask.
func (m *Mask) Count() int {
	n := 0
	for _, b := range m.Bits {
		if b {
			n++
		}
	}
	return n
}

// Or adds the pixels of o (same bounds) to m.
func (m *Mask) Or(o *Mask) {
	for i, b := range o.Bits {
		if b {
			m.Bits[i] = true
		}
	}
}

// Subtract removes the pixels of o (same bounds) from m.
func (m *Mask) Subtract(o *Mask) {
	for i, b := range o.Bits {
		if b {
			m.Bits[i] = false
		}
	}
}

// PickOptions control a click-to-select.
type PickOptions struct {
	// Tolerance is the color distance (0-255 scale, perceptual-ish) a pixel
	// may differ from the clicked color and still be selected.
	Tolerance float64
	// Global selects every matching pixel in the picture instead of only the
	// ones connected to the click ("all the red stars" vs "this one star").
	Global bool
}

// pixelRGB returns 0-255 channels, compositing transparent pixels onto white.
func pixelRGB(img image.Image, x, y int) (r, g, b float64) {
	if n, ok := img.(*image.NRGBA); ok {
		o := n.PixOffset(x, y)
		a := float64(n.Pix[o+3]) / 255
		return float64(n.Pix[o])*a + 255*(1-a), float64(n.Pix[o+1])*a + 255*(1-a), float64(n.Pix[o+2])*a + 255*(1-a)
	}
	cr, cg, cb, ca := img.At(x, y).RGBA()
	a := float64(ca) / 65535
	// premultiplied RGBA: over white background is c + (1-a)
	r = (float64(cr)/65535 + (1 - a)) * 255
	g = (float64(cg)/65535 + (1 - a)) * 255
	b = (float64(cb)/65535 + (1 - a)) * 255
	return
}

// colorDist is a weighted RGB distance ("redmean"), closer to how the eye
// sees differences than plain Euclidean RGB, on a roughly 0-765 scale.
func colorDist(r1, g1, b1, r2, g2, b2 float64) float64 {
	rm := (r1 + r2) / 2
	dr, dg, db := r1-r2, g1-g2, b1-b2
	return math.Sqrt((2+rm/256)*dr*dr + 4*dg*dg + (2+(255-rm)/256)*db*db)
}

// Pick selects the region around pixel (sx,sy): pixels within Tolerance of the
// clicked color, connected to the click unless Global is set.
func Pick(img image.Image, sx, sy int, opt PickOptions) *Mask {
	b := img.Bounds()
	m := newMask(b)
	if !(image.Point{X: sx, Y: sy}).In(b) {
		return m
	}
	sr, sg, sb := pixelRGB(img, sx, sy)
	tol := opt.Tolerance
	if tol <= 0 {
		tol = 40
	}
	match := func(x, y int) bool {
		r, g, bl := pixelRGB(img, x, y)
		return colorDist(sr, sg, sb, r, g, bl) <= tol
	}
	if opt.Global {
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				if match(x, y) {
					m.set(x, y)
				}
			}
		}
		return m
	}
	// Flood fill comparing every pixel to the *clicked* color (not to its
	// neighbour), so a smooth gradient cannot creep from one color into the next.
	stack := []image.Point{{X: sx, Y: sy}}
	m.set(sx, sy)
	for len(stack) > 0 {
		p := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for _, d := range [4]image.Point{{X: 1}, {X: -1}, {Y: 1}, {Y: -1}} {
			q := p.Add(d)
			if q.In(b) && !m.Bits[m.idx(q.X, q.Y)] && match(q.X, q.Y) {
				m.set(q.X, q.Y)
				stack = append(stack, q)
			}
		}
	}
	return m
}

// MeanColor is the average color of the masked pixels, for naming and for
// preview fill.
func MeanColor(img image.Image, m *Mask) Color {
	var rs, gs, bs float64
	n := 0
	for y := m.Rect.Min.Y; y < m.Rect.Max.Y; y++ {
		for x := m.Rect.Min.X; x < m.Rect.Max.X; x++ {
			if m.Bits[m.idx(x, y)] {
				r, g, b := pixelRGB(img, x, y)
				rs, gs, bs, n = rs+r, gs+g, bs+b, n+1
			}
		}
	}
	if n == 0 {
		return Color{}
	}
	return Color{uint8(rs / float64(n)), uint8(gs / float64(n)), uint8(bs / float64(n))}
}

// TraceOptions control outline generation.
type TraceOptions struct {
	MMPerPx  float64 // picture scale, mm per pixel (default 1)
	Origin   Point   // design position of pixel (0,0)
	Simplify float64 // Douglas-Peucker tolerance in pixels (default 1.2)
	Smooth   int     // Chaikin passes to round the staircase (default 2)
	MinArea  float64 // drop outlines and holes smaller than this many px (default 12)
	// FillHoles drops the holes so each piece is cut whole, for layered paper
	// where the next color sits on top (the cat body stays solid under its cheeks).
	FillHoles bool
}

type vert struct{ x, y int }
type edge struct{ a, b vert }

// Trace turns a mask into closed paths: each connected piece's outer outline
// and one path per hole. Pixel-edge boundaries are chained into loops,
// simplified and lightly smoothed, then scaled to millimetres.
func Trace(m *Mask, opt TraceOptions) []Path {
	if opt.MMPerPx <= 0 {
		opt.MMPerPx = 1
	}
	if opt.Simplify <= 0 {
		opt.Simplify = 1.2
	}
	if opt.Smooth < 0 {
		opt.Smooth = 0
	} else if opt.Smooth == 0 {
		opt.Smooth = 2
	}
	if opt.MinArea <= 0 {
		opt.MinArea = 12
	}

	// Directed boundary edges, with the filled side on the right (y down), so
	// outer loops run clockwise on screen and holes the other way.
	next := map[vert][]vert{}
	add := func(a, b vert) { next[a] = append(next[a], b) }
	for y := m.Rect.Min.Y; y < m.Rect.Max.Y; y++ {
		for x := m.Rect.Min.X; x < m.Rect.Max.X; x++ {
			if !m.Bits[m.idx(x, y)] {
				continue
			}
			if !m.At(x, y-1) {
				add(vert{x, y}, vert{x + 1, y})
			}
			if !m.At(x+1, y) {
				add(vert{x + 1, y}, vert{x + 1, y + 1})
			}
			if !m.At(x, y+1) {
				add(vert{x + 1, y + 1}, vert{x, y + 1})
			}
			if !m.At(x-1, y) {
				add(vert{x, y + 1}, vert{x, y})
			}
		}
	}

	// Map iteration order is random, and where a loop starts changes how it simplifies
	// and smooths, so walk the start vertices in a fixed order and begin every loop at
	// its top-left vertex: the same picture must always trace to the same outlines.
	starts := make([]vert, 0, len(next))
	for v := range next {
		starts = append(starts, v)
	}
	sort.Slice(starts, func(i, j int) bool {
		if starts[i].y != starts[j].y {
			return starts[i].y < starts[j].y
		}
		return starts[i].x < starts[j].x
	})
	var rings [][]Point
	for _, start := range starts {
		outs := next[start]
		for len(outs) > 0 {
			// Walk one loop starting along the first unused edge from start.
			loop := []vert{start}
			cur, to := start, outs[0]
			next[start] = outs[1:]
			outs = next[start]
			for {
				loop = append(loop, to)
				prev := cur
				cur = to
				cands := next[cur]
				if len(cands) == 0 {
					break
				}
				pick := 0
				if len(cands) > 1 {
					pick = turnChoice(prev, cur, cands)
				}
				to = cands[pick]
				next[cur] = append(append([]vert{}, cands[:pick]...), cands[pick+1:]...)
				if to == start && cur != start {
					loop = append(loop, to)
					break
				}
			}
			pts := make([]Point, 0, len(loop))
			for _, v := range loop[:len(loop)-1] {
				pts = append(pts, Point{float64(v.x), float64(v.y)})
			}
			area := ringArea(pts)
			if math.Abs(area) < opt.MinArea || len(pts) < 4 || (opt.FillHoles && area < 0) {
				continue // too small, or a hole we were asked to fill
			}
			rings = append(rings, rotateToTopLeft(pts))
		}
	}
	sort.SliceStable(rings, func(i, j int) bool {
		if rings[i][0].Y != rings[j][0].Y {
			return rings[i][0].Y < rings[j][0].Y
		}
		return rings[i][0].X < rings[j][0].X
	})
	var out []Path
	for _, pts := range rings {
		pts = simplifyClosed(pts, opt.Simplify)
		for i := 0; i < opt.Smooth; i++ {
			pts = chaikinClosed(pts)
		}
		if len(pts) < 3 {
			continue
		}
		for i := range pts {
			pts[i] = Point{opt.Origin.X + pts[i].X*opt.MMPerPx, opt.Origin.Y + pts[i].Y*opt.MMPerPx}
		}
		out = append(out, Path{Points: pts, Closed: true})
	}
	return out
}

// rotateToTopLeft starts a closed ring at its topmost, then leftmost, vertex.
func rotateToTopLeft(pts []Point) []Point {
	best := 0
	for i, p := range pts {
		if p.Y < pts[best].Y || (p.Y == pts[best].Y && p.X < pts[best].X) {
			best = i
		}
	}
	return append(append([]Point(nil), pts[best:]...), pts[:best]...)
}

// turnChoice picks which outgoing edge to follow at a vertex where two
// boundary loops touch diagonally: turning right keeps diagonal-touching
// pieces separate.
func turnChoice(prev, cur vert, cands []vert) int {
	dx, dy := cur.x-prev.x, cur.y-prev.y
	best, bestScore := 0, -2
	for i, c := range cands {
		ex, ey := c.x-cur.x, c.y-cur.y
		cross := dx*ey - dy*ex // >0 turns clockwise on screen (right)
		score := 0
		if cross > 0 {
			score = 1
		} else if cross == 0 {
			score = 0
		} else {
			score = -1
		}
		if score > bestScore {
			best, bestScore = i, score
		}
	}
	return best
}

func ringArea(p []Point) float64 {
	var s float64
	for i, j := 0, len(p)-1; i < len(p); j, i = i, i+1 {
		s += p[j].X*p[i].Y - p[i].X*p[j].Y
	}
	return s / 2
}

// simplifyClosed is Douglas-Peucker for a closed ring: split at the two
// farthest-apart points and simplify each half.
func simplifyClosed(p []Point, tol float64) []Point {
	if len(p) < 4 {
		return p
	}
	a, b := 0, 0
	far := -1.0
	for i := range p {
		if d := math.Hypot(p[i].X-p[0].X, p[i].Y-p[0].Y); d > far {
			far, b = d, i
		}
	}
	h1 := dpTol(p[a:b+1], tol)
	h2 := dpTol(append(append([]Point{}, p[b:]...), p[0]), tol)
	return append(h1[:len(h1)-1], h2[:len(h2)-1]...)
}

func dpTol(p []Point, tol float64) []Point {
	if len(p) < 3 {
		return append([]Point{}, p...)
	}
	a, b := p[0], p[len(p)-1]
	idx, far := 0, -1.0
	for i := 1; i < len(p)-1; i++ {
		if d := segDist(a, b, p[i]); d > far {
			idx, far = i, d
		}
	}
	if far <= tol {
		return []Point{a, b}
	}
	l := dpTol(p[:idx+1], tol)
	r := dpTol(p[idx:], tol)
	return append(l[:len(l)-1], r...)
}

// chaikinClosed rounds corners by cutting each at 1/4 and 3/4, which turns a
// pixel staircase into a smooth curve while staying inside the original ring.
func chaikinClosed(p []Point) []Point {
	out := make([]Point, 0, len(p)*2)
	for i := range p {
		a, b := p[i], p[(i+1)%len(p)]
		out = append(out,
			Point{0.75*a.X + 0.25*b.X, 0.75*a.Y + 0.25*b.Y},
			Point{0.25*a.X + 0.75*b.X, 0.25*a.Y + 0.75*b.Y})
	}
	return out
}

// ToNRGBA copies any image into an NRGBA with its origin at (0,0).
func ToNRGBA(src image.Image) *image.NRGBA {
	b := src.Bounds()
	dst := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			dst.SetNRGBA(x, y, color.NRGBAModel.Convert(src.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA))
		}
	}
	return dst
}

// Blur returns a box-blurred copy (radius in pixels, two passes) so paper
// grain and JPEG speckle do not fragment a region. Radius 0 returns src.
func Blur(src *image.NRGBA, radius int) *image.NRGBA {
	if radius <= 0 {
		return src
	}
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	cur := src
	for pass := 0; pass < 2; pass++ {
		tmp := image.NewNRGBA(src.Bounds())
		boxPass(cur, tmp, w, h, radius, true)
		out := image.NewNRGBA(src.Bounds())
		boxPass(tmp, out, w, h, radius, false)
		cur = out
	}
	return cur
}

func boxPass(src, dst *image.NRGBA, w, h, r int, horizontal bool) {
	lines, length := h, w
	if !horizontal {
		lines, length = w, h
	}
	at := func(line, i int) int {
		if horizontal {
			return src.PixOffset(i, line)
		}
		return src.PixOffset(line, i)
	}
	for line := 0; line < lines; line++ {
		for i := 0; i < length; i++ {
			var sum [4]int
			n := 0
			for k := i - r; k <= i+r; k++ {
				if k < 0 || k >= length {
					continue
				}
				o := at(line, k)
				for c := 0; c < 4; c++ {
					sum[c] += int(src.Pix[o+c])
				}
				n++
			}
			o := dst.PixOffset(i, line)
			if !horizontal {
				o = dst.PixOffset(line, i)
			}
			for c := 0; c < 4; c++ {
				dst.Pix[o+c] = uint8(sum[c] / n)
			}
		}
	}
}

// Solidity is the fraction of masked pixels that still have masked pixels on
// all four sides within r pixels (so, not near an edge). Real regions score high;
// the thin halo that anti-aliasing leaves between two colors scores near zero.
func (m *Mask) Solidity(r int) float64 {
	total, solid := 0, 0
	for y := m.Rect.Min.Y; y < m.Rect.Max.Y; y++ {
		for x := m.Rect.Min.X; x < m.Rect.Max.X; x++ {
			if !m.Bits[m.idx(x, y)] {
				continue
			}
			total++
			if m.At(x-r, y) && m.At(x+r, y) && m.At(x, y-r) && m.At(x, y+r) {
				solid++
			}
		}
	}
	if total == 0 {
		return 0
	}
	return float64(solid) / float64(total)
}

// CleanSpecks removes the leftovers that make a region ragged: separate bits of
// the mask smaller than minPx pixels are dropped, and holes smaller than minPx
// (not open to the outside of the picture) are filled. Bigger shapes and bigger
// holes, like an eye in a face, are untouched.
func (m *Mask) CleanSpecks(minPx int) {
	if minPx <= 1 {
		return
	}
	w, h := m.Rect.Dx(), m.Rect.Dy()
	seen := make([]bool, len(m.Bits))
	var stack, comp []int
	for start := range m.Bits {
		if seen[start] {
			continue
		}
		val := m.Bits[start]
		stack = append(stack[:0], start)
		comp = comp[:0]
		seen[start] = true
		border := false
		for len(stack) > 0 {
			i := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			comp = append(comp, i)
			x, y := i%w, i/w
			if x == 0 || y == 0 || x == w-1 || y == h-1 {
				border = true
			}
			for _, j := range [4]int{i - 1, i + 1, i - w, i + w} {
				if j < 0 || j >= len(m.Bits) || seen[j] || m.Bits[j] != val {
					continue
				}
				if (j == i-1 && x == 0) || (j == i+1 && x == w-1) {
					continue // do not wrap around a row edge
				}
				seen[j] = true
				stack = append(stack, j)
			}
		}
		if len(comp) >= minPx {
			continue
		}
		if val || !border { // a small island, or a small hole inside the shape
			for _, i := range comp {
				m.Bits[i] = !val
			}
		}
	}
}

// Dilate returns a copy of the mask grown outward by about radius pixels in every
// direction (alternating 4- and 8-neighbour steps, which approximates a circle).
// A radius of 0 returns an identical copy. Holes smaller than twice the radius
// close up and pieces closer than that merge: that is what an overlap does.
func (m *Mask) Dilate(radius int) *Mask {
	out := &Mask{Rect: m.Rect, Bits: append([]bool(nil), m.Bits...)}
	w, h := m.Rect.Dx(), m.Rect.Dy()
	for step := 0; step < radius; step++ {
		src := out.Bits
		next := append([]bool(nil), src...)
		diagonal := step%2 == 1
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				if src[y*w+x] {
					continue
				}
				on := (x > 0 && src[y*w+x-1]) || (x < w-1 && src[y*w+x+1]) ||
					(y > 0 && src[(y-1)*w+x]) || (y < h-1 && src[(y+1)*w+x])
				if !on && diagonal {
					on = (x > 0 && y > 0 && src[(y-1)*w+x-1]) || (x < w-1 && y > 0 && src[(y-1)*w+x+1]) ||
						(x > 0 && y < h-1 && src[(y+1)*w+x-1]) || (x < w-1 && y < h-1 && src[(y+1)*w+x+1])
				}
				next[y*w+x] = on
			}
		}
		out.Bits = next
	}
	return out
}

// BoxArea is the area in pixels of the mask's bounding box (0 for an empty mask),
// a cheap measure of how big a shape is.
func (m *Mask) BoxArea() int {
	w := m.Rect.Dx()
	minX, minY, maxX, maxY := w, m.Rect.Dy(), -1, -1
	for i, on := range m.Bits {
		if !on {
			continue
		}
		x, y := i%w, i/w
		if x < minX {
			minX = x
		}
		if x > maxX {
			maxX = x
		}
		if y < minY {
			minY = y
		}
		if y > maxY {
			maxY = y
		}
	}
	if maxX < 0 {
		return 0
	}
	return (maxX - minX + 1) * (maxY - minY + 1)
}

// Erode returns a copy of the mask shrunk inward by about radius pixels from every
// edge (the reverse of Dilate). Parts thinner than twice the radius disappear. A side
// where the shape runs off the edge of the picture is not shrunk, since there is no
// edge there to move.
func (m *Mask) Erode(radius int) *Mask {
	inv := &Mask{Rect: m.Rect, Bits: make([]bool, len(m.Bits))}
	for i, on := range m.Bits {
		inv.Bits[i] = !on
	}
	grown := inv.Dilate(radius)
	out := &Mask{Rect: m.Rect, Bits: make([]bool, len(m.Bits))}
	for i, on := range grown.Bits {
		out.Bits[i] = !on
	}
	return out
}
