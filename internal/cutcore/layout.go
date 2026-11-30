package cutcore

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
)

// ExportOptions controls how passes are laid out for cutting.
type ExportOptions struct {
	// Arrange packs each pass's pieces into a compact cluster on a mat of
	// MatW x MatH mm. When false, pieces keep their design positions and each
	// pass is only shifted so its top-left sits Margin mm from the origin
	// (a negative Margin keeps absolute positions).
	Arrange    bool
	MatW, MatH float64
	Margin     float64 // clear border on every side of the mat, mm
	Gap        float64 // space between packed pieces, mm
}

// MatSheet is one cutting job: the pieces of a single pass that go on one mat,
// in cutting order. A pass that does not fit on one mat yields several sheets.
type MatSheet struct {
	PassIndex int    // 1-based position of the pass in the cutting order
	Name      string // material name, or "" when grouped by color
	Color     Color
	Sheet     int // 1-based mat number within the pass
	Sheets    int // how many mats this pass needs
	Paths     []Path
	Oversize  int // pieces too big for the mat even rotated (placed anyway)
}

// PlanExport turns an assigned design into cutting sheets: one pass per
// material (or color), each laid out and sequenced. It does not modify d's
// geometry.
func PlanExport(d *Design, opt ExportOptions) []MatSheet {
	d.Analyze()
	var keys []string
	groups := map[string][]int{}
	for i := range d.Paths {
		k := d.Paths[i].GroupKey()
		if _, ok := groups[k]; !ok {
			keys = append(keys, k)
		}
		groups[k] = append(groups[k], i)
	}

	var out []MatSheet
	for pi, k := range keys {
		sub := &Design{}
		for _, i := range groups[k] {
			p := d.Paths[i]
			p.Points = append([]Point(nil), p.Points...)
			p.ID = len(sub.Paths)
			sub.Paths = append(sub.Paths, p)
		}
		sub.Analyze() // nesting among this pass's pieces only
		first := sub.Paths[0]

		var mats [][]Path
		var oversize []int
		if opt.Arrange {
			mats, oversize = arrange(sub, opt)
		} else {
			paths := sub.Paths
			if opt.Margin >= 0 {
				paths = shifted(paths, opt.Margin)
			}
			mats, oversize = [][]Path{paths}, []int{0}
		}
		for mi, paths := range mats {
			md := &Design{Paths: paths}
			for i := range md.Paths {
				md.Paths[i].ID = i
			}
			md.Analyze()
			out = append(out, MatSheet{
				PassIndex: pi + 1, Name: first.Material, Color: first.Color,
				Sheet: mi + 1, Sheets: len(mats),
				Paths: Sequence(md), Oversize: oversize[mi],
			})
		}
	}
	return out
}

// unit is a piece that moves rigidly: an outermost outline together with
// everything nested inside it in the same pass (its cut-out holes).
type unit struct {
	ids      []int
	min, max Point
	rotated  bool
	w, h     float64 // size after any rotation
	x, y     float64 // placement of the unit's top-left, mm
	mat      int
	oversize bool
}

func arrange(sub *Design, opt ExportOptions) (mats [][]Path, oversize []int) {
	var units []*unit
	for i := range sub.Paths {
		if sub.Paths[i].Parent != -1 {
			continue
		}
		u := &unit{ids: append([]int{i}, sub.Descendants(i)...)}
		tmp := &Design{}
		for _, id := range u.ids {
			tmp.Paths = append(tmp.Paths, sub.Paths[id])
		}
		u.min, u.max = tmp.Bounds()
		units = append(units, u)
	}

	units = mergeDashedLines(sub, units)

	usableW, usableH := opt.MatW-2*opt.Margin, opt.MatH-2*opt.Margin
	for _, u := range units {
		u.w, u.h = u.max.X-u.min.X, u.max.Y-u.min.Y
		// Turn a piece only when that is what makes it fit.
		if u.w > usableW && u.h <= usableW {
			u.rotated = true
			u.w, u.h = u.h, u.w
		}
		u.oversize = u.w > usableW+1e-9 || u.h > usableH+1e-9
	}
	// Tallest first packs shelves tightly; the index keeps ties deterministic.
	sort.SliceStable(units, func(a, b int) bool { return units[a].h > units[b].h })

	// Aim for a squarish cluster: wrap shelves at a width derived from the
	// total area, but never narrower than the widest piece. If that needs more
	// than one mat, fall back to the full mat width, which wastes least space.
	var totalArea, widest float64
	for _, u := range units {
		totalArea += (u.w + opt.Gap) * (u.h + opt.Gap)
		widest = math.Max(widest, u.w)
	}
	target := math.Min(usableW, math.Max(widest, math.Sqrt(totalArea*1.5)))
	mat := shelfPack(units, target, usableH, opt)
	if mat > 0 && target < usableW {
		mat = shelfPack(units, usableW, usableH, opt)
	}

	n := mat + 1
	if len(units) == 0 {
		n = 1
	}
	mats, oversize = make([][]Path, n), make([]int, n)
	for _, u := range units {
		if u.oversize {
			oversize[u.mat]++
		}
		for _, id := range u.ids {
			p := sub.Paths[id]
			q := p
			q.Points = make([]Point, len(p.Points))
			for j, pt := range p.Points {
				lu, lv := pt.X-u.min.X, pt.Y-u.min.Y
				if u.rotated { // 90 degrees clockwise (y points down): no mirroring
					lu, lv = (u.max.Y-u.min.Y)-lv, lu
				}
				q.Points[j] = Point{u.x + lu, u.y + lv}
			}
			mats[u.mat] = append(mats[u.mat], q)
		}
	}
	return mats, oversize
}

// WriteSheets writes one file per sheet, e.g. card_02_Red-cardstock.dxf, or
// card_02_Red-cardstock_mat2.dxf when a pass needs several mats. format is
// "dxf" or "svg". With opt.Arrange the file uses the mat as its page, so
// pieces land where they were laid out.
func WriteSheets(dir, base, format string, sheets []MatSheet, opt ExportOptions) ([]string, error) {
	if format != "dxf" && format != "svg" {
		return nil, fmt.Errorf("unsupported format %q", format)
	}
	pageW, pageH := 0.0, 0.0
	if opt.Arrange {
		pageW, pageH = opt.MatW, opt.MatH
	}
	var files []string
	for _, s := range sheets {
		var buf bytesBuffer
		var err error
		if format == "dxf" {
			err = WriteDXFPage(&buf, s.Paths, pageH)
		} else {
			err = WriteSVGPage(&buf, s.Paths, pageW, pageH)
		}
		if err != nil {
			return files, err
		}
		label := fmt.Sprintf("%02x%02x%02x", s.Color.R, s.Color.G, s.Color.B)
		if s.Name != "" {
			label = safeName(s.Name)
		}
		name := fmt.Sprintf("%s_%02d_%s", base, s.PassIndex, label)
		if s.Sheets > 1 {
			name += fmt.Sprintf("_mat%d", s.Sheet)
		}
		path := filepath.Join(dir, name+"."+format)
		if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
			return files, err
		}
		files = append(files, path)
	}
	return files, nil
}

// shelfPack places units (already sorted) on shelves no wider than width,
// filling mats up to height usableH, and returns the index of the last mat.
func shelfPack(units []*unit, width, usableH float64, opt ExportOptions) int {
	mat, curX, curY, shelfH, onMat := 0, 0.0, 0.0, 0.0, 0
	for _, u := range units {
		if curX > 0 && curX+u.w > width+1e-9 { // next shelf
			curY += shelfH + opt.Gap
			curX, shelfH = 0, 0
		}
		if onMat > 0 && curY+u.h > usableH+1e-9 { // next mat
			mat++
			curX, curY, shelfH, onMat = 0, 0, 0, 0
		}
		u.mat, u.x, u.y = mat, opt.Margin+curX, opt.Margin+curY
		curX += u.w + opt.Gap
		shelfH = math.Max(shelfH, u.h)
		onMat++
	}
	return mat
}

// dashJoinGap is how close (mm, bounding box to bounding box) separate open
// lines must be to count as one dashed line. Studio's fold lines use gaps of
// about 4.4 mm, so this is generous but far smaller than the space between
// unrelated pieces.
const dashJoinGap = 8.0

// mergeDashedLines fuses nearby free-standing open paths into one unit so a
// dashed fold or score line is packed, and moved, as a single line instead of
// being scattered dash by dash.
func mergeDashedLines(sub *Design, units []*unit) []*unit {
	parent := make([]int, len(units))
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	open := func(u *unit) bool { return len(u.ids) == 1 && !sub.Paths[u.ids[0]].Closed }
	for i := range units {
		if !open(units[i]) {
			continue
		}
		for j := i + 1; j < len(units); j++ {
			if open(units[j]) && bboxGap(units[i], units[j]) <= dashJoinGap {
				parent[find(j)] = find(i)
			}
		}
	}
	merged := map[int]*unit{}
	var out []*unit
	for i, u := range units {
		r := find(i)
		m, ok := merged[r]
		if !ok {
			merged[r] = u
			out = append(out, u)
			continue
		}
		m.ids = append(m.ids, u.ids...)
		m.min = Point{math.Min(m.min.X, u.min.X), math.Min(m.min.Y, u.min.Y)}
		m.max = Point{math.Max(m.max.X, u.max.X), math.Max(m.max.Y, u.max.Y)}
	}
	return out
}

// bboxGap is the distance between two units' bounding boxes (0 if they touch).
func bboxGap(a, b *unit) float64 {
	dx := math.Max(0, math.Max(a.min.X-b.max.X, b.min.X-a.max.X))
	dy := math.Max(0, math.Max(a.min.Y-b.max.Y, b.min.Y-a.max.Y))
	return math.Hypot(dx, dy)
}
