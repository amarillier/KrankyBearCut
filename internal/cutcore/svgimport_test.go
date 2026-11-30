package cutcore

import (
	"math"
	"os"
	"strings"
	"testing"
)

func TestImportSVGBasics(t *testing.T) {
	src := `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink"
	  width="100mm" height="50mm" viewBox="0 0 200 100">
	  <defs><path id="a" d="M 0 0 L 20 0 L 20 20 Z" stroke="#ff0000" fill="none"/></defs>
	  <g transform="translate(10 10)"><use xlink:href="#a"/></g>
	  <rect x="0" y="0" width="10" height="10" fill="#0000ff"/>
	  <path d="M0 0 L5 5" stroke="none" fill="none"/>
	</svg>`
	d, err := ImportSVG(strings.NewReader(src), SVGOptions{StitchGap: -1})
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Paths) != 2 {
		t.Fatalf("got %d paths, want 2 (invisible path must be skipped)", len(d.Paths))
	}
	tri := d.Paths[0]
	if !tri.Closed || tri.Color != (Color{255, 0, 0}) {
		t.Errorf("triangle: %+v", tri)
	}
	// viewBox is 2x the mm size, so translate(10,10) -> 5mm.
	if p := tri.Points[0]; math.Abs(p.X-5) > 1e-9 || math.Abs(p.Y-5) > 1e-9 {
		t.Errorf("first point %v, want (5,5)", p)
	}
	if d.Paths[1].Color != (Color{0, 0, 255}) {
		t.Errorf("rect fill color not used: %+v", d.Paths[1].Color)
	}
}

func TestStitchDashedCircle(t *testing.T) {
	// A circle of radius 20 drawn as 1.3mm dashes with 1.3mm gaps.
	var dashes []Path
	r := 2.6 * 48 / (2 * math.Pi)
	circ := 2 * math.Pi * r
	step := 2.6 / r
	for a := 0.0; a < 2*math.Pi-step/2; a += step {
		a2 := a + 1.3/r
		dashes = append(dashes, Path{Color: Color{0, 0, 0}, Layer: "svg", Points: []Point{
			{r * math.Cos(a), r * math.Sin(a)}, {r * math.Cos(a2), r * math.Sin(a2)},
		}})
	}
	if len(dashes) < 40 {
		t.Fatalf("test setup: %d dashes (circ %.0f)", len(dashes), circ)
	}
	out := StitchAuto(dashes)
	if len(out) != 1 || !out[0].Closed {
		t.Fatalf("got %d paths (closed=%v), want 1 closed", len(out), len(out) > 0 && out[0].Closed)
	}
}

func TestStitchLeavesDistinctLinesAlone(t *testing.T) {
	paths := []Path{
		{Points: []Point{{0, 0}, {10, 0}}},
		{Points: []Point{{0, 50}, {10, 50}}},
	}
	if got := Stitch(paths, 1.5); len(got) != 2 {
		t.Fatalf("unrelated lines were joined: %d paths", len(got))
	}
}

func TestImportRealStudioExport(t *testing.T) {
	f, err := os.Open("../../test/cat_christmas.svg")
	if err != nil {
		t.Skip("sample not present (test/ is gitignored)")
	}
	defer f.Close()
	d, err := ImportSVG(f, SVGOptions{})
	if err != nil {
		t.Fatal(err)
	}
	closed := 0
	for _, p := range d.Paths {
		if p.Closed {
			closed++
		}
	}
	t.Logf("%d paths, %d closed", len(d.Paths), closed)
	// ~1000 dash pieces collapse to a few dozen outlines; every piece outline
	// closes (only the dashed fold line stays open). Studio welds touching
	// shapes, so the body+whiskers is one closed outline.
	if len(d.Paths) > 40 || closed < 13 {
		t.Errorf("dashes were not stitched: %d paths, %d closed", len(d.Paths), closed)
	}
}
