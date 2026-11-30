package main

import (
	"fmt"
	"image/color"
	"os"
	"testing"

	"cut/internal/cutcore"
)

func BenchmarkRenderSample(b *testing.B) {
	f, err := os.Open("test/cat_christmas.svg")
	if err != nil {
		b.Skip("sample not present")
	}
	defer f.Close()
	d, _ := cutcore.ImportSVG(f, cutcore.SVGOptions{})
	pts := 0
	for _, p := range d.Paths {
		pts += len(p.Points)
	}
	b.Logf("%d paths, %d points", len(d.Paths), pts)
	for _, sz := range [][2]int{{1000, 700}, {2000, 1400}, {2800, 1800}} {
		v := fitView(d, float64(sz[0]), float64(sz[1]), 12)
		b.Run(fmtSize(sz), func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				renderDesign(d, sz[0], sz[1], v, color.Black, nil)
			}
		})
	}
}

func fmtSize(s [2]int) string { return fmt.Sprintf("%dx%d", s[0], s[1]) }
