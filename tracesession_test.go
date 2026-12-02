package main

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"cut/internal/cutcore"
)

// tracedDesignOnDisk makes a picture and a traced design from it the way Create design
// does: shapes clicked, the SVG written, then the trace session saved beside it.
func tracedDesignOnDisk(t *testing.T) (u *cutUI, picture, design string, tw *traceUI) {
	t.Helper()
	dir := t.TempDir()
	picture = filepath.Join(dir, "pic.png")
	f, _ := os.Create(picture)
	if err := png.Encode(f, tracePicture()); err != nil {
		t.Fatal(err)
	}
	f.Close()

	u, _ = newTestUI(t)
	u.showTraceWindow(picture, tracePicture(), 0.5)
	tw = u.traceWin
	tw.blur.SetValue(0)
	tw.tol.SetValue(40)
	tw.tapped(20, 30)   // star
	tw.tapped(150, 130) // body
	tw.regions[1].Name = "Body"
	tw.sel = -1

	var paths []cutcore.Path
	for _, r := range tw.regions {
		paths = append(paths, tw.tracePaths(r)...)
	}
	design = filepath.Join(dir, "pic_traced.svg")
	fo, _ := os.Create(design)
	if err := cutcore.WriteSVGPage(fo, paths, 100, 80); err != nil {
		t.Fatal(err)
	}
	fo.Close()
	if err := tw.finishDesignFiles(design); err != nil {
		t.Fatal(err)
	}
	return u, picture, design, tw
}

func TestTraceSessionRoundTripRestoresEveryShapeAndSetting(t *testing.T) {
	u, _, design, tw := tracedDesignOnDisk(t)
	want := tw.session()
	if len(want.Regions) != 2 {
		t.Fatalf("setup: %d shapes", len(want.Regions))
	}
	got, ok := loadTraceSession(design)
	if !ok {
		t.Fatal("session file not saved beside the design")
	}
	if got.WidthMM != 100 || got.Tolerance != 40 || got.Blur != 0 || len(got.Regions) != 2 {
		t.Errorf("loaded session = %+v", got)
	}

	// Reopen it in a fresh window and compare shape by shape.
	u.showTraceWindowWith(got.Picture, tracePicture(), got.WidthMM/200, &got, design)
	re := u.traceWin
	if len(re.regions) != 2 {
		t.Fatalf("restored %d shapes, want 2", len(re.regions))
	}
	for i, r := range re.regions {
		o := tw.regions[i]
		if r.Name != o.Name || r.Add != o.Add || r.Mask.Count() != o.Mask.Count() || r.pieces != o.pieces {
			t.Errorf("shape %d differs after reopen: %q %v %d px %d pieces, was %q %v %d px %d pieces",
				i, r.Name, r.Add, r.Mask.Count(), r.pieces, o.Name, o.Add, o.Mask.Count(), o.pieces)
		}
	}
	if re.tol.Value != 40 || re.blur.Value != 0 {
		t.Errorf("sliders not restored: tol %v blur %v", re.tol.Value, re.blur.Value)
	}
}

func TestEditTraceReopensTheWindowForTheOpenDesign(t *testing.T) {
	u, _, design, _ := tracedDesignOnDisk(t)
	u.traceWin.force = true
	u.traceWin.win.Close()
	if err := u.openPath(design); err != nil {
		t.Fatal(err)
	}
	if u.note == "" {
		t.Error("opening a traced design should say it can be edited")
	}
	u.editTrace()
	if u.traceWin == nil || len(u.traceWin.regions) != 2 {
		t.Fatalf("Edit Trace did not restore the window: %+v", u.traceWin)
	}
	if u.design != nil {
		t.Error("the design is replaced when the trace is re-created, so it is closed while editing")
	}
	if u.traceWin.designPath != design {
		t.Errorf("Create design should offer to replace %q, offers %q", design, u.traceWin.designPath)
	}
}

func TestEditTraceFindsAPictureThatMovedBesideTheDesign(t *testing.T) {
	u, picture, design, _ := tracedDesignOnDisk(t)
	u.traceWin.force = true
	u.traceWin.win.Close()
	// The original location disappears; a copy sits beside the design (same folder here
	// since both were created in one temp dir, so point the session at a dead path).
	s, _ := loadTraceSession(design)
	s.Picture = filepath.Join(t.TempDir(), "gone", "pic.png")
	if err := saveTraceSession(design, s); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(picture); err != nil {
		t.Fatal(err)
	}
	if err := u.openPath(design); err != nil {
		t.Fatal(err)
	}
	u.editTrace()
	if u.traceWin == nil || len(u.traceWin.regions) != 2 {
		t.Fatal("should have found pic.png beside the design")
	}
}

func TestEditTraceWithoutASessionJustExplains(t *testing.T) {
	u, _ := newTestUI(t)
	u.editTrace() // nothing open
	file := filepath.Join(t.TempDir(), "plain.svg")
	_ = os.WriteFile(file, []byte(tinySVG), 0o644)
	if err := u.openPath(file); err != nil {
		t.Fatal(err)
	}
	u.editTrace() // an ordinary design
	if u.traceWin != nil || u.design == nil {
		t.Error("a design without a trace file must be left alone")
	}
}

func TestReplacingATracedDesignDropsItsStaleAssignments(t *testing.T) {
	u, _, design, tw := tracedDesignOnDisk(t)
	u.traceWin.force = true
	u.traceWin.win.Close()
	if err := u.openPath(design); err != nil {
		t.Fatal(err)
	}
	u.autoAssignByColor([]cutcore.Color{tw.regions[0].Color, tw.regions[1].Color})
	u.saveNow()
	if _, err := os.Stat(cutcore.SidecarPath(design)); err != nil {
		t.Fatalf("setup: assignments should be saved: %v", err)
	}
	// Re-creating the design over the same file.
	if err := tw.finishDesignFiles(design); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(cutcore.SidecarPath(design)); err == nil {
		t.Error("assignments of the replaced outlines must be removed")
	}
	if _, ok := loadTraceSession(design); !ok {
		t.Error("the new trace session must be saved")
	}
}

func TestOverlapGrowsEveryShapeExceptTheBase(t *testing.T) {
	u, _ := newTestUI(t)
	u.showTraceWindow("x.png", tracePicture(), 0.5)
	tw := u.traceWin
	tw.blur.SetValue(0)
	tw.tapped(20, 30)   // small star
	tw.tapped(150, 130) // big body: the base
	area := func(r *traceRegion) float64 {
		var a float64
		for _, p := range tw.tracePaths(r) {
			a += polyArea(p.Points)
		}
		return a
	}
	star0, body0 := area(tw.regions[0]), area(tw.regions[1])
	if tw.baseRegion() != tw.regions[1] {
		t.Fatal("the biggest shape should be the base")
	}
	tw.overlap.SetValue(1.0) // 1 mm = 2 px at 0.5 mm/px
	star1, body1 := area(tw.regions[0]), area(tw.regions[1])
	if star1 <= star0*1.05 {
		t.Errorf("the star should grow: %.0f -> %.0f mm²", star0, star1)
	}
	if body1 != body0 {
		t.Errorf("the base layer must not grow: %.0f -> %.0f mm²", body0, body1)
	}
	tw.overlap.SetValue(0)
	if got := area(tw.regions[0]); got != star0 {
		t.Errorf("overlap 0 must restore the exact outline: %.0f vs %.0f", got, star0)
	}
}

func TestOverlapIsSavedWithTheSession(t *testing.T) {
	u, _ := newTestUI(t)
	u.showTraceWindow("x.png", tracePicture(), 0.5)
	tw := u.traceWin
	tw.tapped(20, 30)
	tw.overlap.SetValue(0.6)
	s := tw.session()
	if s.OverlapMM != 0.6 {
		t.Errorf("session overlap = %v", s.OverlapMM)
	}
	u.showTraceWindowWith("x.png", tracePicture(), 0.5, &s, "")
	if u.traceWin.overlap.Value != 0.6 {
		t.Errorf("restored overlap = %v", u.traceWin.overlap.Value)
	}
}

func TestNegativeOverlapShrinksEveryShapeExceptTheBase(t *testing.T) {
	u, _ := newTestUI(t)
	u.showTraceWindow("x.png", tracePicture(), 0.5)
	tw := u.traceWin
	tw.blur.SetValue(0)
	tw.tapped(20, 30)   // small star, 15 x 15 mm
	tw.tapped(150, 130) // big body: the base
	area := func(r *traceRegion) float64 {
		var a float64
		for _, p := range tw.tracePaths(r) {
			a += polyArea(p.Points)
		}
		return a
	}
	star0, body0 := area(tw.regions[0]), area(tw.regions[1])
	tw.overlap.SetValue(-1.0) // shrink by 1 mm = 2 px at 0.5 mm/px
	if tw.overlapPx() != -2 {
		t.Fatalf("overlapPx = %d, want -2", tw.overlapPx())
	}
	star1, body1 := area(tw.regions[0]), area(tw.regions[1])
	if star1 >= star0*0.85 {
		t.Errorf("the star should shrink: %.0f -> %.0f mm²", star0, star1)
	}
	if body1 != body0 {
		t.Errorf("the base layer must keep its size: %.0f -> %.0f mm²", body0, body1)
	}
	tw.overlap.SetValue(0)
	if got := area(tw.regions[0]); got != star0 {
		t.Errorf("0 must restore the exact outline: %.0f vs %.0f", got, star0)
	}
}

func TestInsetSurvivesSavingAndReopeningAndHasClearLabels(t *testing.T) {
	u, _ := newTestUI(t)
	u.showTraceWindow("x.png", tracePicture(), 0.5)
	tw := u.traceWin
	tw.tapped(20, 30)
	tw.overlap.SetValue(-0.6)
	s := tw.session()
	if s.OverlapMM != -0.6 {
		t.Fatalf("session overlap = %v", s.OverlapMM)
	}
	u.showTraceWindowWith("x.png", tracePicture(), 0.5, &s, "")
	if u.traceWin.overlap.Value != -0.6 {
		t.Errorf("restored inset = %v", u.traceWin.overlap.Value)
	}
	for _, c := range []struct {
		us   unitSystem
		mm   float64
		want string
	}{
		{unitMM, 0, "off"}, {unitMM, 0.3, "grow 0.3 mm"}, {unitMM, -0.3, "shrink 0.3 mm"},
		{unitInch, 0.3, "grow 0.012 in"}, {unitInch, -0.3, "shrink 0.012 in"},
	} {
		if got := c.us.overlapLabel(c.mm); got != c.want {
			t.Errorf("overlapLabel(%v, %v) = %q, want %q", c.us, c.mm, got, c.want)
		}
	}
}
