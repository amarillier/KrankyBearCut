package cutcore

import (
	"math"
	"sort"
)

// maxJoinAngle is how far off-line a join may bend, in radians.
// 120 degrees: a dash gap bridging a sharp corner (e.g. a diamond tip) can
// point well off the line of either dash, even doubling back at a hairpin.
const maxJoinAngle = 120 * math.Pi / 180

type endpoint struct {
	chain int
	atEnd bool
	pos   Point
	dir   Point // unit vector pointing out of the chain at this end
}

// Stitch joins open paths of the same color and layer whose ends lie within
// gap mm of each other and point at each other, so an outline drawn as dashes
// becomes one continuous path. Chains whose two ends meet are closed. Paths
// that are already closed pass through untouched.
func Stitch(paths []Path, gap float64) []Path {
	var out []Path
	type key struct {
		c Color
		l string
	}
	groups := map[key][]Path{}
	var order []key
	for _, p := range paths {
		if p.Closed || len(p.Points) < 2 {
			out = append(out, p)
			continue
		}
		k := key{p.Color, p.Layer}
		if _, ok := groups[k]; !ok {
			order = append(order, k)
		}
		groups[k] = append(groups[k], p)
	}
	for _, k := range order {
		out = append(out, stitchGroup(groups[k], gap)...)
	}
	return out
}

func stitchGroup(chains []Path, gap float64) []Path {
	alive := make([]bool, len(chains))
	for i := range alive {
		alive[i] = true
	}
	for {
		var eps []endpoint
		for i, c := range chains {
			if !alive[i] || c.Closed {
				continue
			}
			eps = append(eps, endpointsOf(i, c, gap)...)
		}
		best := make([]int, len(eps)) // index of best partner, or -1
		bestC := make([]float64, len(eps))
		for a := range eps {
			best[a], bestC[a] = -1, math.Inf(1)
			for b := range eps {
				if a == b {
					continue
				}
				if eps[a].chain == eps[b].chain && eps[a].atEnd == eps[b].atEnd {
					continue
				}
				d := dist(eps[a].pos, eps[b].pos)
				limit := gap
				if eps[a].chain == eps[b].chain {
					// A dashed loop ends wherever the dash pattern ran out,
					// so its closing gap can be a whole dash wider.
					limit = 1.5 * gap
				}
				if d > limit || !facing(eps[a], eps[b]) {
					continue
				}
				// Cost = distance plus a bend penalty, so at a T-junction
				// (a whisker touching a body outline) the smooth continuation
				// wins over the sideways stub. A hairpin tip still joins when
				// it has no better candidate.
				c := d + 2*gap*bendAngle(eps[a], eps[b])/math.Pi
				if c < bestC[a] {
					best[a], bestC[a] = b, c
				}
			}
		}
		merged := false
		touched := make([]bool, len(chains)) // endpoints go stale once a chain merges
		for a, b := range best {
			// Join only mutual best matches; handle each pair once.
			if b < 0 || a > b || best[b] != a {
				continue
			}
			ea, eb := eps[a], eps[b]
			if touched[ea.chain] || touched[eb.chain] {
				continue
			}
			touched[ea.chain], touched[eb.chain] = true, true
			if ea.chain == eb.chain {
				chains[ea.chain].Closed = true
			} else {
				chains[ea.chain] = join(chains[ea.chain], ea.atEnd, chains[eb.chain], eb.atEnd)
				alive[eb.chain] = false
			}
			merged = true
		}
		if !merged {
			break
		}
	}
	var out []Path
	for i, c := range chains {
		if alive[i] {
			out = append(out, c)
		}
	}
	return out
}

// bendAngle is how far the join turns from a straight continuation, in
// radians: 0 for collinear ends, pi for a hairpin.
func bendAngle(a, b endpoint) float64 {
	c := -(a.dir.X*b.dir.X + a.dir.Y*b.dir.Y)
	return math.Acos(math.Max(-1, math.Min(1, c)))
}

// facing reports whether two endpoints plausibly continue the same line:
// each points toward the other within maxJoinAngle.
func facing(a, b endpoint) bool {
	v := Point{b.pos.X - a.pos.X, b.pos.Y - a.pos.Y}
	l := math.Hypot(v.X, v.Y)
	if l < 1e-9 {
		return true
	}
	v = Point{v.X / l, v.Y / l}
	cosLim := math.Cos(maxJoinAngle)
	return a.dir.X*v.X+a.dir.Y*v.Y >= cosLim && -(b.dir.X*v.X+b.dir.Y*v.Y) >= cosLim
}

// endpointsOf returns the start and end of a chain with outward directions
// measured over roughly gap/2 of path length, which smooths flattened curves.
func endpointsOf(i int, c Path, gap float64) []endpoint {
	n := len(c.Points)
	span := gap / 2
	dirFrom := func(idx, step int) Point {
		o := c.Points[idx]
		for j := idx + step; j >= 0 && j < n; j += step {
			if dist(o, c.Points[j]) >= span || j == 0 || j == n-1 {
				v := Point{o.X - c.Points[j].X, o.Y - c.Points[j].Y}
				if l := math.Hypot(v.X, v.Y); l > 1e-12 {
					return Point{v.X / l, v.Y / l}
				}
			}
		}
		return Point{}
	}
	return []endpoint{
		{chain: i, atEnd: false, pos: c.Points[0], dir: dirFrom(0, 1)},
		{chain: i, atEnd: true, pos: c.Points[n-1], dir: dirFrom(n-1, -1)},
	}
}

// join appends b to a so that a's endA end meets b's endB end.
func join(a Path, aAtEnd bool, b Path, bAtEnd bool) Path {
	ap := append([]Point(nil), a.Points...)
	bp := append([]Point(nil), b.Points...)
	if !aAtEnd {
		reverse(ap)
	}
	if bAtEnd {
		reverse(bp)
	}
	a.Points = append(ap, bp...)
	return a
}

func reverse(p []Point) {
	for i, j := 0, len(p)-1; i < j; i, j = i+1, j-1 {
		p[i], p[j] = p[j], p[i]
	}
}

// StitchSequential joins consecutive open paths of the same color and layer
// when one ends within gap mm of where the next starts, and closes a run whose
// two ends meet. SVG writers emit a dashed outline as an unbroken run of
// pieces, so file order is far more reliable than proximity: a whisker that
// merely touches the body outline starts a new run and stays separate.
func StitchSequential(paths []Path, gap float64) []Path {
	var out []Path
	var run *Path
	closeRun := func() {
		if run == nil {
			return
		}
		n := len(run.Points)
		if n > 2 && dist(run.Points[0], run.Points[n-1]) <= 1.5*gap {
			run.Closed = true
		}
		out = append(out, *run)
		run = nil
	}
	for _, p := range paths {
		if p.Closed || len(p.Points) < 2 {
			closeRun()
			out = append(out, p)
			continue
		}
		if run != nil && run.Color == p.Color && run.Layer == p.Layer &&
			dist(run.Points[len(run.Points)-1], p.Points[0]) <= gap {
			run.Points = append(run.Points, p.Points...)
			continue
		}
		closeRun()
		q := p
		q.Points = append([]Point(nil), p.Points...)
		run = &q
	}
	closeRun()
	return out
}

// StitchAuto detects outlines drawn as evenly spaced dashes (as Silhouette
// Studio exports them) and stitches them; if the design has no such pattern
// it returns the paths unchanged. Detection: nearly every open-path end has
// another open-path end at almost the same, small distance.
func StitchAuto(paths []Path) []Path {
	var ends []Point
	for _, p := range paths {
		if !p.Closed && len(p.Points) >= 2 {
			ends = append(ends, p.Points[0], p.Points[len(p.Points)-1])
		}
	}
	if len(ends) < 40 {
		return paths
	}
	nearest := make([]float64, len(ends))
	for i, a := range ends {
		nearest[i] = math.Inf(1)
		for j, b := range ends {
			if i != j {
				if d := dist(a, b); d > 1e-6 && d < nearest[i] {
					nearest[i] = d
				}
			}
		}
	}
	sorted := append([]float64(nil), nearest...)
	sort.Float64s(sorted)
	m := sorted[len(sorted)/2]
	if m <= 0 || m > 5 {
		return paths
	}
	tight := 0
	for _, d := range nearest {
		if d >= 0.8*m && d <= 1.2*m {
			tight++
		}
	}
	if float64(tight) < 0.7*float64(len(nearest)) {
		return paths
	}
	// m is the typical dash gap. The pattern restarts at every path node, so
	// the gap there can reach a whole dash period (~2m); allow a little more.
	return StitchSequential(paths, 2.1*m)
}
