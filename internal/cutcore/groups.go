package cutcore

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Group is every path cut in one pass (one material, or one color if no
// material was assigned), in cutting order.
type Group struct {
	Name  string // material name, or "" when grouped by color
	Color Color
	Paths []Path
}

// SplitByColor splits an ordered cut list into one Group per color, keeping
// the order of first appearance and the cutting order inside each group.
func SplitByColor(order []Path) []Group {
	var groups []Group
	idx := map[string]int{}
	for _, p := range order {
		k := p.GroupKey()
		i, ok := idx[k]
		if !ok {
			i = len(groups)
			idx[k] = i
			groups = append(groups, Group{Name: p.Material, Color: p.Color})
		}
		groups[i].Paths = append(groups[i].Paths, p)
	}
	return groups
}

// WriteGroupFiles writes one file per color, so each material is one
// open-and-cut pass in Silhouette Studio. format is "dxf" or "svg". When
// margin >= 0 each group is shifted so its top-left corner sits margin mm
// from the mat origin; a negative margin keeps the original positions.
// It returns the files written, e.g. dir/base_01_ff0000.dxf.
func WriteGroupFiles(dir, base, format string, order []Path, margin float64) ([]string, error) {
	if format != "dxf" && format != "svg" {
		return nil, fmt.Errorf("unsupported format %q", format)
	}
	var files []string
	for i, g := range SplitByColor(order) {
		paths := g.Paths
		if margin >= 0 {
			paths = shifted(paths, margin)
		}
		var buf bytes.Buffer
		var err error
		if format == "dxf" {
			err = WriteDXF(&buf, paths)
		} else {
			err = WriteSVG(&buf, paths)
		}
		if err != nil {
			return files, err
		}
		label := fmt.Sprintf("%02x%02x%02x", g.Color.R, g.Color.G, g.Color.B)
		if g.Name != "" {
			label = safeName(g.Name)
		}
		name := filepath.Join(dir, fmt.Sprintf("%s_%02d_%s.%s", base, i+1, label, format))
		if err := os.WriteFile(name, buf.Bytes(), 0o644); err != nil {
			return files, err
		}
		files = append(files, name)
	}
	return files, nil
}

func shifted(paths []Path, margin float64) []Path {
	d := &Design{Paths: paths}
	min, _ := d.Bounds()
	out := make([]Path, len(paths))
	for i, p := range paths {
		q := p
		q.Points = make([]Point, len(p.Points))
		for j, pt := range p.Points {
			q.Points[j] = Point{pt.X - min.X + margin, pt.Y - min.Y + margin}
		}
		out[i] = q
	}
	return out
}

// safeName makes a material name usable in a file name on every platform.
func safeName(s string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(s) {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		case r == ' ':
			b.WriteRune('-')
		}
	}
	if b.Len() == 0 {
		return "material"
	}
	return b.String()
}

type bytesBuffer = bytes.Buffer
