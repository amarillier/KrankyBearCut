package main

import (
	"encoding/json"
	"fmt"
	"image"
	"os"
	"path/filepath"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/storage"

	"cut/internal/cutcore"
)

// A trace session is everything needed to reopen a Trace Picture window exactly as it
// was when the design was created: which picture, how wide, every slider and
// checkbox, and every shape with the clicks that made it. It is saved beside the
// design (<design>.svg.kbtrace.json) so File > Edit Trace of This Design can adjust it.

const traceSessionSuffix = ".kbtrace.json"

type traceSession struct {
	Version     int
	Picture     string  // absolute path when it was saved
	PictureName string  // file name, to look for it beside the design if it moved
	WidthMM     float64 // finished width of the picture
	Tolerance   float64
	Blur        int
	Colors      int // 1 means reduction is off
	SpecksMM2   float64
	OverlapMM   float64
	Global      bool
	FillHoles   bool
	AutoMat     bool
	Regions     []sessionRegion
}

type sessionRegion struct {
	Name      string
	Add       pickSpec
	Cuts      []pickSpec
	FillHoles bool
	Pal       *cutcore.Color
}

func traceSessionPath(design string) string { return filepath.Clean(design) + traceSessionSuffix }

func saveTraceSession(design string, s traceSession) error {
	s.Version = 1
	b, err := json.MarshalIndent(s, "", " ")
	if err != nil {
		return err
	}
	path := traceSessionPath(design)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path) // atomic: a crash cannot leave half a file
}

func loadTraceSession(design string) (traceSession, bool) {
	var s traceSession
	b, err := os.ReadFile(traceSessionPath(design))
	if err != nil || json.Unmarshal(b, &s) != nil || s.Version != 1 || s.WidthMM <= 0 {
		return traceSession{}, false
	}
	return s, true
}

// session captures the window's state.
func (t *traceUI) session() traceSession {
	s := traceSession{
		Picture: t.path, PictureName: filepath.Base(t.path),
		WidthMM:   float64(t.src.Bounds().Dx()) * t.mmPerPx,
		Tolerance: t.nextTol, Blur: int(t.blur.Value), Colors: int(t.colors.Value),
		SpecksMM2: t.specks.Value, OverlapMM: t.overlapMM(),
		Global: t.nextGlobal, FillHoles: t.nextHoles, AutoMat: t.autoMat.Checked,
	}
	if abs, err := filepath.Abs(t.path); err == nil {
		s.Picture = abs
	}
	for _, r := range t.regions {
		s.Regions = append(s.Regions, sessionRegion{
			Name: r.Name, Add: r.Add, Cuts: append([]pickSpec(nil), r.Cuts...),
			FillHoles: r.FillHoles, Pal: r.Pal,
		})
	}
	return s
}

// applySession puts a saved state into a new window: the controls, the reduced
// picture, and every shape rebuilt from its clicks.
func (t *traceUI) applySession(s traceSession) {
	t.loading = true
	t.tol.SetValue(s.Tolerance)
	t.blur.SetValue(float64(s.Blur))
	t.colors.SetValue(float64(s.Colors))
	t.specks.SetValue(s.SpecksMM2)
	t.overlap.SetValue(s.OverlapMM)
	t.global.SetChecked(s.Global)
	t.holes.SetChecked(s.FillHoles)
	t.autoMat.SetChecked(s.AutoMat)
	t.loading = false
	t.nextTol, t.nextGlobal, t.nextHoles = s.Tolerance, s.Global, s.FillHoles

	t.rebuildWork()
	t.regions = nil
	for _, sr := range s.Regions {
		r := &traceRegion{Name: sr.Name, Add: sr.Add, Cuts: sr.Cuts, FillHoles: sr.FillHoles}
		if sr.Pal != nil {
			pc := *sr.Pal
			r.Pal = &pc
		}
		t.recompute(r)
		t.regions = append(t.regions, r)
	}
	t.sel = -1
	t.list.UnselectAll()
	t.refreshAll()
}

// ── Reopening ────────────────────────────────────────────────────────────────

// editTrace reopens the Trace Picture window for the open design, if it was made by one.
func (u *cutUI) editTrace() {
	if u.design == nil || u.file == "" {
		dialog.ShowInformation("Edit Trace", "Open a design that was made with Trace Picture first.", u.win)
		return
	}
	design := u.file
	s, ok := loadTraceSession(design)
	if !ok {
		dialog.ShowInformation("Edit Trace",
			"This design was not made with Trace Picture, or its trace file ("+filepath.Base(traceSessionPath(design))+
				") is not beside it, so there is nothing to adjust.\n\nUse File > Trace Picture to start a new trace.", u.win)
		return
	}
	u.confirmDiscard(func() { u.reopenTrace(design, s) })
}

// reopenTrace finds the picture (where it was, beside the design, or by asking) and
// opens the window with the saved state.
func (u *cutUI) reopenTrace(design string, s traceSession) {
	for _, p := range []string{s.Picture, filepath.Join(filepath.Dir(design), s.PictureName)} {
		if p == "" {
			continue
		}
		if _, err := os.Stat(p); err == nil {
			u.openTraceSession(design, p, s)
			return
		}
	}
	dlg := dialog.NewFileOpen(func(r fyne.URIReadCloser, err error) {
		if err != nil || r == nil {
			return
		}
		p := r.URI().Path()
		r.Close()
		u.openTraceSession(design, p, s)
	}, u.win)
	dlg.SetFilter(storage.NewExtensionFileFilter([]string{".png", ".jpg", ".jpeg"}))
	dialog.ShowInformation("Find the picture", "The picture this design was traced from ("+s.PictureName+
		") is not where it was. Choose it in the next window.", u.win)
	dlg.Show()
}

func (u *cutUI) openTraceSession(design, picture string, s traceSession) {
	f, err := os.Open(picture)
	if err != nil {
		u.showError("Could not open "+filepath.Base(picture), err)
		return
	}
	img, _, err := image.Decode(f)
	f.Close()
	if err != nil {
		u.showError("Could not read "+filepath.Base(picture), err)
		return
	}
	src := cutcore.ToNRGBA(img)
	u.showTraceWindowWith(picture, src, s.WidthMM/float64(src.Bounds().Dx()), &s, design)
}

// finishDesignFiles runs after the traced SVG has been written to out: the old
// assignments file (if the SVG replaced an earlier trace) described outlines that no
// longer exist, so it is removed; then the trace session is saved beside the design.
func (t *traceUI) finishDesignFiles(out string) error {
	_ = os.Remove(cutcore.SidecarPath(out))
	if err := saveTraceSession(out, t.session()); err != nil {
		return fmt.Errorf("the design was saved, but its trace file was not: %w", err)
	}
	return nil
}
