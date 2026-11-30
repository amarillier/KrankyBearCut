package cutcore

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func rect(id int, x, y, w, h float64, c Color) Path {
	return Path{ID: id, Closed: true, Color: c, Points: []Point{{x, y}, {x + w, y}, {x + w, y + h}, {x, y + h}}}
}

var red, blue = Color{255, 0, 0}, Color{0, 0, 255}

func TestAnalyzeNesting(t *testing.T) {
	d := &Design{Paths: []Path{
		rect(0, 0, 0, 100, 100, red),
		rect(1, 10, 10, 50, 50, red),
		rect(2, 20, 20, 10, 10, red),
		rect(3, 200, 200, 10, 10, red),
	}}
	d.Analyze()
	wantDepth := []int{0, 1, 2, 0}
	wantParent := []int{-1, 0, 1, -1}
	for i := range d.Paths {
		if d.Paths[i].Depth != wantDepth[i] || d.Paths[i].Parent != wantParent[i] {
			t.Errorf("path %d: depth %d parent %d, want %d %d", i,
				d.Paths[i].Depth, d.Paths[i].Parent, wantDepth[i], wantParent[i])
		}
	}
}

func TestSequenceInnerBeforeOuter(t *testing.T) {
	// The outer rect is nearest to the origin, but must still be cut last.
	d := &Design{Paths: []Path{
		rect(0, 0, 0, 100, 100, red),
		rect(1, 40, 40, 10, 10, red),
	}}
	d.Analyze()
	order := Sequence(d)
	if order[0].ID != 1 || order[1].ID != 0 {
		t.Fatalf("order = %d,%d; want inner(1) then outer(0)", order[0].ID, order[1].ID)
	}
}

func TestSequenceGroupsByColor(t *testing.T) {
	d := &Design{Paths: []Path{
		rect(0, 0, 0, 10, 10, red),
		rect(1, 50, 0, 10, 10, blue),
		rect(2, 100, 0, 10, 10, red),
	}}
	d.Analyze()
	order := Sequence(d)
	got := []int{order[0].ID, order[1].ID, order[2].ID}
	if got[0] != 0 || got[1] != 2 || got[2] != 1 {
		t.Fatalf("order = %v; want both reds before the blue [0 2 1]", got)
	}
}

func TestSequenceReversesOpenPath(t *testing.T) {
	d := &Design{Paths: []Path{{ID: 0, Color: red, Points: []Point{{100, 0}, {10, 0}}}}}
	d.Analyze()
	order := Sequence(d)
	if order[0].Points[0].X != 10 {
		t.Fatalf("open path should start at nearest end, got %v", order[0].Points[0])
	}
}

func TestSequenceBeatsInputOrderTravel(t *testing.T) {
	d := &Design{Paths: []Path{
		rect(0, 0, 0, 5, 5, red),
		rect(1, 500, 0, 5, 5, red),
		rect(2, 10, 0, 5, 5, red),
		rect(3, 490, 0, 5, 5, red),
	}}
	d.Analyze()
	if opt, raw := TravelDistance(Sequence(d)), TravelDistance(d.Paths); opt >= raw {
		t.Fatalf("sequenced travel %.1f not less than input-order %.1f", opt, raw)
	}
}

func TestExports(t *testing.T) {
	d := &Design{Paths: []Path{rect(0, 0, 0, 10, 20, red)}}
	d.Analyze()
	order := Sequence(d)

	var dxf, svg, csv bytes.Buffer
	if err := WriteDXF(&dxf, order); err != nil {
		t.Fatal(err)
	}
	if err := WriteSVG(&svg, order); err != nil {
		t.Fatal(err)
	}
	if err := WriteCutList(&csv, order); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"LWPOLYLINE", "CFF0000", "$INSUNITS", "EOF"} {
		if !strings.Contains(dxf.String(), want) {
			t.Errorf("DXF missing %q", want)
		}
	}
	if !strings.Contains(dxf.String(), "-20.0000") {
		t.Error("DXF should flip Y")
	}
	if !strings.Contains(svg.String(), `stroke="#ff0000"`) || !strings.Contains(svg.String(), "Z") {
		t.Error("SVG missing stroke or closed path")
	}
	if !strings.Contains(csv.String(), "1,#ff0000") {
		t.Errorf("unexpected cut list:\n%s", csv.String())
	}
}

func TestAssignPieceAndPasses(t *testing.T) {
	d := &Design{Paths: []Path{
		rect(0, 0, 0, 100, 100, red),  // card front
		rect(1, 10, 10, 10, 10, red),  // hole in it
		rect(2, 200, 0, 50, 50, red),  // separate piece
		rect(3, 210, 10, 10, 10, red), // detail on it
	}}
	d.Analyze()
	white := Material{"pearl white", Color{240, 240, 240}}
	green := Material{"green cardstock", Color{0, 160, 0}}
	d.AssignPiece(0, white, true)
	d.AssignPiece(2, green, false)
	if d.Paths[1].Material != "pearl white" {
		t.Error("hole should follow its piece")
	}
	if d.Paths[3].Material != "" {
		t.Error("withInside=false must leave inner shapes alone")
	}
	if got := d.Unassigned(); len(got) != 1 || got[0] != 3 {
		t.Errorf("unassigned = %v, want [3]", got)
	}
	if id := d.PieceAt(Point{15, 15}); id != 1 {
		t.Errorf("PieceAt hole = %d, want 1", id)
	}
	if id := d.PieceAt(Point{50, 50}); id != 0 {
		t.Errorf("PieceAt card = %d, want 0", id)
	}
	if id := d.PieceAt(Point{999, 999}); id != -1 {
		t.Errorf("PieceAt outside = %d, want -1", id)
	}

	// Two materials with the SAME color must still be separate passes.
	d.Assign([]int{3}, Material{"green vinyl", green.Color})
	groups := SplitByColor(Sequence(d))
	if len(groups) != 3 {
		t.Fatalf("passes = %d, want 3 (pearl white, green cardstock, green vinyl)", len(groups))
	}
	files, err := WriteGroupFiles(t.TempDir(), "card", "svg", Sequence(d), 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 3 || !strings.Contains(files[0], "pearl-white") {
		t.Errorf("files = %v", files)
	}
}

func TestNearestOpen(t *testing.T) {
	d := &Design{Paths: []Path{
		rect(0, 0, 0, 100, 100, red),
		{ID: 1, Color: red, Points: []Point{{50, 10}, {50, 20}}},
	}}
	d.Analyze()
	if id := d.NearestOpen(Point{51, 15}, 2); id != 1 {
		t.Errorf("NearestOpen = %d, want the fold line (1)", id)
	}
	if id := d.NearestOpen(Point{80, 80}, 2); id != -1 {
		t.Errorf("NearestOpen far away = %d, want -1", id)
	}
	if id := d.NearestOpen(Point{0, 50}, 2); id != -1 {
		t.Errorf("closed outlines must not match, got %d", id)
	}
}

func TestUnassignRestoresImportColor(t *testing.T) {
	d := &Design{Paths: []Path{rect(0, 0, 0, 10, 10, blue)}}
	d.Analyze()
	d.Assign([]int{0}, Material{"x", Color{1, 2, 3}})
	// Re-assigning must not overwrite the remembered original.
	d.Assign([]int{0}, Material{"y", Color{4, 5, 6}})
	d.Unassign([]int{0})
	if p := d.Paths[0]; p.Material != "" || p.Color != blue {
		t.Fatalf("after Unassign: material %q color %v, want none/%v", p.Material, p.Color, blue)
	}
}

func TestAssignPieceLeavesOpenLinesAlone(t *testing.T) {
	d := &Design{Paths: []Path{
		rect(0, 0, 0, 100, 100, red),
		{ID: 1, Color: red, Points: []Point{{50, 10}, {50, 20}}}, // fold line inside the card
	}}
	d.Analyze()
	d.AssignPiece(0, Material{"card", blue}, true)
	if d.Paths[1].Material != "" {
		t.Error("a fold line inside a piece must not be swept up with it")
	}
}

func TestSidecarRoundTrip(t *testing.T) {
	mk := func() *Design {
		d := &Design{Paths: []Path{
			rect(0, 0, 0, 100, 100, red),
			rect(1, 10, 10, 10, 10, red),
			rect(2, 200, 0, 50, 50, red),
		}}
		d.Analyze()
		return d
	}
	white := Material{"pearl white", Color{240, 240, 240}}
	green := Material{"green", Color{0, 160, 0}}

	d := mk()
	d.AssignPiece(0, white, true)
	d.Assign([]int{2}, green)
	snap := d.Snapshot([]Material{white, green, {"unused", Color{1, 1, 1}}})
	if len(snap.Paths) != 3 || len(snap.Materials) != 2 {
		t.Fatalf("snapshot: %d paths, %d materials (unused material must not be stored)", len(snap.Paths), len(snap.Materials))
	}

	file := filepath.Join(t.TempDir(), "card.svg")
	if err := SaveSidecar(file, snap); err != nil {
		t.Fatal(err)
	}
	got, ok := LoadSidecar(file)
	if !ok {
		t.Fatal("sidecar not found")
	}
	resolve := func(name string) (Material, bool) {
		for _, m := range got.Materials {
			if m.Name == name {
				return m, true
			}
		}
		return Material{}, false
	}
	d2 := mk()
	if r, miss := d2.Restore(got, resolve); r != 3 || miss != 0 {
		t.Fatalf("restored %d missed %d, want 3/0", r, miss)
	}
	if d2.Paths[1].Material != "pearl white" || d2.Paths[2].Material != "green" {
		t.Errorf("materials: %q %q", d2.Paths[1].Material, d2.Paths[2].Material)
	}

	// A design whose outlines were reordered still matches by fingerprint;
	// one that changed shape does not get wrong assignments.
	d3 := &Design{Paths: []Path{rect(0, 200, 0, 50, 50, red), rect(1, 0, 0, 99, 99, red)}}
	d3.Analyze()
	r, miss := d3.Restore(got, resolve)
	if d3.Paths[0].Material != "green" || d3.Paths[1].Material != "" || r != 1 || miss != 2 {
		t.Errorf("reordered/changed: restored %d missed %d, materials %q %q", r, miss, d3.Paths[0].Material, d3.Paths[1].Material)
	}
}

func TestSidecarNotCreatedWhenNothingAssigned(t *testing.T) {
	file := filepath.Join(t.TempDir(), "plain.svg")
	if err := SaveSidecar(file, SavedAssignments{Version: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(SidecarPath(file)); err == nil {
		t.Error("an unassigned design must not get a sidecar")
	}
	// ...but once one exists, clearing all assignments must update it.
	d := &Design{Paths: []Path{rect(0, 0, 0, 10, 10, red)}}
	d.Analyze()
	d.Assign([]int{0}, Material{"a", blue})
	_ = SaveSidecar(file, d.Snapshot([]Material{{"a", blue}}))
	d.Unassign([]int{0})
	_ = SaveSidecar(file, d.Snapshot(nil))
	if s, _ := LoadSidecar(file); len(s.Paths) != 0 {
		t.Errorf("cleared assignments still in sidecar: %+v", s.Paths)
	}
}

// Clicking one dash of a dashed fold line selects the whole line, and never a
// separate line elsewhere.
func TestAssignPieceOnDashSelectsWholeDashedLine(t *testing.T) {
	d := &Design{}
	for i := 0; i < 6; i++ { // a dashed line: 1.3mm dashes, 4.4mm gaps
		y := float64(i) * 5.7
		d.Paths = append(d.Paths, Path{ID: i, Color: red, Points: []Point{{0, y}, {0, y + 1.3}}})
	}
	d.Paths = append(d.Paths, Path{ID: 6, Color: red, Points: []Point{{500, 0}, {500, 1.3}}}) // far away
	d.Analyze()
	d.AssignPiece(2, Material{"score", blue}, true)
	for i := 0; i < 6; i++ {
		if d.Paths[i].Material != "score" {
			t.Errorf("dash %d not assigned with its line", i)
		}
	}
	if d.Paths[6].Material != "" {
		t.Error("an unrelated line far away must not be swept in")
	}
	d.UnassignPiece(5, true)
	if got := len(d.Unassigned()); got != 7 {
		t.Errorf("unassigning one dash should clear the whole line, %d unassigned", got)
	}
}
