package cutcore

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// SidecarSuffix is appended to a design's file name for its saved assignments,
// e.g. card.svg -> card.svg.kbcut.json.
const SidecarSuffix = ".kbcut.json"

// SavedAssignments is what is written next to a design so that the materials
// a user assigned survive closing and reopening it.
type SavedAssignments struct {
	Version   int
	Materials []Material
	Paths     []SavedPath
}

// SavedPath records one assigned outline. Fingerprint guards against a design
// that changed since: a path is only restored onto an outline that still looks
// the same.
type SavedPath struct {
	ID          int
	Fingerprint string
	Material    string
}

// fingerprint identifies a path by its shape, not by its index: point count,
// first point and length, to a precision that survives re-import.
func fingerprint(p *Path) string {
	if len(p.Points) == 0 {
		return "empty"
	}
	return fmt.Sprintf("%d|%.2f|%.2f|%.1f|%t", len(p.Points), p.Points[0].X, p.Points[0].Y, p.Length(), p.Closed)
}

// Snapshot captures the current assignments. mats are the material
// definitions to store alongside, so a design never refers to a material the
// next session does not know.
func (d *Design) Snapshot(mats []Material) SavedAssignments {
	s := SavedAssignments{Version: 1}
	used := map[string]bool{}
	for i := range d.Paths {
		p := &d.Paths[i]
		if p.Material == "" {
			continue
		}
		s.Paths = append(s.Paths, SavedPath{ID: i, Fingerprint: fingerprint(p), Material: p.Material})
		used[p.Material] = true
	}
	for _, m := range mats {
		if used[m.Name] {
			s.Materials = append(s.Materials, m)
		}
	}
	return s
}

// Restore applies saved assignments, using resolve to turn a material name
// into its current definition (ok=false skips that path). A path is matched by
// its ID when the fingerprint agrees, otherwise by fingerprint alone. It
// returns how many outlines were restored and how many saved ones found no
// matching outline.
func (d *Design) Restore(s SavedAssignments, resolve func(name string) (Material, bool)) (restored, missed int) {
	byFP := map[string][]int{}
	for i := range d.Paths {
		fp := fingerprint(&d.Paths[i])
		byFP[fp] = append(byFP[fp], i)
	}
	taken := map[int]bool{}
	for _, sp := range s.Paths {
		m, ok := resolve(sp.Material)
		if !ok {
			missed++
			continue
		}
		id := -1
		if sp.ID >= 0 && sp.ID < len(d.Paths) && !taken[sp.ID] && fingerprint(&d.Paths[sp.ID]) == sp.Fingerprint {
			id = sp.ID
		} else {
			for _, c := range byFP[sp.Fingerprint] {
				if !taken[c] {
					id = c
					break
				}
			}
		}
		if id < 0 {
			missed++
			continue
		}
		taken[id] = true
		d.Assign([]int{id}, m)
		restored++
	}
	return restored, missed
}

// SaveSidecar writes the assignments next to designPath. When nothing is
// assigned and no sidecar exists yet, it writes nothing, so merely opening a
// file never litters its folder.
func SaveSidecar(designPath string, s SavedAssignments) error {
	path := designPath + SidecarSuffix
	if len(s.Paths) == 0 {
		if _, err := os.Stat(path); err != nil {
			return nil
		}
	}
	b, err := json.MarshalIndent(s, "", " ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path) // atomic: a crash can't leave half a file
}

// LoadSidecar reads the assignments saved for designPath. ok is false when
// there are none (or the file is unreadable, which is treated the same).
func LoadSidecar(designPath string) (s SavedAssignments, ok bool) {
	b, err := os.ReadFile(designPath + SidecarSuffix)
	if err != nil || json.Unmarshal(b, &s) != nil || s.Version != 1 {
		return SavedAssignments{}, false
	}
	return s, true
}

// SidecarPath is where designPath's assignments live.
func SidecarPath(designPath string) string {
	return filepath.Clean(designPath) + SidecarSuffix
}
