package main

import (
	"fmt"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"

	"cut/internal/cutcore"
)

func newTestUI(t *testing.T) (*cutUI, fyne.Window) {
	t.Helper()
	a := test.NewApp()
	t.Cleanup(a.Quit)
	w := a.NewWindow("test")
	u := newCutUI(a, w)
	w.SetContent(u.content())
	w.Resize(fyne.NewSize(1100, 720))
	return u, w
}

// tapPath simulates a left or right click on the middle of a closed piece's
// first-point-to-centroid area by going through the real hit-test mapping.
func tapAt(u *cutUI, p cutcore.Point, secondary bool) {
	x, y := u.view.unitXform().toScreen(p)
	ev := &fyne.PointEvent{Position: fyne.NewPos(float32(x), float32(y))}
	if secondary {
		u.view.TappedSecondary(ev)
	} else {
		u.view.Tapped(ev)
	}
}

func TestClickToAssignAndUnassign(t *testing.T) {
	u, _ := newTestUI(t)
	d := testDesign() // 100x100 card, 20x20 hole, open fold line
	u.setDesign(d, filepath.Join(t.TempDir(), "card.svg"))

	// No material selected yet: a click must not assign anything.
	tapAt(u, cutcore.Point{X: 80, Y: 80}, false)
	if len(d.Unassigned()) != 3 {
		t.Fatal("click without a selected material assigned something")
	}

	u.list.Select(0) // White cardstock
	tapAt(u, cutcore.Point{X: 80, Y: 80}, false)
	if d.Paths[0].Material != "White cardstock" || d.Paths[1].Material != "White cardstock" {
		t.Errorf("card + its hole should be white: %q %q", d.Paths[0].Material, d.Paths[1].Material)
	}
	if d.Paths[2].Material != "" {
		t.Error("fold line should still be unassigned")
	}

	// Clicking the fold line picks the line, not the card under it.
	u.list.Select(4) // Fold / score line
	tapAt(u, cutcore.Point{X: 10, Y: 20}, false)
	if d.Paths[2].Material != "Fold / score line" {
		t.Errorf("fold line material = %q", d.Paths[2].Material)
	}

	tapAt(u, cutcore.Point{X: 80, Y: 80}, true) // right-click the card
	if d.Paths[0].Material != "" || d.Paths[1].Material != "" {
		t.Error("right-click should unassign the piece and its cut-outs")
	}
	if !strings.Contains(u.status.Text, "1 of 3") {
		t.Errorf("status = %q", u.status.Text)
	}
}

func TestInsideCheckboxLimitsAssignment(t *testing.T) {
	u, _ := newTestUI(t)
	d := testDesign()
	u.setDesign(d, filepath.Join(t.TempDir(), "card.svg"))
	u.inside.SetChecked(false)
	u.list.Select(1)
	tapAt(u, cutcore.Point{X: 80, Y: 80}, false)
	if d.Paths[0].Material == "" || d.Paths[1].Material != "" {
		t.Errorf("only the outer outline should be assigned: %q / %q", d.Paths[0].Material, d.Paths[1].Material)
	}
}

func TestPassSummaryAndMaterialPersistence(t *testing.T) {
	u, _ := newTestUI(t)
	d := testDesign()
	u.setDesign(d, filepath.Join(t.TempDir(), "card.svg"))
	u.list.Select(2)
	tapAt(u, cutcore.Point{X: 50, Y: 50}, false) // the hole
	var got string
	for _, r := range u.passRows {
		got += r.Text + "\n"
	}
	if !strings.Contains(got, "Red cardstock – 1 piece") || !strings.Contains(got, "No material yet") {
		t.Errorf("pass rows:\n%s", got)
	}

	u.mats = append(u.mats, cutcore.Material{Name: "Glitter gold", Color: cutcore.Color{R: 212, G: 175, B: 55}})
	u.saveMaterials()
	u2 := newCutUI(u.app, u.win)
	if n := len(u2.mats); n != len(u.mats) || u2.mats[n-1].Name != "Glitter gold" {
		t.Errorf("materials not restored: %+v", u2.mats)
	}
}

// TestSnapshot renders the real sample design in the full window to a PNG when
// CUT_UI_SNAPSHOT is set, so the layout can be inspected without screen capture.
func TestSnapshot(t *testing.T) {
	out := os.Getenv("CUT_UI_SNAPSHOT")
	if out == "" {
		t.Skip("set CUT_UI_SNAPSHOT=/path/out.png")
	}
	u, w := newTestUI(t)
	if err := u.openPath("test/cat_christmas.svg"); err != nil {
		t.Skip("sample not present:", err)
	}
	// Assign the big top-level pieces round-robin, like a user clicking through.
	n := 0
	for i := range u.design.Paths {
		p := &u.design.Paths[i]
		lo, hi := cutcoreBounds(p.Points)
		if p.Closed && p.Depth == 0 && (hi.X-lo.X)*(hi.Y-lo.Y) > 400 {
			u.design.AssignPiece(i, u.mats[n%4], true)
			n++
		}
	}
	u.list.Select(2)
	u.refresh()
	f, err := os.Create(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, w.Canvas().Capture()); err != nil {
		t.Fatal(err)
	}
}

func cutcoreBounds(pts []cutcore.Point) (lo, hi cutcore.Point) {
	d := &cutcore.Design{Paths: []cutcore.Path{{Points: pts}}}
	return d.Bounds()
}

const tinySVG = `<svg xmlns="http://www.w3.org/2000/svg" width="100mm" height="100mm" viewBox="0 0 100 100">
<rect x="0" y="0" width="100" height="100" fill="none" stroke="#000000"/>
<rect x="40" y="40" width="20" height="20" fill="none" stroke="#000000"/>
<rect x="200" y="0" width="30" height="30" fill="none" stroke="#000000"/>
</svg>`

// The reported bug: assignments were lost on reopening, so every outline
// exported as one unassigned group.
func TestAssignmentsSurviveReopen(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "card.svg")
	if err := os.WriteFile(file, []byte(tinySVG), 0o644); err != nil {
		t.Fatal(err)
	}

	u, _ := newTestUI(t)
	if err := u.openPath(file); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(cutcore.SidecarPath(file)); err == nil {
		t.Fatal("merely opening a design must not write a sidecar")
	}
	u.list.Select(0) // White cardstock
	tapAt(u, cutcore.Point{X: 5, Y: 5}, false)
	u.list.Select(3) // Green cardstock
	tapAt(u, cutcore.Point{X: 215, Y: 15}, false)

	u.saveNow() // clicking only marks the design changed; Save writes it
	// "Close and reopen": a brand-new UI on the same preferences.
	u2 := newCutUI(u.app, u.win)
	if err := u2.openPath(file); err != nil {
		t.Fatal(err)
	}
	if got := len(u2.design.Unassigned()); got != 0 {
		t.Fatalf("after reopen %d outlines are unassigned, want 0", got)
	}
	if !strings.Contains(u2.status.Text, "Restored 3") {
		t.Errorf("status = %q, want a 'Restored 3' note", u2.status.Text)
	}
	files, err := cutcore.WriteGroupFiles(t.TempDir(), "card", "svg", cutcore.Sequence(u2.design), 5)
	if err != nil || len(files) != 2 {
		t.Fatalf("export after reopen: %d files, err %v; want 2 (white, green)", len(files), err)
	}

	// Clearing assignments is saved too.
	u2.list.Select(0)
	tapAt(u2, cutcore.Point{X: 5, Y: 5}, true)
	u2.saveNow()
	u3 := newCutUI(u.app, u.win)
	_ = u3.openPath(file)
	// Right-click cleared the card and its cut-out; only the green piece remains.
	if got := len(u3.design.Unassigned()); got != 2 {
		t.Errorf("after un-assigning the card, %d unassigned on reopen, want 2 (card + hole)", got)
	}
}

// A material that exists only in the sidecar (a different machine, or one the
// user deleted) is brought back rather than dropping the assignment.
func TestSidecarMaterialMissingFromListIsAdded(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "card.svg")
	_ = os.WriteFile(file, []byte(tinySVG), 0o644)
	u, _ := newTestUI(t)
	u.mats = append(u.mats, cutcore.Material{Name: "Glitter gold", Color: cutcore.Color{R: 212, G: 175, B: 55}})
	_ = u.openPath(file)
	u.list.Select(len(u.mats) - 1)
	tapAt(u, cutcore.Point{X: 215, Y: 15}, false)
	u.saveNow()

	u2 := newCutUI(u.app, u.win)
	u2.mats = defaultMaterials() // fresh list without "Glitter gold"
	_ = u2.openPath(file)
	if u2.materialByName("Glitter gold") < 0 || u2.design.Paths[2].Material != "Glitter gold" {
		t.Errorf("missing material not restored: %+v / %q", u2.mats, u2.design.Paths[2].Material)
	}
}

func TestExportFormatIsRemembered(t *testing.T) {
	u, _ := newTestUI(t)
	if got := u.loadExportPrefs(); got.Format != 0 || !got.Arrange || got.Margin != "10" || got.Gap != "5" {
		t.Fatalf("defaults = %+v", got)
	}
	u.saveExportPrefs(exportPrefs{Format: 1, Arrange: false, Mat: 2, Margin: "8", Gap: "3"})
	u2 := newCutUI(u.app, u.win) // a later session
	got := u2.loadExportPrefs()
	if got.Format != 1 || got.Arrange || got.Mat != 2 || got.Margin != "8" || got.Gap != "3" {
		t.Errorf("not remembered: %+v", got)
	}
	// A stale/corrupt index must fall back, not index out of range.
	u.app.Preferences().SetInt(prefExportFormat, 9)
	u.app.Preferences().SetInt(prefExportMat, -3)
	if got := u.loadExportPrefs(); got.Format != 0 || got.Mat != 0 {
		t.Errorf("out-of-range prefs not clamped: %+v", got)
	}
}

func TestWriteExportArrangedFiles(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "card.svg")
	_ = os.WriteFile(file, []byte(tinySVG), 0o644)
	u, _ := newTestUI(t)
	_ = u.openPath(file)
	u.list.Select(0)
	tapAt(u, cutcore.Point{X: 5, Y: 5}, false)
	u.list.Select(3)
	tapAt(u, cutcore.Point{X: 215, Y: 15}, false)

	out := t.TempDir()
	u.writeExport(out, "svg", cutcore.ExportOptions{Arrange: true, MatW: 215.9, MatH: 279.4, Margin: 10, Gap: 5})
	entries, _ := os.ReadDir(out)
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if len(names) != 2 || !strings.HasPrefix(names[0], "card_01_White") || !strings.HasPrefix(names[1], "card_02_Green") {
		t.Errorf("files = %v", names)
	}
}

// TestSheetSnapshot lays out the real sample on mats and draws each sheet to a
// PNG in the directory given by CUT_SHEET_SNAPSHOT.
func TestSheetSnapshot(t *testing.T) {
	out := os.Getenv("CUT_SHEET_SNAPSHOT")
	if out == "" {
		t.Skip("set CUT_SHEET_SNAPSHOT=/dir")
	}
	u, _ := newTestUI(t)
	if err := u.openPath("test/cat_christmas.svg"); err != nil {
		t.Skip("sample not present:", err)
	}
	n := 0
	for i := range u.design.Paths {
		p := &u.design.Paths[i]
		lo, hi := cutcoreBounds(p.Points)
		if p.Closed && p.Depth == 0 && (hi.X-lo.X)*(hi.Y-lo.Y) > 400 {
			u.design.AssignPiece(i, u.mats[n%4], true)
			n++
		}
	}
	opt := cutcore.ExportOptions{Arrange: true, MatW: 215.9, MatH: 279.4, Margin: 10, Gap: 5}
	for _, s := range cutcore.PlanExport(u.design, opt) {
		d := &cutcore.Design{Paths: s.Paths}
		for i := range d.Paths {
			d.Paths[i].ID = i
		}
		d.Analyze()
		const sc = 2.0
		img := renderDesign(d, int(opt.MatW*sc), int(opt.MatH*sc), viewXform{scale: sc}, color.White, nil)
		name := fmt.Sprintf("sheet_%02d_%d.png", s.PassIndex, s.Sheet)
		f, _ := os.Create(filepath.Join(out, name))
		_ = png.Encode(f, img)
		f.Close()
		t.Logf("%s: %q, %d outlines, oversize %d", name, s.Name, len(s.Paths), s.Oversize)
	}
}

// The confusing "unassigned #000000 – 21 outlines" is a dashed fold line; the
// pass list must say so, and selecting the row must highlight all of it.
func TestPassRowsDescribeDashedLineAndHighlightOnSelect(t *testing.T) {
	u, _ := newTestUI(t)
	d := &cutcore.Design{Paths: []cutcore.Path{sq(0, 0, 0, 100, 100)}}
	for i := 0; i < 20; i++ { // dashed fold line, 1.3mm dashes every 5.7mm
		y := 10 + float64(i)*5.7
		d.Paths = append(d.Paths, cutcore.Path{ID: i + 1, Points: []cutcore.Point{{X: 50, Y: y}, {X: 50, Y: y + 1.3}}})
	}
	d.Analyze()
	u.setDesign(d, filepath.Join(t.TempDir(), "x.svg"))
	u.list.Select(0)
	tapAt(u, cutcore.Point{X: 90, Y: 90}, false) // assign the piece

	if len(u.passRows) != 2 {
		t.Fatalf("rows = %d, want 2", len(u.passRows))
	}
	if got := u.passRows[1].Text; !strings.Contains(got, "No material yet") || !strings.Contains(got, "1 dashed line (20 dashes)") {
		t.Errorf("row 2 = %q", got)
	}
	u.passList.Select(1)
	if len(u.view.highlight) != 20 {
		t.Errorf("highlighted %d outlines, want all 20 dashes", len(u.view.highlight))
	}
	u.passList.Unselect(1)
	if len(u.view.highlight) != 0 {
		t.Error("deselecting the pass should clear the highlight")
	}
}

func TestZoomToFramesTheSelection(t *testing.T) {
	u, _ := newTestUI(t)
	d := testDesign()
	u.setDesign(d, filepath.Join(t.TempDir(), "x.svg"))
	before := u.view.zoom
	u.view.ZoomTo([]int{1}) // the 20x20 hole inside a 100x100 card
	if u.view.zoom <= before*2 {
		t.Errorf("zoom %v barely changed from %v", u.view.zoom, before)
	}
	// The hole's centre must land at the middle of the view.
	x, y := u.view.unitXform().toScreen(cutcore.Point{X: 50, Y: 50})
	s := u.view.Size()
	if abs32(float32(x)-s.Width/2) > 1 || abs32(float32(y)-s.Height/2) > 1 {
		t.Errorf("selection centre at (%.1f,%.1f), want (%.1f,%.1f)", x, y, s.Width/2, s.Height/2)
	}
	u.view.Fit()
	if u.view.zoom != 1 {
		t.Error("Fit should reset the zoom")
	}
}

func abs32(f float32) float32 {
	if f < 0 {
		return -f
	}
	return f
}

// TestPassSelectSnapshot shows the real sample with its unassigned pass
// selected (CUT_PASS_SNAPSHOT=/path.png). It works on a copy in a temp dir so
// the user's saved assignments next to the original are untouched.
func TestPassSelectSnapshot(t *testing.T) {
	out := os.Getenv("CUT_PASS_SNAPSHOT")
	if out == "" {
		t.Skip("set CUT_PASS_SNAPSHOT=/path.png")
	}
	src, err := os.ReadFile("test/cat_christmas.svg")
	if err != nil {
		t.Skip("sample not present")
	}
	file := filepath.Join(t.TempDir(), "cat.svg")
	_ = os.WriteFile(file, src, 0o644)
	u, w := newTestUI(t)
	_ = u.openPath(file)
	n := 0
	for i := range u.design.Paths {
		p := &u.design.Paths[i]
		lo, hi := cutcoreBounds(p.Points)
		if p.Closed && p.Depth == 0 && (hi.X-lo.X)*(hi.Y-lo.Y) > 400 {
			u.design.AssignPiece(i, u.mats[n%4], true)
			n++
		}
	}
	u.refresh()
	for i, r := range u.passRows {
		t.Log(r.Text)
		if strings.Contains(r.Text, "No material yet") {
			u.passList.Select(i)
		}
	}
	f, _ := os.Create(out)
	defer f.Close()
	_ = png.Encode(f, w.Canvas().Capture())
}

// ── Undo, unsaved changes ────────────────────────────────────────────────────

func openTiny(t *testing.T) (*cutUI, string) {
	t.Helper()
	file := filepath.Join(t.TempDir(), "card.svg")
	if err := os.WriteFile(file, []byte(tinySVG), 0o644); err != nil {
		t.Fatal(err)
	}
	u, _ := newTestUI(t)
	if err := u.openPath(file); err != nil {
		t.Fatal(err)
	}
	return u, file
}

func TestClickingMarksUnsavedAndWritesNothing(t *testing.T) {
	u, file := openTiny(t)
	if u.dirty {
		t.Fatal("a freshly opened design is not changed")
	}
	u.list.Select(0)
	tapAt(u, cutcore.Point{X: 5, Y: 5}, false)
	if !u.dirty || !strings.HasSuffix(u.win.Title(), "*") {
		t.Errorf("dirty=%v title=%q, want unsaved marker", u.dirty, u.win.Title())
	}
	if _, err := os.Stat(cutcore.SidecarPath(file)); err == nil {
		t.Error("a click must not write the sidecar by itself")
	}
	u.saveNow()
	if u.dirty || strings.HasSuffix(u.win.Title(), "*") {
		t.Errorf("after Save: dirty=%v title=%q", u.dirty, u.win.Title())
	}
	if _, err := os.Stat(cutcore.SidecarPath(file)); err != nil {
		t.Errorf("Save should write the sidecar: %v", err)
	}
}

func TestUndoRedoAssignments(t *testing.T) {
	u, _ := openTiny(t)
	un0 := len(u.design.Unassigned())
	u.list.Select(0)
	tapAt(u, cutcore.Point{X: 5, Y: 5}, false)
	after1 := len(u.design.Unassigned())
	u.list.Select(3)
	tapAt(u, cutcore.Point{X: 215, Y: 15}, false)
	after2 := len(u.design.Unassigned())
	if !(after1 < un0 && after2 < after1) {
		t.Fatalf("setup: unassigned %d -> %d -> %d", un0, after1, after2)
	}
	u.undoAssign()
	if got := len(u.design.Unassigned()); got != after1 {
		t.Errorf("after one undo %d unassigned, want %d", got, after1)
	}
	u.undoAssign()
	if got := len(u.design.Unassigned()); got != un0 {
		t.Errorf("after two undos %d unassigned, want %d", got, un0)
	}
	if u.dirty {
		t.Error("undoing back to the opened state leaves nothing unsaved")
	}
	u.redoAssign()
	u.redoAssign()
	if got := len(u.design.Unassigned()); got != after2 {
		t.Errorf("after redo %d unassigned, want %d", got, after2)
	}
	if !u.dirty {
		t.Error("redo changes the design again")
	}
	u.undoAssign()
	u.list.Select(0)
	tapAt(u, cutcore.Point{X: 5, Y: 5}, false) // a new change drops the redo history
	u.redoAssign()
	if got := len(u.design.Unassigned()); got == after2 {
		t.Error("redo after a new change must do nothing")
	}
}

func TestUndoUndoesRightClickRemoval(t *testing.T) {
	u, _ := openTiny(t)
	u.list.Select(0)
	tapAt(u, cutcore.Point{X: 5, Y: 5}, false)
	assigned := len(u.design.Unassigned())
	tapAt(u, cutcore.Point{X: 5, Y: 5}, true)
	if len(u.design.Unassigned()) == assigned {
		t.Fatal("setup: right-click should have cleared it")
	}
	u.undoAssign()
	if got := len(u.design.Unassigned()); got != assigned {
		t.Errorf("undo of a removal: %d unassigned, want %d", got, assigned)
	}
}

func TestConfirmDiscardOnlyAsksWhenUnsaved(t *testing.T) {
	u, file := openTiny(t)
	ran := 0
	u.confirmDiscard(func() { ran++ })
	if ran != 1 {
		t.Fatal("nothing unsaved: continue straight away")
	}
	u.list.Select(0)
	tapAt(u, cutcore.Point{X: 5, Y: 5}, false)
	u.confirmDiscard(func() { ran++ })
	if ran != 1 {
		t.Fatal("unsaved changes: must wait for an answer")
	}
	// Don't save: carry on, nothing written, no longer asks.
	u.finishDiscard(false, func() { ran++ })
	if ran != 2 || u.dirty {
		t.Errorf("Don't save: ran=%d dirty=%v", ran, u.dirty)
	}
	if _, err := os.Stat(cutcore.SidecarPath(file)); err == nil {
		t.Error("Don't save must not write the sidecar")
	}
	// Save: writes, then carries on.
	tapAt(u, cutcore.Point{X: 215, Y: 15}, false)
	u.finishDiscard(true, func() { ran++ })
	if ran != 3 {
		t.Errorf("Save: ran=%d", ran)
	}
	if _, err := os.Stat(cutcore.SidecarPath(file)); err != nil {
		t.Errorf("Save must write the sidecar: %v", err)
	}
}

func TestEditingAMaterialClearsUndoButStaysUnsaved(t *testing.T) {
	u, _ := openTiny(t)
	u.list.Select(0)
	tapAt(u, cutcore.Point{X: 5, Y: 5}, false)
	u.resetUndo()
	u.commit()
	u.undoAssign()
	if !u.dirty {
		t.Error("after a material edit there is no saved state to undo back to")
	}
}

// A click that assigns must not leave the red "you clicked here" wash on the piece,
// or the new color looks wrong and the click looks like it did nothing.
func TestAssigningClearsClickHighlight(t *testing.T) {
	u, _ := openTiny(t)
	tapAt(u, cutcore.Point{X: 5, Y: 5}, false) // no material chosen: highlight only
	if len(u.view.highlight) == 0 {
		t.Fatal("with no material chosen, the click should highlight the piece")
	}
	u.list.Select(0)
	tapAt(u, cutcore.Point{X: 5, Y: 5}, false)
	if len(u.view.highlight) != 0 {
		t.Error("highlight left on an assigned piece tints its color")
	}
	tapAt(u, cutcore.Point{X: 5, Y: 5}, true) // right-click clears
	if len(u.view.highlight) != 0 {
		t.Error("highlight left after clearing a material")
	}
}

// Selecting a pass zooms only when its pieces are a small part of the view, and
// leaving the pass puts the view back.
func TestPassSelectionZoomsOnlyWhenUsefulAndRestores(t *testing.T) {
	u, _ := openTiny(t)
	u.view.Resize(fyne.NewSize(800, 600))
	u.list.Select(0)
	u.assignRemaining() // everything in one pass: it already fills the view
	if len(u.passRows) != 1 {
		t.Fatalf("passes = %d, want 1", len(u.passRows))
	}
	z0 := u.view.zoom
	u.passList.Select(0)
	if u.view.zoom != z0 {
		t.Errorf("a pass that fills the view must not zoom: %v -> %v", z0, u.view.zoom)
	}

	// One small piece is worth zooming to; leaving puts the view back.
	small := 0
	for i, p := range u.design.Paths {
		lo, hi := cutcoreBounds(p.Points)
		lo0, hi0 := cutcoreBounds(u.design.Paths[small].Points)
		if (hi.X-lo.X)*(hi.Y-lo.Y) < (hi0.X-lo0.X)*(hi0.Y-lo0.Y) {
			small = i
		}
	}
	u.view.ZoomTo([]int{small})
	if u.view.zoom <= z0*zoomWorthwhile {
		t.Fatalf("zoom to the smallest piece should zoom in: %v", u.view.zoom)
	}
	u.view.RestoreView()
	if u.view.zoom != z0 {
		t.Errorf("view not restored: %v, want %v", u.view.zoom, z0)
	}

	// A manual zoom after a pass zoom is not overridden.
	u.view.ZoomTo([]int{small})
	u.view.Scrolled(&fyne.ScrollEvent{Scrolled: fyne.NewDelta(0, 10)})
	z2 := u.view.zoom
	u.view.RestoreView()
	if u.view.zoom != z2 {
		t.Error("RestoreView must not undo the user's own zoom")
	}
}

// Clicking, scrolling or dragging the canvas with no design open (a blank start, or
// after a trace closed the old design) must do nothing rather than crash.
func TestEmptyCanvasIgnoresMouse(t *testing.T) {
	u, _ := newTestUI(t)
	u.view.Resize(fyne.NewSize(800, 600))
	pos := fyne.NewPos(100, 100)
	u.view.Tapped(&fyne.PointEvent{Position: pos})
	u.view.TappedSecondary(&fyne.PointEvent{Position: pos})
	u.view.Scrolled(&fyne.ScrollEvent{PointEvent: fyne.PointEvent{Position: pos}, Scrolled: fyne.NewDelta(0, 5)})
	u.view.Dragged(&fyne.DragEvent{PointEvent: fyne.PointEvent{Position: pos}, Dragged: fyne.NewDelta(3, 3)})
	u.view.ZoomTo([]int{0})
	u.view.Fit()
	u.view.Refresh()

	// And after a design was open and then closed (what a trace does).
	u2, file := openTiny(t)
	_ = file
	u2.view.Resize(fyne.NewSize(800, 600))
	u2.closeDesign()
	u2.view.Tapped(&fyne.PointEvent{Position: pos})
	u2.view.TappedSecondary(&fyne.PointEvent{Position: pos})
	u2.view.Refresh()
}

func TestNilDesignBoundsIsEmptyNotACrash(t *testing.T) {
	var d *cutcore.Design
	lo, hi := d.Bounds()
	if !math.IsInf(lo.X, 1) || !math.IsInf(hi.X, -1) {
		t.Errorf("nil design bounds = %v..%v, want an empty (infinite) box", lo, hi)
	}
}
