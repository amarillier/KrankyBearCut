package cutcore

import "sort"

// Material names a paper, cardstock or vinyl and the swatch color to show for
// it. Pieces are assigned a material by hand (the preview picture in a design
// rarely matches the real stock), and each material becomes one cutting pass.
type Material struct {
	Name  string
	Color Color
}

// Assign gives the listed paths the material. Unknown IDs are ignored.
func (d *Design) Assign(ids []int, m Material) {
	for _, id := range ids {
		if id >= 0 && id < len(d.Paths) {
			p := &d.Paths[id]
			if p.Material == "" {
				p.OrigColor = p.Color
			}
			p.Material = m.Name
			p.Color = m.Color
		}
	}
}

// Unassign removes the material from the listed paths and restores the color
// they were imported with.
func (d *Design) Unassign(ids []int) {
	for _, id := range ids {
		if id >= 0 && id < len(d.Paths) && d.Paths[id].Material != "" {
			p := &d.Paths[id]
			p.Material = ""
			p.Color = p.OrigColor
		}
	}
}

// UnassignPiece is the undo of AssignPiece.
func (d *Design) UnassignPiece(id int, withInside bool) {
	d.Unassign(d.pieceIDs(id, withInside))
}

// Descendants returns the IDs of every path nested (at any depth) inside
// path id. Analyze must have been run.
func (d *Design) Descendants(id int) []int {
	var out []int
	for i := range d.Paths {
		for anc := d.Paths[i].Parent; anc >= 0; anc = d.Paths[anc].Parent {
			if anc == id {
				out = append(out, i)
				break
			}
		}
	}
	return out
}

// AssignPiece assigns a material to a closed outline and the closed outlines
// inside it (its cut-out holes, such as the diamonds in the card front),
// because those are cut from the same sheet. Open lines inside it (fold and
// score lines) are NOT included: they are a different tool pass and are
// assigned on their own. Pass withInside=false to assign the outline alone,
// for example when the shapes inside are separate pieces of a different paper
// that merely sit on top.
func (d *Design) AssignPiece(id int, m Material, withInside bool) {
	d.Assign(d.pieceIDs(id, withInside), m)
}

func (d *Design) pieceIDs(id int, withInside bool) []int {
	if id >= 0 && id < len(d.Paths) && !d.Paths[id].Closed {
		return d.LineGroup(id) // a dashed fold line is one thing, not 23 dashes
	}
	ids := []int{id}
	if withInside {
		for _, c := range d.Descendants(id) {
			if d.Paths[c].Closed {
				ids = append(ids, c)
			}
		}
	}
	return ids
}

// Unassigned returns the paths that have no material yet.
func (d *Design) Unassigned() []int {
	var out []int
	for i := range d.Paths {
		if d.Paths[i].Material == "" {
			out = append(out, i)
		}
	}
	return out
}

// PieceAt returns the ID of the smallest closed outline containing pt, or -1.
// The UI uses it to turn a click on the canvas into a piece to assign.
func (d *Design) PieceAt(pt Point) int {
	best, bestA := -1, 0.0
	for i := range d.Paths {
		p := &d.Paths[i]
		if !p.Closed || len(p.Points) < 3 || !contains(p.Points, pt) {
			continue
		}
		if a := area(p.Points); best < 0 || a < bestA {
			best, bestA = i, a
		}
	}
	return best
}

// NearestOpen returns the ID of the open path (a fold or score line, say)
// closest to pt within tol mm, or -1. Open paths can't be found by PieceAt, so
// the UI tries this first: a click on a dashed fold line that crosses a
// piece should pick the line, not the piece under it.
func (d *Design) NearestOpen(pt Point, tol float64) int {
	best, bestD := -1, tol
	for i := range d.Paths {
		p := &d.Paths[i]
		if p.Closed {
			continue
		}
		for j := 1; j < len(p.Points); j++ {
			if dd := segDist(p.Points[j-1], p.Points[j], pt); dd <= bestD {
				best, bestD = i, dd
			}
		}
	}
	return best
}

func segDist(a, b, pt Point) float64 {
	vx, vy := b.X-a.X, b.Y-a.Y
	l2 := vx*vx + vy*vy
	t := 0.0
	if l2 > 0 {
		t = (pt.X-a.X)*vx + (pt.Y-a.Y)*vy
		t = max(0, min(1, t/l2))
	}
	return dist(pt, Point{a.X + t*vx, a.Y + t*vy})
}

// LineGroup returns the open path id together with the other open paths that
// form one dashed line with it: chains of free-standing open paths whose
// bounding boxes are within dashJoinGap of each other.
func (d *Design) LineGroup(id int) []int {
	if id < 0 || id >= len(d.Paths) || d.Paths[id].Closed {
		return []int{id}
	}
	var open []int
	boxes := map[int]*unit{}
	for i := range d.Paths {
		if p := &d.Paths[i]; !p.Closed && len(p.Points) > 0 {
			lo, hi := pathBounds(p.Points)
			boxes[i] = &unit{min: lo, max: hi}
			open = append(open, i)
		}
	}
	seen := map[int]bool{id: true}
	queue, group := []int{id}, []int{id}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, o := range open {
			if !seen[o] && bboxGap(boxes[cur], boxes[o]) <= dashJoinGap {
				seen[o] = true
				queue = append(queue, o)
				group = append(group, o)
			}
		}
	}
	sort.Ints(group)
	return group
}
