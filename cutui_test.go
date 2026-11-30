package main

import (
	"image/png"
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
	got := u.passSummary()
	if !strings.Contains(got, "Red cardstock – 1 outlines") || !strings.Contains(got, "Unassigned") {
		t.Errorf("pass summary:\n%s", got)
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

	u2 := newCutUI(u.app, u.win)
	u2.mats = defaultMaterials() // fresh list without "Glitter gold"
	_ = u2.openPath(file)
	if u2.materialByName("Glitter gold") < 0 || u2.design.Paths[2].Material != "Glitter gold" {
		t.Errorf("missing material not restored: %+v / %q", u2.mats, u2.design.Paths[2].Material)
	}
}
