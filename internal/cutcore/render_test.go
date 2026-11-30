package cutcore

import (
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"testing"
)

// TestRenderSample draws the stitched sample design to a PNG for eyeballing
// import quality: each path in its own color, open ends marked with black
// squares. Run: CUT_RENDER_OUT=/tmp/x.png go test -run RenderSample ./internal/cutcore
func TestRenderSample(t *testing.T) {
	out := os.Getenv("CUT_RENDER_OUT")
	f, err := os.Open("../../test/cat_christmas.svg")
	if out == "" || err != nil {
		t.Skip("set CUT_RENDER_OUT and provide test/cat_christmas.svg")
	}
	defer f.Close()
	d, err := ImportSVG(f, SVGOptions{})
	if err != nil {
		t.Fatal(err)
	}
	mn, mx := d.Bounds()
	const sc = 3.0
	w, h := int((mx.X-mn.X)*sc)+20, int((mx.Y-mn.Y)*sc)+20
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := range img.Pix {
		img.Pix[i] = 255
	}
	pal := []color.RGBA{{200, 0, 0, 255}, {0, 120, 0, 255}, {0, 0, 200, 255}, {200, 120, 0, 255}, {150, 0, 150, 255}, {0, 150, 150, 255}}
	px := func(p Point) (int, int) { return int((p.X-mn.X)*sc) + 10, int((p.Y-mn.Y)*sc) + 10 }
	for i, p := range d.Paths {
		c := pal[i%len(pal)]
		for j := 1; j < len(p.Points); j++ {
			x0, y0 := px(p.Points[j-1])
			x1, y1 := px(p.Points[j])
			n := int(math.Max(math.Abs(float64(x1-x0)), math.Abs(float64(y1-y0)))) + 1
			for k := 0; k <= n; k++ {
				img.SetRGBA(x0+(x1-x0)*k/n, y0+(y1-y0)*k/n, c)
			}
		}
		if !p.Closed {
			for _, e := range []Point{p.Points[0], p.Points[len(p.Points)-1]} {
				x, y := px(e)
				for dx := -3; dx <= 3; dx++ {
					for dy := -3; dy <= 3; dy++ {
						img.SetRGBA(x+dx, y+dy, color.RGBA{0, 0, 0, 255})
					}
				}
			}
		}
	}
	o, err := os.Create(out)
	if err != nil {
		t.Fatal(err)
	}
	defer o.Close()
	if err := png.Encode(o, img); err != nil {
		t.Fatal(err)
	}
	closed := 0
	for _, p := range d.Paths {
		if p.Closed {
			closed++
		}
	}
	t.Logf("%d paths, %d closed", len(d.Paths), closed)
}
