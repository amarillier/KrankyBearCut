package cutcore

import (
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// picture: left half red, right half blue, 100x100 px at 1 mm/px.
func halfPicture() image.Image {
	img := image.NewRGBA(image.Rect(0, 0, 100, 100))
	for y := 0; y < 100; y++ {
		for x := 0; x < 100; x++ {
			if x < 50 {
				img.Set(x, y, color.RGBA{220, 20, 20, 255})
			} else {
				img.Set(x, y, color.RGBA{20, 20, 220, 255})
			}
		}
	}
	return img
}

func TestRegionColorSamplesPicture(t *testing.T) {
	d := &Design{Images: []RefImage{NewRefImage(halfPicture(), Point{10, 10}, 1)}}
	d.Paths = []Path{
		rect(0, 20, 20, 20, 20, Color{}),   // over the red half
		rect(1, 70, 20, 20, 20, Color{}),   // over the blue half
		rect(2, 500, 500, 20, 20, Color{}), // off the picture
		rect(3, 20, 60, 100, 20, Color{}),  // straddles: median must be one clean side
	}
	d.Analyze()
	if n := d.ColorFromImage(); n != 3 {
		t.Fatalf("recolored %d, want 3", n)
	}
	if c := d.Paths[0].Color; c != (Color{220, 20, 20}) {
		t.Errorf("red piece got %v", c)
	}
	if c := d.Paths[1].Color; c != (Color{20, 20, 220}) {
		t.Errorf("blue piece got %v", c)
	}
	if c := d.Paths[2].Color; c != (Color{}) {
		t.Errorf("off-picture piece should keep color, got %v", c)
	}
}

func TestRegionColorIgnoresHoles(t *testing.T) {
	// A red frame around a blue window: the frame must read red.
	img := image.NewRGBA(image.Rect(0, 0, 100, 100))
	for y := 0; y < 100; y++ {
		for x := 0; x < 100; x++ {
			c := color.RGBA{220, 20, 20, 255}
			if x >= 30 && x < 70 && y >= 30 && y < 70 {
				c = color.RGBA{20, 20, 220, 255}
			}
			img.Set(x, y, c)
		}
	}
	d := &Design{Images: []RefImage{NewRefImage(img, Point{}, 1)}}
	d.Paths = []Path{rect(0, 5, 5, 90, 90, Color{}), rect(1, 30, 30, 40, 40, Color{})}
	d.Analyze()
	c, ok := d.RegionColor(0)
	if !ok || c != (Color{220, 20, 20}) {
		t.Fatalf("frame color = %v ok=%v, want red", c, ok)
	}
}

func TestWriteGroupFiles(t *testing.T) {
	order := []Path{
		rect(0, 100, 100, 10, 10, red),
		rect(1, 200, 100, 10, 10, blue),
		rect(2, 120, 100, 10, 10, red),
	}
	dir := t.TempDir()
	files, err := WriteGroupFiles(dir, "card", "dxf", order, 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 || !strings.HasSuffix(files[0], "card_01_ff0000.dxf") || !strings.HasSuffix(files[1], "card_02_0000ff.dxf") {
		t.Fatalf("files = %v", files)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "card_01_ff0000.dxf"))
	if strings.Count(string(b), "LWPOLYLINE") != 2 {
		t.Error("red file should hold both red paths")
	}
	if !strings.Contains(string(b), "5.0000") {
		t.Error("group should be shifted to the 5mm margin")
	}
	if _, err := WriteGroupFiles(dir, "x", "pdf", order, 0); err == nil {
		t.Error("unknown format should error")
	}
}

func TestSVGKeepsEmbeddedImage(t *testing.T) {
	f, err := os.Open("../../test/cat_christmas.svg")
	if err != nil {
		t.Skip("sample not present")
	}
	defer f.Close()
	d, err := ImportSVG(f, SVGOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Images) != 1 {
		t.Fatalf("images = %d, want 1", len(d.Images))
	}
	n := d.ColorFromImage()
	t.Logf("outlines overlapping the embedded picture: %d of %d", n, len(d.Paths))
}
