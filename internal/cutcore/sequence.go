package cutcore

import "math"

// Sequence returns the paths in cutting order, with points rotated/reversed
// so each path starts where the blade enters it.
//
// Rules, in priority order:
//  1. Passes are processed one group at a time (one paper/vinyl swap per
//     material, or per color when no material is assigned), in order of
//     first appearance in the design.
//  2. Within a group, a path is only eligible once every same-group path it
//     contains has been cut, so inner pieces are cut before the outer piece
//     that would otherwise shift.
//  3. Among eligible paths, the nearest entry point to the blade wins
//     (nearest-neighbour), starting from the origin.
//
// The Design must have been through Analyze, and path IDs must equal indexes.
func Sequence(d *Design) []Path {
	var keys []string
	groups := map[string][]int{}
	for i := range d.Paths {
		k := d.Paths[i].GroupKey()
		if _, ok := groups[k]; !ok {
			keys = append(keys, k)
		}
		groups[k] = append(groups[k], i)
	}

	out := make([]Path, 0, len(d.Paths))
	blade := Point{}
	for _, c := range keys {
		idx := groups[c]
		// pending[i] = number of same-group paths inside path i still uncut.
		pending := map[int]int{}
		for _, i := range idx {
			pending[i] += 0
			for anc := d.Paths[i].Parent; anc >= 0; anc = d.Paths[anc].Parent {
				if d.Paths[anc].GroupKey() == c {
					pending[anc]++
				}
			}
		}
		done := map[int]bool{}
		for len(done) < len(idx) {
			best, bestD, bestPath := -1, math.Inf(1), Path{}
			for _, i := range idx {
				if done[i] || pending[i] > 0 {
					continue
				}
				p, entryDist := orient(d.Paths[i], blade)
				if entryDist < bestD {
					best, bestD, bestPath = i, entryDist, p
				}
			}
			done[best] = true
			for anc := d.Paths[best].Parent; anc >= 0; anc = d.Paths[anc].Parent {
				if d.Paths[anc].GroupKey() == c {
					pending[anc]--
				}
			}
			out = append(out, bestPath)
			blade = exitPoint(bestPath)
		}
	}
	return out
}

// orient rotates a closed path or reverses an open one so it starts as close
// to the blade as possible, returning the new path and the travel distance.
func orient(p Path, blade Point) (Path, float64) {
	n := len(p.Points)
	if n == 0 {
		return p, 0
	}
	q := p
	q.Points = append([]Point(nil), p.Points...)
	if p.Closed {
		bi, bd := 0, math.Inf(1)
		for i, pt := range p.Points {
			if d := dist(blade, pt); d < bd {
				bi, bd = i, d
			}
		}
		q.Points = append(append([]Point(nil), p.Points[bi:]...), p.Points[:bi]...)
		return q, bd
	}
	if dist(blade, p.Points[n-1]) < dist(blade, p.Points[0]) {
		for i, j := 0, n-1; i < j; i, j = i+1, j-1 {
			q.Points[i], q.Points[j] = q.Points[j], q.Points[i]
		}
	}
	return q, dist(blade, q.Points[0])
}

// exitPoint is where the blade ends after cutting p.
func exitPoint(p Path) Point {
	if len(p.Points) == 0 {
		return Point{}
	}
	if p.Closed {
		return p.Points[0]
	}
	return p.Points[len(p.Points)-1]
}

// TravelDistance is the total blade-up travel in mm for a cutting order,
// starting from the origin. Useful for comparing sequencing strategies.
func TravelDistance(order []Path) float64 {
	blade := Point{}
	var t float64
	for _, p := range order {
		if len(p.Points) == 0 {
			continue
		}
		t += dist(blade, p.Points[0])
		blade = exitPoint(p)
	}
	return t
}
