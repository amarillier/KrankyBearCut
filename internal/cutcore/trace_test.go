package cutcore

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"strings"
	"testing"
)

func solid(w, h int, bg color.NRGBA) *image.NRGBA {
	im := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(im, im.Bounds(), image.NewUniform(bg), image.Point{}, draw.Src)
	return im
}

func fillRect(im *image.NRGBA, r image.Rectangle, c color.NRGBA) {
	draw.Draw(im, r, image.NewUniform(c), image.Point{}, draw.Src)
}

var (
	cRed   = color.NRGBA{200, 30, 30, 255}
	cWhite = color.NRGBA{250, 250, 250, 255}
	cBlack = color.NRGBA{20, 20, 20, 255}
)

func TestPickContiguousVersusGlobal(t *testing.T) {
	im := solid(100, 40, cWhite)
	fillRect(im, image.Rect(10, 10, 30, 30), cRed)
	fillRect(im, image.Rect(60, 10, 80, 30), cRed)
	one := Pick(im, 20, 20, PickOptions{Tolerance: 40})
	all := Pick(im, 20, 20, PickOptions{Tolerance: 40, Global: true})
	if one.Count() != 400 {
		t.Errorf("contiguous pick = %d px, want 400 (one square)", one.Count())
	}
	if all.Count() != 800 {
		t.Errorf("global pick = %d px, want 800 (both squares)", all.Count())
	}
}

func TestTraceSquareWithHole(t *testing.T) {
	im := solid(60, 60, cWhite)
	fillRect(im, image.Rect(10, 10, 50, 50), cBlack)
	fillRect(im, image.Rect(25, 25, 35, 35), cWhite) // an "eye"
	m := Pick(im, 12, 12, PickOptions{Tolerance: 40})
	paths := Trace(m, TraceOptions{MMPerPx: 0.5, Smooth: -1})
	if len(paths) != 2 {
		t.Fatalf("got %d outlines, want outer + one hole", len(paths))
	}
	d := &Design{Paths: paths}
	d.Analyze()
	lo, hi := d.Bounds()
	if lo.X < 4.9 || hi.X > 25.1 || hi.X-lo.X < 19 {
		t.Errorf("outer bounds %v..%v, want about 5..25 mm", lo, hi)
	}
	depths := map[int]bool{}
	for _, p := range d.Paths {
		depths[p.Depth] = true
	}
	if !depths[0] || !depths[1] {
		t.Errorf("hole not nested inside outer: %v", depths)
	}
}

func TestTraceFillHolesKeepsPieceWhole(t *testing.T) {
	im := solid(60, 60, cWhite)
	fillRect(im, image.Rect(10, 10, 50, 50), cBlack)
	fillRect(im, image.Rect(25, 25, 35, 35), cWhite)
	m := Pick(im, 12, 12, PickOptions{Tolerance: 40})
	if n := len(Trace(m, TraceOptions{FillHoles: true})); n != 1 {
		t.Errorf("FillHoles gave %d outlines, want 1", n)
	}
}

func TestBlurRemovesSpeckle(t *testing.T) {
	im := solid(40, 40, cWhite)
	im.SetNRGBA(20, 20, cBlack)
	m := Pick(Blur(im, 2), 5, 5, PickOptions{Tolerance: 30})
	if !m.At(20, 20) {
		t.Error("blurred speck should merge into its background")
	}
}

func TestTraceDiagonalTouchStaysSeparate(t *testing.T) {
	im := solid(20, 20, cWhite)
	fillRect(im, image.Rect(2, 2, 8, 8), cBlack)
	fillRect(im, image.Rect(8, 8, 14, 14), cBlack) // touches at one corner only
	m := Pick(im, 3, 3, PickOptions{Tolerance: 40})
	if m.Count() != 36 {
		t.Fatalf("contiguous pick crossed a corner: %d px", m.Count())
	}
	if n := len(Trace(m, TraceOptions{Smooth: -1})); n != 1 {
		t.Errorf("got %d outlines for one square", n)
	}
}

// Real picture, only when present and asked for (writes into CUT_TRACE_OUT).
func TestTraceCatChristmas(t *testing.T) {
	out := os.Getenv("CUT_TRACE_OUT")
	imgPath := os.Getenv("CUT_TRACE_IMG")
	if imgPath == "" {
		imgPath = "../../test/cat_christmas.png"
	}
	f, err := os.Open(imgPath)
	if out == "" || err != nil {
		t.Skip("set CUT_TRACE_OUT with test/cat_christmas.png present")
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	type click struct {
		name   string
		x, y   int
		tol    float64
		global bool
	}
	clicks := []click{
		{"leaf-left", 215, 360, 55, false},
		{"leaf-right", 290, 300, 55, false},
		{"star-top", 337, 90, 70, false},
		{"star-left", 72, 260, 70, false},
		{"star-bottom", 190, 620, 70, false},
		{"collar", 450, 470, 55, false},
		{"cat-black", 420, 650, 60, false},
		{"face-white", 430, 280, 50, false},
	}
	d := &Design{}
	for _, c := range clicks {
		m := Pick(img, c.x, c.y, PickOptions{Tolerance: c.tol, Global: c.global})
		col := MeanColor(img, m)
		ps := Trace(m, TraceOptions{MMPerPx: 0.2})
		t.Logf("%-12s %6d px, %d outlines, color %v", c.name, m.Count(), len(ps), col)
		for _, p := range ps {
			p.ID = len(d.Paths)
			p.Color = col
			p.Layer = c.name
			d.Paths = append(d.Paths, p)
		}
	}
	d.Analyze()
	var b strings.Builder
	if err := WriteSVG(&b, d.Paths); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(out+"/cat_traced.svg", []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestQuantizeCollapsesShadingToFlatColors(t *testing.T) {
	// Two flat colors with noise on top: after reduction every pixel is one of two.
	im := solid(60, 30, color.NRGBA{200, 40, 40, 255})
	fillRect(im, image.Rect(30, 0, 60, 30), color.NRGBA{30, 90, 200, 255})
	for y := 0; y < 30; y++ {
		for x := 0; x < 60; x += 2 {
			o := im.PixOffset(x, y)
			im.Pix[o] += uint8((x + y) % 9) // texture
		}
	}
	q, pal := Quantize(im, 2)
	if len(pal) != 2 {
		t.Fatalf("palette = %d colors, want 2", len(pal))
	}
	seen := map[Color]bool{}
	for y := 0; y < 30; y++ {
		for x := 0; x < 60; x++ {
			o := q.PixOffset(x, y)
			seen[Color{q.Pix[o], q.Pix[o+1], q.Pix[o+2]}] = true
		}
	}
	if len(seen) != 2 {
		t.Errorf("reduced image has %d distinct colors, want 2", len(seen))
	}
	// One click now selects the whole half, texture included, with no specks.
	if n := Pick(q, 5, 5, PickOptions{Tolerance: 6}).Count(); n != 30*30 {
		t.Errorf("pick = %d px, want 900", n)
	}
}

func TestBorderColorFindsBackground(t *testing.T) {
	im := solid(40, 40, cWhite)
	fillRect(im, image.Rect(10, 10, 30, 30), cBlack)
	c, share := BorderColor(im)
	if c != (Color{250, 250, 250}) || share < 0.99 {
		t.Errorf("border = %v share %.2f", c, share)
	}
}

func TestSolidityTellsRegionsFromHalos(t *testing.T) {
	im := solid(60, 60, cWhite)
	fillRect(im, image.Rect(10, 10, 40, 40), cBlack)
	body := Pick(im, 20, 20, PickOptions{Tolerance: 40})
	if s := body.Solidity(2); s < 0.7 {
		t.Errorf("solid block solidity = %.2f, want high", s)
	}
	ring := Pick(im, 20, 20, PickOptions{Tolerance: 40})
	fillRect(im, image.Rect(12, 12, 38, 38), cWhite) // leaves a 2px frame
	ring = Pick(im, 10, 10, PickOptions{Tolerance: 40})
	if s := ring.Solidity(2); s > 0.1 {
		t.Errorf("thin frame solidity = %.2f, want near zero", s)
	}
}

func TestCleanSpecksDropsIslandsAndFillsSmallHoles(t *testing.T) {
	im := solid(80, 60, cWhite)
	fillRect(im, image.Rect(10, 10, 60, 50), cBlack)
	fillRect(im, image.Rect(30, 30, 33, 33), cWhite) // 9px speck hole in the shape
	fillRect(im, image.Rect(20, 20, 40, 28), cWhite) // 160px real hole (an eye)
	fillRect(im, image.Rect(70, 5, 72, 7), cBlack)   // 4px stray island
	m := Pick(im, 12, 12, PickOptions{Tolerance: 40, Global: true})
	m.CleanSpecks(30)
	if m.At(31, 31) == false {
		t.Error("small hole should be filled")
	}
	if m.At(25, 24) {
		t.Error("a real hole must stay a hole")
	}
	if m.At(70, 5) {
		t.Error("stray island should be removed")
	}
	if !m.At(15, 15) {
		t.Error("the shape itself must stay")
	}
}

func TestColorName(t *testing.T) {
	for _, tc := range []struct {
		c    Color
		want string
	}{
		{Color{245, 245, 240}, "White"}, {Color{40, 40, 45}, "Black"}, {Color{200, 30, 30}, "Red"},
		{Color{90, 160, 70}, "Green"}, {Color{60, 34, 12}, "Dark brown"}, {Color{196, 120, 44}, "Light brown"},
	} {
		if got := ColorName(tc.c); got != tc.want {
			t.Errorf("ColorName(%v) = %q, want %q", tc.c, got, tc.want)
		}
	}
}

func TestDilateGrowsAMaskByAboutTheRadius(t *testing.T) {
	im := solid(60, 60, cWhite)
	fillRect(im, image.Rect(20, 20, 40, 40), cBlack)
	m := Pick(im, 25, 25, PickOptions{Tolerance: 40})
	if got := m.Dilate(0).Count(); got != m.Count() {
		t.Errorf("radius 0 changed the mask: %d -> %d", m.Count(), got)
	}
	g := m.Dilate(3)
	if !g.At(18, 30) || !g.At(41, 30) || !g.At(30, 18) || !g.At(30, 41) {
		t.Error("the mask should grow 3 px in each direction")
	}
	if g.At(15, 30) || g.At(30, 44) {
		t.Error("it must not grow much further than the radius")
	}
	if g.Count() <= m.Count() {
		t.Error("dilated mask should be bigger")
	}
	if m.At(19, 30) {
		t.Error("Dilate must not change the original mask")
	}
}

func TestBoxArea(t *testing.T) {
	im := solid(60, 60, cWhite)
	fillRect(im, image.Rect(10, 10, 30, 20), cBlack)
	m := Pick(im, 12, 12, PickOptions{Tolerance: 40})
	if got := m.BoxArea(); got != 200 {
		t.Errorf("box area = %d, want 200", got)
	}
	if got := newMask(image.Rect(0, 0, 5, 5)).BoxArea(); got != 0 {
		t.Errorf("empty mask box area = %d", got)
	}
}

// Tracing the same mask must give exactly the same outlines every time, in the same
// order: Edit Trace reproduces what was saved, and exports must not wobble run to run.
func TestTraceIsDeterministic(t *testing.T) {
	im := solid(120, 90, cWhite)
	fillRect(im, image.Rect(10, 10, 100, 80), cBlack)
	fillRect(im, image.Rect(30, 30, 50, 50), cWhite)  // a hole
	fillRect(im, image.Rect(60, 30, 80, 50), cWhite)  // another hole
	fillRect(im, image.Rect(105, 5, 115, 15), cBlack) // a separate piece
	m := Pick(im, 12, 12, PickOptions{Tolerance: 40, Global: true})
	first := Trace(m, TraceOptions{MMPerPx: 0.5})
	if len(first) < 4 {
		t.Fatalf("setup: %d outlines", len(first))
	}
	for run := 0; run < 40; run++ {
		got := Trace(m, TraceOptions{MMPerPx: 0.5})
		if len(got) != len(first) {
			t.Fatalf("run %d: %d outlines, first run had %d", run, len(got), len(first))
		}
		for i := range got {
			if len(got[i].Points) != len(first[i].Points) {
				t.Fatalf("run %d outline %d: %d points vs %d", run, i, len(got[i].Points), len(first[i].Points))
			}
			for k := range got[i].Points {
				if got[i].Points[k] != first[i].Points[k] {
					t.Fatalf("run %d outline %d point %d differs: %v vs %v", run, i, k, got[i].Points[k], first[i].Points[k])
				}
			}
		}
	}
}

func TestErodeShrinksAMaskAndUndoesDilate(t *testing.T) {
	im := solid(60, 60, cWhite)
	fillRect(im, image.Rect(15, 15, 45, 45), cBlack) // 30 x 30
	m := Pick(im, 20, 20, PickOptions{Tolerance: 40})
	if got := m.Erode(0).Count(); got != m.Count() {
		t.Errorf("radius 0 changed the mask: %d -> %d", m.Count(), got)
	}
	e := m.Erode(3)
	if e.At(16, 30) || e.At(43, 30) || e.At(30, 16) || e.At(30, 43) {
		t.Error("the edge band should be gone")
	}
	if !e.At(19, 30) || !e.At(40, 30) {
		t.Error("the inside must stay")
	}
	if e.Count() >= m.Count() {
		t.Error("eroded mask should be smaller")
	}
	if !m.At(16, 30) {
		t.Error("Erode must not change the original mask")
	}
	// A 4 px wide bar vanishes under a radius of 3 (it is thinner than twice that).
	im2 := solid(60, 30, cWhite)
	fillRect(im2, image.Rect(5, 12, 55, 16), cBlack)
	bar := Pick(im2, 20, 13, PickOptions{Tolerance: 40})
	if got := bar.Erode(3).Count(); got != 0 {
		t.Errorf("a thin bar should disappear, %d px left", got)
	}
	// A shape that runs off the picture edge is not shrunk from that side.
	im3 := solid(40, 40, cWhite)
	fillRect(im3, image.Rect(0, 10, 20, 30), cBlack)
	edge := Pick(im3, 5, 15, PickOptions{Tolerance: 40}).Erode(3)
	if !edge.At(0, 20) {
		t.Error("the side on the picture edge must stay")
	}
	if edge.At(18, 20) {
		t.Error("the free side should shrink")
	}
}
