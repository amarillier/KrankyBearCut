package cutcore

// ColorName gives a color the everyday name a craft shop would use ("Dark
// brown", "Light green"), by nearest match in a small table. Used to name the
// cardstock for each color traced from a picture.
func ColorName(c Color) string {
	best, bd := "", 1e18
	for _, n := range colorNames {
		d := colorDist(float64(c.R), float64(c.G), float64(c.B), float64(n.c.R), float64(n.c.G), float64(n.c.B))
		if d < bd {
			best, bd = n.name, d
		}
	}
	return best
}

var colorNames = []struct {
	name string
	c    Color
}{
	{"White", Color{250, 250, 247}}, {"Cream", Color{255, 245, 215}}, {"Beige", Color{225, 205, 170}},
	{"Light gray", Color{200, 200, 200}}, {"Gray", Color{128, 128, 128}}, {"Dark gray", Color{70, 70, 70}},
	{"Black", Color{35, 35, 38}},
	{"Red", Color{195, 30, 40}}, {"Dark red", Color{130, 20, 30}}, {"Pink", Color{245, 160, 190}},
	{"Hot pink", Color{230, 50, 130}}, {"Orange", Color{240, 130, 30}}, {"Peach", Color{250, 200, 160}},
	{"Yellow", Color{250, 220, 50}}, {"Gold", Color{210, 170, 60}},
	{"Light green", Color{160, 215, 130}}, {"Green", Color{90, 160, 70}}, {"Dark green", Color{25, 90, 50}},
	{"Olive", Color{120, 120, 40}}, {"Teal", Color{30, 140, 140}},
	{"Light blue", Color{150, 200, 235}}, {"Blue", Color{40, 100, 200}}, {"Navy", Color{25, 40, 100}},
	{"Purple", Color{110, 50, 150}}, {"Lavender", Color{190, 170, 220}},
	{"Tan", Color{215, 175, 120}}, {"Light brown", Color{190, 130, 70}}, {"Brown", Color{139, 80, 30}},
	{"Dark brown", Color{80, 45, 20}},
}
