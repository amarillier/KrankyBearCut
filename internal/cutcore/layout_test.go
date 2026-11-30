package cutcore

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var matLetter = ExportOptions{Arrange: true, MatW: 215.9, MatH: 279.4, Margin: 10, Gap: 5}

func sheetBounds(p []Path) (lo, hi Point) { return (&Design{Paths: p}).Bounds() }

// Pieces scattered all over the design (as when moved off-canvas in Studio)
// end up in one tight cluster inside the mat's margins.
func TestArrangeClustersScatteredPieces(t *testing.T) {
	d := &Design{}
	for i, x := range []float64{0, 900, -700, 5000} {
		d.Paths = append(d.Paths, rect(i, x, float64(i)*300, 40, 30, red))
	}
	d.Analyze()
	d.Assign([]int{0, 1, 2, 3}, Material{"red", red})
	sheets := PlanExport(d, matLetter)
	if len(sheets) != 1 || len(sheets[0].Paths) != 4 {
		t.Fatalf("sheets = %d", len(sheets))
	}
	lo, hi := sheetBounds(sheets[0].Paths)
	if lo.X < 10-1e-6 || lo.Y < 10-1e-6 || hi.X > 215.9-10+1e-6 || hi.Y > 279.4-10+1e-6 {
		t.Errorf("cluster %v..%v leaves the margins", lo, hi)
	}
	if hi.X-lo.X > 150 || hi.Y-lo.Y > 80 {
		t.Errorf("cluster %.0f x %.0f mm is not compact", hi.X-lo.X, hi.Y-lo.Y)
	}
}

// A piece and its cut-out must move together, keeping their relative offset.
func TestArrangeKeepsHolesWithTheirPiece(t *testing.T) {
	d := &Design{Paths: []Path{
		rect(0, 500, 500, 100, 80, red),
		rect(1, 520, 510, 20, 20, red), // hole
		rect(2, -300, 0, 30, 30, red),
	}}
	d.Analyze()
	d.Assign([]int{0, 1, 2}, Material{"red", red})
	sheets := PlanExport(d, matLetter)
	var outer, hole *Path
	for i := range sheets[0].Paths {
		p := &sheets[0].Paths[i]
		switch len(p.Points) {
		}
		lo, hi := sheetBounds([]Path{*p})
		switch {
		case hi.X-lo.X == 100:
			outer = p
		case hi.X-lo.X == 20:
			hole = p
		}
	}
	if outer == nil || hole == nil {
		t.Fatal("pieces not found after arranging")
	}
	olo, _ := sheetBounds([]Path{*outer})
	hlo, _ := sheetBounds([]Path{*hole})
	if math.Abs((hlo.X-olo.X)-20) > 1e-6 || math.Abs((hlo.Y-olo.Y)-10) > 1e-6 {
		t.Errorf("hole offset (%.2f,%.2f), want (20,10)", hlo.X-olo.X, hlo.Y-olo.Y)
	}
}

// Shapes of a different material that sit inside a piece are separate sheets
// of paper: they must NOT be dragged along with it.
func TestArrangeTreatsOtherMaterialsAsSeparate(t *testing.T) {
	d := &Design{Paths: []Path{
		rect(0, 0, 0, 100, 100, red),
		rect(1, 40, 40, 20, 20, blue), // an eye on top, cut from other paper
	}}
	d.Analyze()
	d.Assign([]int{0}, Material{"black", Color{0, 0, 0}})
	d.Assign([]int{1}, Material{"white", Color{255, 255, 255}})
	sheets := PlanExport(d, matLetter)
	if len(sheets) != 2 {
		t.Fatalf("sheets = %d, want 2 passes", len(sheets))
	}
	for _, s := range sheets {
		lo, _ := sheetBounds(s.Paths)
		if lo.X != 10 || lo.Y != 10 {
			t.Errorf("%s starts at (%v,%v), want the margin corner (10,10)", s.Name, lo.X, lo.Y)
		}
	}
}

// A card wider than the mat is turned 90 degrees; nothing is mirrored.
func TestArrangeRotatesOnlyWhenNeeded(t *testing.T) {
	d := &Design{Paths: []Path{
		{ID: 0, Closed: true, Color: red, Points: []Point{{0, 0}, {254, 0}, {254, 127}, {0, 100}}}, // asymmetric
		rect(1, 1000, 0, 50, 50, red),
	}}
	d.Analyze()
	d.Assign([]int{0, 1}, Material{"red", red})
	sheets := PlanExport(d, matLetter)
	if len(sheets) != 1 {
		t.Fatalf("sheets = %d", len(sheets))
	}
	var card *Path
	for i := range sheets[0].Paths {
		if len(sheets[0].Paths[i].Points) == 4 && sheets[0].Paths[i].Length() > 500 {
			card = &sheets[0].Paths[i]
		}
	}
	lo, hi := sheetBounds([]Path{*card})
	if hi.X-lo.X > 215.9-20+1e-6 {
		t.Fatalf("card width %.1f still exceeds the usable mat width", hi.X-lo.X)
	}
	if math.Abs((hi.X-lo.X)-127) > 1e-6 || math.Abs((hi.Y-lo.Y)-254) > 1e-6 {
		t.Errorf("rotated size %.1f x %.1f, want 127 x 254", hi.X-lo.X, hi.Y-lo.Y)
	}
	// Orientation check: signed area keeps its sign (a mirror would flip it).
	before := signedArea([]Point{{0, 0}, {254, 0}, {254, 127}, {0, 100}})
	if after := signedArea(card.Points); (before > 0) != (after > 0) {
		t.Error("rotation mirrored the piece")
	}
	// The 50mm square also fits without rotation, so it must stay upright.
	for _, p := range sheets[0].Paths {
		l, h := sheetBounds([]Path{p})
		if p.Length() == 200 && (h.X-l.X != 50 || h.Y-l.Y != 50) {
			t.Error("square was needlessly altered")
		}
	}
}

func signedArea(pts []Point) float64 {
	var s float64
	for i, j := 0, len(pts)-1; i < len(pts); j, i = i, i+1 {
		s += pts[j].X*pts[i].Y - pts[i].X*pts[j].Y
	}
	return s / 2
}

// More pieces than one mat holds spill onto further mats, none overlapping.
func TestArrangeOverflowsToExtraMatsWithoutOverlap(t *testing.T) {
	d := &Design{}
	for i := 0; i < 40; i++ {
		d.Paths = append(d.Paths, rect(i, float64(i)*100, 0, 60, 70, red))
	}
	d.Analyze()
	ids := make([]int, 40)
	for i := range ids {
		ids[i] = i
	}
	d.Assign(ids, Material{"red", red})
	sheets := PlanExport(d, matLetter)
	if len(sheets) < 2 {
		t.Fatalf("expected several mats, got %d", len(sheets))
	}
	total := 0
	for _, s := range sheets {
		if s.Sheets != len(sheets) {
			t.Errorf("Sheets = %d, want %d", s.Sheets, len(sheets))
		}
		total += len(s.Paths)
		lo, hi := sheetBounds(s.Paths)
		if hi.X > 215.9-10+1e-6 || hi.Y > 279.4-10+1e-6 || lo.X < 10-1e-6 || lo.Y < 10-1e-6 {
			t.Errorf("sheet %d spills past the margins: %v..%v", s.Sheet, lo, hi)
		}
		for i := range s.Paths {
			for j := i + 1; j < len(s.Paths); j++ {
				a1, a2 := sheetBounds(s.Paths[i : i+1])
				b1, b2 := sheetBounds(s.Paths[j : j+1])
				if a1.X < b2.X && b1.X < a2.X && a1.Y < b2.Y && b1.Y < a2.Y {
					t.Fatalf("pieces overlap on sheet %d", s.Sheet)
				}
			}
		}
	}
	if total != 40 {
		t.Errorf("pieces on sheets = %d, want 40", total)
	}
}

func TestOversizePieceIsReportedNotLost(t *testing.T) {
	d := &Design{Paths: []Path{rect(0, 0, 0, 900, 900, red)}}
	d.Analyze()
	sheets := PlanExport(d, matLetter)
	if len(sheets) != 1 || sheets[0].Oversize != 1 || len(sheets[0].Paths) != 1 {
		t.Errorf("sheets=%d oversize=%d", len(sheets), sheets[0].Oversize)
	}
}

// Without Arrange, positions are kept (only shifted to the margin).
func TestNoArrangeKeepsRelativePositions(t *testing.T) {
	d := &Design{Paths: []Path{rect(0, 100, 100, 10, 10, red), rect(1, 300, 100, 10, 10, red)}}
	d.Analyze()
	sheets := PlanExport(d, ExportOptions{Margin: 5})
	lo, hi := sheetBounds(sheets[0].Paths)
	if lo.X != 5 || lo.Y != 5 || hi.X-lo.X != 210 {
		t.Errorf("bounds %v..%v", lo, hi)
	}
}

func TestWriteSheetsNamesAndPage(t *testing.T) {
	d := &Design{Paths: []Path{rect(0, 0, 0, 10, 10, red), rect(1, 50, 0, 10, 10, blue)}}
	d.Analyze()
	d.Assign([]int{0}, Material{"Red cardstock", red})
	d.Assign([]int{1}, Material{"Blue vinyl", blue})
	sheets := PlanExport(d, matLetter)
	dir := t.TempDir()

	files, err := WriteSheets(dir, "card", "svg", sheets, matLetter)
	if err != nil || len(files) != 2 {
		t.Fatalf("files %v err %v", files, err)
	}
	if filepath.Base(files[0]) != "card_01_Red-cardstock.svg" || filepath.Base(files[1]) != "card_02_Blue-vinyl.svg" {
		t.Errorf("names: %v", files)
	}
	b, _ := os.ReadFile(files[0])
	if !strings.Contains(string(b), `width="215.900mm" height="279.400mm" viewBox="0.000 0.000 215.900 279.400"`) {
		t.Errorf("svg page header wrong:\n%.200s", b)
	}

	dxf, err := WriteSheets(dir, "card", "dxf", sheets, matLetter)
	if err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(dxf[0])
	// Top-left piece at y=10 (design) is 279.4-10 = 269.4 up the page in DXF.
	if !strings.Contains(string(b), "269.4000") {
		t.Errorf("dxf not flipped against page height:\n%s", b)
	}
	if _, err := WriteSheets(dir, "x", "pdf", sheets, matLetter); err == nil {
		t.Error("unknown format should error")
	}
}

// A dashed fold line (many separate open dashes) must stay one line when
// packed: same dash spacing, all dashes together, away from other pieces.
func TestArrangeKeepsDashedLineIntact(t *testing.T) {
	d := &Design{}
	for i := 0; i < 12; i++ {
		y := 1000 + float64(i)*5.7 // 1.3mm dashes, 4.4mm gaps
		d.Paths = append(d.Paths, Path{ID: i, Color: red, Points: []Point{{50, y}, {50, y + 1.3}}})
	}
	d.Paths = append(d.Paths, rect(12, 0, 0, 40, 40, red))
	d.Analyze()
	for i := range d.Paths {
		d.Assign([]int{i}, Material{"red", red})
	}
	sheets := PlanExport(d, matLetter)
	var dashes []Path
	for _, p := range sheets[0].Paths {
		if !p.Closed {
			dashes = append(dashes, p)
		}
	}
	if len(dashes) != 12 {
		t.Fatalf("dashes = %d, want 12", len(dashes))
	}
	minY, maxY := math.Inf(1), math.Inf(-1)
	for _, p := range dashes {
		if p.Points[0].X != dashes[0].Points[0].X {
			t.Fatal("dashes no longer share a column: the line was scattered")
		}
		minY, maxY = math.Min(minY, p.Points[0].Y), math.Max(maxY, p.Points[1].Y)
	}
	if want := 11*5.7 + 1.3; math.Abs((maxY-minY)-want) > 1e-6 {
		t.Errorf("line length %.2f, want %.2f (spacing changed)", maxY-minY, want)
	}
}
