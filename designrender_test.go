package main

import (
	"image/color"
	"testing"

	"cut/internal/cutcore"
)

func sq(id int, x, y, w, h float64) cutcore.Path {
	return cutcore.Path{ID: id, Closed: true, Points: []cutcore.Point{{X: x, Y: y}, {X: x + w, Y: y}, {X: x + w, Y: y + h}, {X: x, Y: y + h}}}
}

func testDesign() *cutcore.Design {
	d := &cutcore.Design{Paths: []cutcore.Path{
		sq(0, 0, 0, 100, 100),
		sq(1, 40, 40, 20, 20),
		{ID: 2, Points: []cutcore.Point{{X: 10, Y: 10}, {X: 10, Y: 30}}}, // open fold line
	}}
	d.Analyze()
	return d
}

func TestFitViewCentresDesign(t *testing.T) {
	d := testDesign()
	v := fitView(d, 400, 300, 10)
	// 100x100 design in 400x300 with 10px margin: limited by height, scale 2.8.
	if v.scale < 2.79 || v.scale > 2.81 {
		t.Errorf("scale = %v, want 2.8", v.scale)
	}
	x, y := v.toScreen(cutcore.Point{X: 50, Y: 50})
	if x < 199 || x > 201 || y < 149 || y > 151 {
		t.Errorf("design centre at (%v,%v), want canvas centre (200,150)", x, y)
	}
	back := v.toDesign(x, y)
	if back.X < 49.99 || back.X > 50.01 || back.Y < 49.99 || back.Y > 50.01 {
		t.Errorf("round trip = %v", back)
	}
}

func TestHitTestPrefersFoldLineThenSmallestPiece(t *testing.T) {
	d := testDesign()
	v := fitView(d, 400, 300, 10)
	at := func(p cutcore.Point) int { x, y := v.toScreen(p); return hitTest(d, v, x, y, 6) }
	if id := at(cutcore.Point{X: 10, Y: 20}); id != 2 {
		t.Errorf("on fold line = %d, want 2", id)
	}
	if id := at(cutcore.Point{X: 50, Y: 50}); id != 1 {
		t.Errorf("inner piece = %d, want 1", id)
	}
	if id := at(cutcore.Point{X: 80, Y: 80}); id != 0 {
		t.Errorf("outer piece = %d, want 0", id)
	}
	if id := at(cutcore.Point{X: 500, Y: 500}); id != -1 {
		t.Errorf("outside = %d, want -1", id)
	}
}

func TestRenderShowsMaterialColor(t *testing.T) {
	d := testDesign()
	d.AssignPiece(1, cutcore.Material{Name: "red", Color: cutcore.Color{R: 220, G: 20, B: 20}}, false)
	v := fitView(d, 400, 300, 10)
	img := renderDesign(d, 400, 300, v, color.White, nil)

	cx, cy := v.toScreen(cutcore.Point{X: 50, Y: 50})
	r, g, b, _ := img.At(int(cx), int(cy)).RGBA()
	if r>>8 < 200 || g>>8 > 60 || b>>8 > 60 {
		t.Errorf("assigned piece pixel = (%d,%d,%d), want red", r>>8, g>>8, b>>8)
	}
	// Unassigned outer piece: grey tint over white, not the red.
	ox, oy := v.toScreen(cutcore.Point{X: 85, Y: 85})
	r, g, b, _ = img.At(int(ox), int(oy)).RGBA()
	if !(r>>8 > 150 && r>>8 < 250 && absDiff(r>>8, g>>8) < 6 && absDiff(g>>8, b>>8) < 6) {
		t.Errorf("unassigned pixel = (%d,%d,%d), want light grey", r>>8, g>>8, b>>8)
	}
	// Background outside the design stays the background.
	r, g, b, _ = img.At(2, 2).RGBA()
	if r>>8 != 255 || g>>8 != 255 || b>>8 != 255 {
		t.Errorf("background pixel = (%d,%d,%d)", r>>8, g>>8, b>>8)
	}
}

func TestRenderNilDesignIsJustBackground(t *testing.T) {
	img := renderDesign(nil, 20, 20, viewXform{scale: 1}, color.White, nil)
	if img.Bounds().Dx() != 20 {
		t.Fatal("wrong size")
	}
}

func absDiff(a, b uint32) uint32 {
	if a > b {
		return a - b
	}
	return b - a
}
