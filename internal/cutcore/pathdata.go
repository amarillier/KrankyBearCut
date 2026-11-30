package cutcore

import "math"

type subpath struct {
	pts    []Point
	closed bool
}

// parsePathData flattens SVG path data (M L H V C S Q T A Z, absolute and
// relative) into polylines. flat is the curve tolerance in path units.
func parsePathData(d string, flat float64) []subpath {
	var out []subpath
	var cur *subpath
	var pos, start, lastCtl Point
	var prevCmd byte

	flush := func() {
		if cur != nil && len(cur.pts) > 0 {
			out = append(out, *cur)
		}
		cur = nil
	}
	begin := func(p Point) {
		flush()
		cur = &subpath{pts: []Point{p}}
		pos, start = p, p
	}
	lineTo := func(p Point) {
		if cur == nil {
			begin(pos)
		}
		cur.pts = append(cur.pts, p)
		pos = p
	}

	i := 0
	var cmd byte
	next := func(n int) ([]float64, bool) {
		vals := make([]float64, 0, n)
		for len(vals) < n {
			for i < len(d) && (d[i] == ' ' || d[i] == ',' || d[i] == '\t' || d[i] == '\n' || d[i] == '\r') {
				i++
			}
			j := i
			if j < len(d) && (d[j] == '-' || d[j] == '+') {
				j++
			}
			seenDot := false
			for j < len(d) {
				c := d[j]
				if c >= '0' && c <= '9' {
					j++
				} else if c == '.' && !seenDot {
					seenDot = true
					j++
				} else if (c == 'e' || c == 'E') && j+1 < len(d) && (d[j+1] == '-' || d[j+1] == '+' || (d[j+1] >= '0' && d[j+1] <= '9')) {
					j += 2
				} else {
					break
				}
			}
			v := numbers(d[i:j])
			if j == i || len(v) == 0 {
				return nil, false
			}
			vals = append(vals, v[0])
			i = j
		}
		return vals, true
	}
	// Arc flags may be written without separators ("a1 1 0 00 1 1"): read a
	// single 0/1 digit.
	flag := func() (float64, bool) {
		for i < len(d) && (d[i] == ' ' || d[i] == ',') {
			i++
		}
		if i < len(d) && (d[i] == '0' || d[i] == '1') {
			v := float64(d[i] - '0')
			i++
			return v, true
		}
		return 0, false
	}

	for i < len(d) {
		c := d[i]
		if c == ' ' || c == ',' || c == '\t' || c == '\n' || c == '\r' {
			i++
			continue
		}
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') {
			cmd = c
			i++
			if cmd == 'Z' || cmd == 'z' {
				if cur != nil {
					cur.closed = true
					flush()
				}
				pos = start
				prevCmd = 'Z'
				continue
			}
		} else if cmd == 0 || cmd == 'Z' || cmd == 'z' {
			break // stray number
		} else if cmd == 'M' {
			cmd = 'L' // implicit lineto after moveto
		} else if cmd == 'm' {
			cmd = 'l'
		}
		rel := cmd >= 'a'
		up := cmd &^ 0x20
		off := Point{}
		if rel {
			off = pos
		}
		switch up {
		case 'M':
			v, ok := next(2)
			if !ok {
				return flushAll(out, cur)
			}
			begin(Point{v[0] + off.X, v[1] + off.Y})
		case 'L':
			v, ok := next(2)
			if !ok {
				return flushAll(out, cur)
			}
			lineTo(Point{v[0] + off.X, v[1] + off.Y})
		case 'H':
			v, ok := next(1)
			if !ok {
				return flushAll(out, cur)
			}
			lineTo(Point{v[0] + off.X, pos.Y})
		case 'V':
			v, ok := next(1)
			if !ok {
				return flushAll(out, cur)
			}
			lineTo(Point{pos.X, v[0] + off.Y})
		case 'C', 'S':
			var c1, c2, e Point
			if up == 'C' {
				v, ok := next(6)
				if !ok {
					return flushAll(out, cur)
				}
				c1 = Point{v[0] + off.X, v[1] + off.Y}
				c2 = Point{v[2] + off.X, v[3] + off.Y}
				e = Point{v[4] + off.X, v[5] + off.Y}
			} else {
				v, ok := next(4)
				if !ok {
					return flushAll(out, cur)
				}
				c1 = pos
				if prevCmd == 'C' || prevCmd == 'S' {
					c1 = Point{2*pos.X - lastCtl.X, 2*pos.Y - lastCtl.Y}
				}
				c2 = Point{v[0] + off.X, v[1] + off.Y}
				e = Point{v[2] + off.X, v[3] + off.Y}
			}
			if cur == nil {
				begin(pos)
			}
			cur.pts = flattenCubic(cur.pts, pos, c1, c2, e, flat)
			pos, lastCtl = e, c2
		case 'Q', 'T':
			var q, e Point
			if up == 'Q' {
				v, ok := next(4)
				if !ok {
					return flushAll(out, cur)
				}
				q = Point{v[0] + off.X, v[1] + off.Y}
				e = Point{v[2] + off.X, v[3] + off.Y}
			} else {
				v, ok := next(2)
				if !ok {
					return flushAll(out, cur)
				}
				q = pos
				if prevCmd == 'Q' || prevCmd == 'T' {
					q = Point{2*pos.X - lastCtl.X, 2*pos.Y - lastCtl.Y}
				}
				e = Point{v[0] + off.X, v[1] + off.Y}
			}
			// Elevate to cubic.
			c1 := Point{pos.X + 2.0/3*(q.X-pos.X), pos.Y + 2.0/3*(q.Y-pos.Y)}
			c2 := Point{e.X + 2.0/3*(q.X-e.X), e.Y + 2.0/3*(q.Y-e.Y)}
			if cur == nil {
				begin(pos)
			}
			cur.pts = flattenCubic(cur.pts, pos, c1, c2, e, flat)
			pos, lastCtl = e, q
		case 'A':
			v, ok := next(3)
			if !ok {
				return flushAll(out, cur)
			}
			fa, ok1 := flag()
			fs, ok2 := flag()
			e, ok3 := next(2)
			if !ok1 || !ok2 || !ok3 {
				return flushAll(out, cur)
			}
			end := Point{e[0] + off.X, e[1] + off.Y}
			if cur == nil {
				begin(pos)
			}
			cur.pts = flattenArc(cur.pts, pos, v[0], v[1], v[2], fa != 0, fs != 0, end, flat)
			pos = end
		default:
			return flushAll(out, cur)
		}
		prevCmd = up
	}
	return flushAll(out, cur)
}

func flushAll(out []subpath, cur *subpath) []subpath {
	if cur != nil && len(cur.pts) > 0 {
		out = append(out, *cur)
	}
	return out
}

func flattenCubic(pts []Point, p0, p1, p2, p3 Point, flat float64) []Point {
	if flat <= 0 {
		flat = 0.05
	}
	// Segment count from control-polygon deviation: n ~ sqrt(dev/flat).
	dev := math.Max(dist(p0, p1)+dist(p1, p2)+dist(p2, p3)-dist(p0, p3), 0)
	n := int(math.Ceil(math.Sqrt(dev / flat * 0.75)))
	if n < 2 {
		n = 2
	}
	if n > 200 {
		n = 200
	}
	for k := 1; k <= n; k++ {
		t := float64(k) / float64(n)
		u := 1 - t
		pts = append(pts, Point{
			u*u*u*p0.X + 3*u*u*t*p1.X + 3*u*t*t*p2.X + t*t*t*p3.X,
			u*u*u*p0.Y + 3*u*u*t*p1.Y + 3*u*t*t*p2.Y + t*t*t*p3.Y,
		})
	}
	return pts
}

// flattenArc implements the SVG endpoint-to-center arc conversion.
func flattenArc(pts []Point, p0 Point, rx, ry, rotDeg float64, large, sweep bool, p1 Point, flat float64) []Point {
	rx, ry = math.Abs(rx), math.Abs(ry)
	if rx == 0 || ry == 0 || p0 == p1 {
		return append(pts, p1)
	}
	phi := rotDeg * math.Pi / 180
	sinP, cosP := math.Sincos(phi)
	dx, dy := (p0.X-p1.X)/2, (p0.Y-p1.Y)/2
	x1p, y1p := cosP*dx+sinP*dy, -sinP*dx+cosP*dy
	if l := x1p*x1p/(rx*rx) + y1p*y1p/(ry*ry); l > 1 {
		s := math.Sqrt(l)
		rx, ry = rx*s, ry*s
	}
	num := rx*rx*ry*ry - rx*rx*y1p*y1p - ry*ry*x1p*x1p
	den := rx*rx*y1p*y1p + ry*ry*x1p*x1p
	co := 0.0
	if den != 0 && num > 0 {
		co = math.Sqrt(num / den)
	}
	if large == sweep {
		co = -co
	}
	cxp, cyp := co*rx*y1p/ry, -co*ry*x1p/rx
	cx := cosP*cxp - sinP*cyp + (p0.X+p1.X)/2
	cy := sinP*cxp + cosP*cyp + (p0.Y+p1.Y)/2
	ang := func(ux, uy, vx, vy float64) float64 {
		a := math.Atan2(ux*vy-uy*vx, ux*vx+uy*vy)
		return a
	}
	th1 := ang(1, 0, (x1p-cxp)/rx, (y1p-cyp)/ry)
	dth := ang((x1p-cxp)/rx, (y1p-cyp)/ry, (-x1p-cxp)/rx, (-y1p-cyp)/ry)
	if !sweep && dth > 0 {
		dth -= 2 * math.Pi
	} else if sweep && dth < 0 {
		dth += 2 * math.Pi
	}
	r := math.Max(rx, ry)
	step := 2 * math.Acos(1-math.Min(0.5, flat/r))
	n := int(math.Ceil(math.Abs(dth) / math.Max(step, 0.02)))
	if n < 1 {
		n = 1
	}
	for k := 1; k <= n; k++ {
		a := th1 + dth*float64(k)/float64(n)
		sa, ca := math.Sincos(a)
		x, y := rx*ca, ry*sa
		pts = append(pts, Point{cosP*x - sinP*y + cx, sinP*x + cosP*y + cy})
	}
	pts[len(pts)-1] = p1
	return pts
}
