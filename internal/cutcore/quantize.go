package cutcore

// Color reduction, the "convert to 8 colors" step of old paint programs:
// shading, texture and JPEG noise collapse into a few flat colors so each
// region is one clean piece with no specks of a slightly different color.

import (
	"image"
	"math"
	"math/rand"
	"sort"
)

// Quantize returns a copy of src using at most k flat colors (k-means in RGB,
// deterministic), plus the palette, most common color first. A light 3x3
// majority pass then removes single-pixel noise along edges.
func Quantize(src *image.NRGBA, k int) (*image.NRGBA, []Color) {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if k < 2 || w == 0 || h == 0 {
		return src, nil
	}
	px := make([][3]float64, w*h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			r, g, bl := pixelRGB(src, b.Min.X+x, b.Min.Y+y)
			px[y*w+x] = [3]float64{r, g, bl}
		}
	}
	// Train on a sample so big pictures stay quick; assign every pixel after.
	step := 1
	for len(px)/step > 40000 {
		step++
	}
	var sample [][3]float64
	for i := 0; i < len(px); i += step {
		sample = append(sample, px[i])
	}
	cent := kmeans(sample, k)

	label := make([]int, len(px))
	counts := make([]int, len(cent))
	for i, p := range px {
		label[i] = nearest(cent, p)
	}
	label = majority(label, w, h, len(cent))
	for _, l := range label {
		counts[l]++
	}
	// Most common color first; drop colors no pixel ended up using.
	order := make([]int, 0, len(cent))
	for i := range cent {
		if counts[i] > 0 {
			order = append(order, i)
		}
	}
	sort.SliceStable(order, func(a, c int) bool { return counts[order[a]] > counts[order[c]] })
	remap := make(map[int]int, len(order))
	pal := make([]Color, len(order))
	for n, i := range order {
		remap[i] = n
		pal[n] = Color{uint8(math.Round(cent[i][0])), uint8(math.Round(cent[i][1])), uint8(math.Round(cent[i][2]))}
	}
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i, l := range label {
		c := pal[remap[l]]
		o := i * 4
		out.Pix[o], out.Pix[o+1], out.Pix[o+2], out.Pix[o+3] = c.R, c.G, c.B, 255
	}
	return out, pal
}

func nearest(cent [][3]float64, p [3]float64) int {
	best, bd := 0, math.MaxFloat64
	for i, c := range cent {
		dr, dg, db := p[0]-c[0], p[1]-c[1], p[2]-c[2]
		if d := dr*dr + dg*dg + db*db; d < bd {
			best, bd = i, d
		}
	}
	return best
}

// kmeans is Lloyd's algorithm with k-means++ seeding and a fixed random seed.
func kmeans(pts [][3]float64, k int) [][3]float64 {
	if k > len(pts) {
		k = len(pts)
	}
	rng := rand.New(rand.NewSource(1))
	cent := [][3]float64{pts[rng.Intn(len(pts))]}
	d2 := make([]float64, len(pts))
	for len(cent) < k {
		var sum float64
		for i, p := range pts {
			c := cent[nearest(cent, p)]
			dr, dg, db := p[0]-c[0], p[1]-c[1], p[2]-c[2]
			d2[i] = dr*dr + dg*dg + db*db
			sum += d2[i]
		}
		if sum == 0 {
			break // every sample is already a centre
		}
		t := rng.Float64() * sum
		pick := len(pts) - 1
		for i, d := range d2 {
			if t -= d; t <= 0 {
				pick = i
				break
			}
		}
		cent = append(cent, pts[pick])
	}
	for iter := 0; iter < 14; iter++ {
		sums := make([][3]float64, len(cent))
		n := make([]int, len(cent))
		for _, p := range pts {
			i := nearest(cent, p)
			for c := 0; c < 3; c++ {
				sums[i][c] += p[c]
			}
			n[i]++
		}
		moved := 0.0
		for i := range cent {
			if n[i] == 0 {
				continue
			}
			var nc [3]float64
			for c := 0; c < 3; c++ {
				nc[c] = sums[i][c] / float64(n[i])
				moved += math.Abs(nc[c] - cent[i][c])
			}
			cent[i] = nc
		}
		if moved < 0.5 {
			break
		}
	}
	return cent
}

// majority gives each pixel the most common label among itself and its 8
// neighbours when that label holds at least 5 of the 9, which erases isolated
// noise pixels but leaves real edges alone.
func majority(label []int, w, h, k int) []int {
	out := make([]int, len(label))
	cnt := make([]int, k)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			for i := range cnt {
				cnt[i] = 0
			}
			for dy := -1; dy <= 1; dy++ {
				for dx := -1; dx <= 1; dx++ {
					xx, yy := x+dx, y+dy
					if xx >= 0 && yy >= 0 && xx < w && yy < h {
						cnt[label[yy*w+xx]]++
					}
				}
			}
			cur := label[y*w+x]
			best := cur
			for i, c := range cnt {
				if c > cnt[best] {
					best = i
				}
			}
			if cnt[best] >= 5 {
				cur = best
			}
			out[y*w+x] = cur
		}
	}
	return out
}

// BorderColor is the exact color that fills most of the picture's border and
// the share of the border it covers: normally the background, which auto-detect
// should not turn into a shape.
func BorderColor(img *image.NRGBA) (Color, float64) {
	b := img.Bounds()
	counts := map[Color]int{}
	total := 0
	add := func(x, y int) {
		o := img.PixOffset(x, y)
		counts[Color{img.Pix[o], img.Pix[o+1], img.Pix[o+2]}]++
		total++
	}
	for x := b.Min.X; x < b.Max.X; x++ {
		add(x, b.Min.Y)
		add(x, b.Max.Y-1)
	}
	for y := b.Min.Y + 1; y < b.Max.Y-1; y++ {
		add(b.Min.X, y)
		add(b.Max.X-1, y)
	}
	var best Color
	n := 0
	for c, v := range counts {
		if v > n || (v == n && (c.R < best.R)) {
			best, n = c, v
		}
	}
	if total == 0 {
		return Color{}, 0
	}
	return best, float64(n) / float64(total)
}
