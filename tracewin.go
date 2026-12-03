package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg" // picture decoders
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/widget"

	"cut/internal/cutcore"
)

const (
	modeAdd          = "Click makes a new shape"
	modeSubtract     = "Click cuts that area out of the selected shape"
	prefTraceWinW    = "traceWindowWidth"
	prefTraceWinH    = "traceWindowHeight"
	defaultTraceWinW = 1100
	defaultTraceWinH = 760
	minTraceWinW     = 700
	minTraceWinH     = 500
	maxTraceWinDim   = 8000
	prefTraceWidthMM = "traceWidthMM"
)

// pickSpec is one click: where, how tolerant, touching-only or everywhere.
type pickSpec struct {
	X, Y   int
	Tol    float64
	Global bool
}

// traceRegion is one cut shape (or group of same-color shapes): the first
// click adds to it, "subtract" clicks remove from it.
type traceRegion struct {
	Name      string
	Add       pickSpec
	Cuts      []pickSpec
	FillHoles bool
	Mask      *cutcore.Mask
	Color     cutcore.Color
	w, h      float64        // size in mm, computed once per change (tracing is not free)
	Pal       *cutcore.Color // set for auto-detected layers: the palette color this layer follows
	pieces    int            // separate pieces this shape is cut as
	holes     int            // cut-outs inside those pieces (only when Fill holes is off)
	boxArea   int            // bounding-box area in pixels: the biggest shape is the base layer
}

// traceUI is the Trace Picture window. Workflow: click a color to make a
// region, fine-tune tolerance/blur while it is selected, repeat for each
// piece, then Create design: the outlines are written as an SVG next to the
// picture and opened in the main window, ready for materials and export.
type traceUI struct {
	ui      *cutUI
	win     fyne.Window
	path    string
	src     *image.NRGBA // as loaded: colors are measured here
	work    *image.NRGBA // blurred copy that clicks are matched against
	mmPerPx float64

	regions []*traceRegion
	sel     int // selected region, or -1

	// The settings a NEW click uses. They follow the controls only when the user
	// changes a control by hand: selecting a shape loads that shape's own values
	// into the controls (auto-detect layers are Tolerance 6 / every match) and must
	// not leak into the next shape.
	nextTol    float64
	nextGlobal bool
	nextHoles  bool

	view       *picView
	list       *widget.List
	status     *widget.Label
	mode       *widget.RadioGroup
	tol        *widget.Slider
	tolVal     *widget.Label
	blur       *widget.Slider
	blurVal    *widget.Label
	global     *widget.Check
	holes      *widget.Check
	autoMat    *widget.Check // name and assign cardstock colors when the design is created
	colors     *widget.Slider
	colorsVal  *widget.Label
	specks     *widget.Slider
	specksVal  *widget.Label
	overlap    *widget.Slider
	overlapVal *widget.Label
	designPath string          // set when editing an existing trace: Create design offers to overwrite it
	palette    []cutcore.Color // non-nil while colors are reduced
	force      bool            // closing on purpose (design created, or window replaced): no prompt
	loading    bool            // true while code sets the controls, so OnChanged ignores it
}

// openPicture asks for the finished width, then opens the trace window.
func (u *cutUI) openPicture() {
	dlg := dialog.NewFileOpen(func(r fyne.URIReadCloser, err error) {
		if err != nil {
			dialog.ShowError(err, u.win)
			return
		}
		if r == nil {
			return
		}
		path := r.URI().Path()
		r.Close()
		u.tracePicture(path)
	}, u.win)
	dlg.SetFilter(storage.NewExtensionFileFilter([]string{".png", ".jpg", ".jpeg"}))
	dlg.Show()
}

func isPictureExt(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png", ".jpg", ".jpeg":
		return true
	}
	return false
}

// tracePicture starts a trace. Tracing makes a new design, so when one is open
// it asks first and closes it (its assignments are already saved).
func (u *cutUI) tracePicture(path string) {
	if u.design == nil {
		u.loadPicture(path)
		return
	}
	dialog.NewConfirm("Start a new design?",
		"Tracing a picture creates a new design, so \""+filepath.Base(u.file)+"\" will be closed. "+
			"Its material assignments are already saved.\n\nClose it and trace the picture?",
		func(ok bool) {
			if ok {
				u.confirmDiscard(func() { u.loadPicture(path) })
			}
		}, u.win).Show()
}

// loadPicture loads a PNG/JPEG and asks how wide the finished piece will be.
func (u *cutUI) loadPicture(path string) {
	f, err := os.Open(path)
	if err != nil {
		u.showError("Could not open "+filepath.Base(path), err)
		return
	}
	img, _, err := image.Decode(f)
	f.Close()
	if err != nil {
		u.showError("Could not read "+filepath.Base(path), err)
		return
	}
	src := cutcore.ToNRGBA(img)

	us := u.units()
	savedMM := u.app.Preferences().FloatWithFallback(prefTraceWidthMM, defaultTraceWidthMM(us))
	width := widget.NewEntry()
	width.SetText(us.num(savedMM))
	unit := widget.NewSelect([]string{unitLabelI, unitLabelM}, nil)
	unit.SetSelected(us.label())
	unit.OnChanged = func(sel string) { // convert what is typed, so 6 in becomes 152.4 mm, not 6 mm
		next := unitMM
		if sel == unitLabelI {
			next = unitInch
		}
		if next == us {
			return
		}
		if mm, err := us.parse(width.Text); err == nil && mm > 0 {
			width.SetText(next.num(mm))
		}
		us = next
	}
	form := dialog.NewForm("Finished width", "Continue", "Cancel", []*widget.FormItem{
		widget.NewFormItem("Picture", widget.NewLabel(filepath.Base(path))),
		widget.NewFormItem("Width", container.NewBorder(nil, nil, nil, unit, width)),
		widget.NewFormItem("", widget.NewLabel("How wide the cut-out will be. The height follows the picture.")),
	}, func(ok bool) {
		if !ok {
			return
		}
		w, err := us.parse(width.Text)
		if err != nil || w <= 0 {
			u.showError("Width", fmt.Errorf("enter a width greater than zero"))
			return
		}
		u.setUnits(us) // remember the units she last used here
		u.app.Preferences().SetFloat(prefTraceWidthMM, w)
		u.showTraceWindow(path, src, w/float64(src.Bounds().Dx()))
	}, u.win)
	form.Show()
}

func (u *cutUI) showTraceWindow(path string, src *image.NRGBA, mmPerPx float64) {
	u.showTraceWindowWith(path, src, mmPerPx, nil, "")
}

// showTraceWindowWith opens the window, optionally restoring a saved session for the
// design at designPath (File > Edit Trace of This Design).
func (u *cutUI) showTraceWindowWith(path string, src *image.NRGBA, mmPerPx float64, sess *traceSession, designPath string) {
	if u.traceWin != nil {
		u.traceWin.force = true // replacing it: do not ask about its shapes
		u.traceWin.win.Close()
	}
	u.closeDesign() // the traced SVG becomes the new design; do not leave an old one open behind it
	t := &traceUI{ui: u, path: path, src: src, work: src, mmPerPx: mmPerPx, sel: -1}
	t.win = u.app.NewWindow("Trace Picture – " + filepath.Base(path))
	t.win.SetContent(t.content())
	t.win.Canvas().SetOnTypedKey(func(e *fyne.KeyEvent) {
		if e.Name == fyne.KeyEscape {
			t.deselect()
		}
	})
	t.win.SetCloseIntercept(t.requestClose)
	t.win.Resize(traceWindowSize(u.app)) // the size it had when last closed
	t.win.SetOnClosed(func() {
		windowForget(t.win)
		t.saveGeometry()
		if u.traceWin == t {
			u.traceWin = nil
		}
	})
	u.traceWin = t
	t.designPath = designPath
	t.view.SetImage(src)
	if sess != nil {
		t.applySession(*sess)
	}
	t.refreshAll()
	windowShow(t.win)
}

func (t *traceUI) content() fyne.CanvasObject {
	t.view = newPicView(t.tapped)
	t.status = widget.NewLabel("")
	t.status.Wrapping = fyne.TextWrapWord

	t.mode = widget.NewRadioGroup([]string{modeAdd, modeSubtract}, func(string) { t.updateStatus() })
	t.mode.SetSelected(modeAdd)

	t.tolVal, t.blurVal = widget.NewLabel(""), widget.NewLabel("")
	t.tol = widget.NewSlider(5, 150)
	t.tol.Step = 1
	t.tol.Value = 45
	t.tol.OnChanged = func(float64) {
		t.tolVal.SetText(fmt.Sprintf("%.0f", t.tol.Value))
		if !t.loading {
			t.settingsChanged(false)
		}
	}
	t.blur = widget.NewSlider(0, 6)
	t.blur.Step = 1
	t.blur.Value = 1
	t.blur.OnChanged = func(float64) { t.blurVal.SetText(fmt.Sprintf("%.0f", t.blur.Value)) }
	t.blur.OnChangeEnded = func(float64) {
		if !t.loading {
			t.settingsChanged(true)
		}
	}
	t.colorsVal, t.specksVal = widget.NewLabel("off"), widget.NewLabel("")
	t.colors = widget.NewSlider(1, 16)
	t.colors.Step = 1
	t.colors.Value = 1
	t.colors.OnChanged = func(float64) {
		if t.colors.Value < 2 {
			t.colorsVal.SetText("off")
		} else {
			t.colorsVal.SetText(fmt.Sprintf("%.0f", t.colors.Value))
		}
	}
	t.colors.OnChangeEnded = func(float64) {
		if !t.loading {
			t.settingsChanged(true)
		}
	}
	t.specks = widget.NewSlider(0, 20)
	t.specks.Step = 0.5
	t.specks.Value = 4 // ~2 x 2 mm: smaller than anyone can cut out of cardstock
	t.specksVal.SetText(t.ui.units().speckLabel(t.specks.Value))
	t.specks.OnChanged = func(float64) { t.specksVal.SetText(t.ui.units().speckLabel(t.specks.Value)) }
	t.specks.OnChangeEnded = func(float64) {
		if !t.loading {
			t.settingsChanged(true)
		}
	}
	t.overlapVal = widget.NewLabel("")
	t.overlap = widget.NewSlider(-1.5, 1.5)
	t.overlap.Step = 0.1
	t.overlapVal.SetText(t.ui.units().overlapLabel(0))
	t.overlap.OnChanged = func(float64) { t.overlapVal.SetText(t.ui.units().overlapLabel(t.overlap.Value)) }
	t.overlap.OnChangeEnded = func(float64) {
		if !t.loading {
			t.remeasureAll()
			t.refreshAll()
		}
	}
	t.global = widget.NewCheck("Select every match, not just the touching area", func(bool) {
		if !t.loading {
			t.settingsChanged(false)
		}
	})
	t.holes = widget.NewCheck("Fill holes (next color layers on top)", func(bool) {
		if !t.loading {
			t.settingsChanged(false)
		}
	})
	t.autoMat = widget.NewCheck("Name the cardstock colors for me", nil)
	t.autoMat.Checked = true
	t.autoMat.OnChanged = func(bool) { t.updateStatus() }
	t.holes.Checked = true // set directly: SetChecked would fire OnChanged before the window exists
	t.nextTol, t.nextGlobal, t.nextHoles = t.tol.Value, false, true
	t.tolVal.SetText("45")
	t.blurVal.SetText("1")

	t.list = widget.NewList(
		func() int { return len(t.regions) },
		func() fyne.CanvasObject {
			sw := canvas.NewRectangle(color.NRGBA{})
			sw.SetMinSize(fyne.NewSize(22, 22))
			return container.NewHBox(sw, widget.NewLabel("region"))
		},
		func(i widget.ListItemID, o fyne.CanvasObject) {
			if i >= len(t.regions) {
				return
			}
			r := t.regions[i]
			row := o.(*fyne.Container)
			sw := row.Objects[0].(*canvas.Rectangle)
			sw.FillColor = color.NRGBA{r.Color.R, r.Color.G, r.Color.B, 255}
			sw.Refresh()
			row.Objects[1].(*widget.Label).SetText(fmt.Sprintf("%s  ·  %s  ·  %s", r.Name, r.piecesText(), t.sizeOf(r)))
		})
	t.list.OnSelected = func(id widget.ListItemID) { t.selectRegion(id) }

	rename := widget.NewButton("Rename", t.rename)
	del := widget.NewButton("Delete", t.deleteSelected)
	done := widget.NewButton("Create design…", t.createDesign)
	done.Importance = widget.HighImportance
	cancel := widget.NewButton("Close", func() { t.win.Close() })
	fit := widget.NewButton("Fit", t.view.Fit)

	help := widget.NewLabel("Click a color in the picture to make a shape. Scroll to zoom, drag to pan.\n" +
		"Leaks into a neighbour? Lower Tolerance. Speckled? Raise Blur, or reduce Colors\n" +
		"(flattens shading into a few solid colors). Auto-detect makes one layer per color.")
	help.Wrapping = fyne.TextWrapWord

	panel := container.NewVBox(
		help,
		widget.NewSeparator(),
		t.mode,
		container.NewBorder(nil, nil, widget.NewLabel("Tolerance"), t.tolVal, t.tol),
		container.NewBorder(nil, nil, widget.NewLabel("Blur"), t.blurVal, t.blur),
		container.NewBorder(nil, nil, widget.NewLabel("Colors"), t.colorsVal, t.colors),
		container.NewBorder(nil, nil, widget.NewLabel("Ignore specks"), t.specksVal, t.specks),
		container.NewBorder(nil, nil, widget.NewLabel("Overlap / inset"), t.overlapVal, t.overlap),
		t.global,
		t.holes,
		t.autoMat,
	)
	buttons := container.NewVBox(
		t.status,
		widget.NewButton("Auto-detect shapes", t.autoDetect),
		container.NewGridWithColumns(3, rename, del, widget.NewButton("Deselect", t.deselect)),
		container.NewGridWithColumns(2, fit, cancel),
		done,
	)
	lower := container.NewBorder(widget.NewLabelWithStyle("Shapes", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}), buttons, nil, nil, t.list)
	rightSplit := container.NewVSplit(container.NewVScroll(panel), lower)
	rightSplit.Offset = 0.45
	right := fyne.CanvasObject(rightSplit)
	split := container.NewHSplit(t.view, container.New(layout.NewCustomPaddedLayout(4, 4, 4, 4), right))
	split.Offset = 0.68
	return split
}

// ── Regions ──────────────────────────────────────────────────────────────────

// spec is a click using the controls as they show now (the selected shape's
// values): used to cut an area out of that shape.
func (t *traceUI) spec(x, y int) pickSpec {
	return pickSpec{X: x, Y: y, Tol: t.tol.Value, Global: t.global.Checked}
}

// newSpec is a click that makes a new shape, using the remembered defaults.
func (t *traceUI) newSpec(x, y int) pickSpec {
	return pickSpec{X: x, Y: y, Tol: t.nextTol, Global: t.nextGlobal}
}

func (t *traceUI) pick(s pickSpec) *cutcore.Mask {
	return cutcore.Pick(t.work, s.X, s.Y, cutcore.PickOptions{Tolerance: s.Tol, Global: s.Global})
}

// recompute rebuilds a region's mask and color from its clicks.
func (t *traceUI) recompute(r *traceRegion) {
	r.Mask = t.pick(r.Add)
	for _, c := range r.Cuts {
		r.Mask.Subtract(t.pick(c))
	}
	r.Mask.CleanSpecks(int(t.minAreaPx()))
	r.Color = cutcore.MeanColor(t.src, r.Mask)
	r.boxArea = r.Mask.BoxArea()
	t.measure(r)
}

func (t *traceUI) tapped(x, y int) {
	if t.mode.Selected == modeSubtract {
		if t.sel < 0 {
			t.status.SetText("Select a shape in the list first, then click the part to remove from it.")
			return
		}
		r := t.regions[t.sel]
		r.Cuts = append(r.Cuts, t.spec(x, y))
		t.recompute(r)
		t.refreshAll()
		return
	}
	for i, r := range t.regions { // a click on an existing shape selects it
		if r.Mask != nil && r.Mask.At(x, y) {
			t.list.Select(i)
			return
		}
	}
	r := &traceRegion{Name: fmt.Sprintf("Shape %d", len(t.regions)+1), Add: t.newSpec(x, y), FillHoles: t.nextHoles}
	t.recompute(r)
	if r.Mask.Count() < 4 {
		t.status.SetText("Nothing there to select - try a larger Tolerance or a smaller Ignore specks.")
		return
	}
	t.regions = append(t.regions, r)
	t.sel = len(t.regions) - 1
	t.refreshAll()
	t.list.Select(t.sel)
}

func (t *traceUI) selectRegion(i int) {
	if i < 0 || i >= len(t.regions) {
		t.sel = -1
	} else {
		t.sel = i
		r := t.regions[i]
		t.loading = true
		t.tol.SetValue(r.Add.Tol)
		t.global.SetChecked(r.Add.Global)
		t.holes.SetChecked(r.FillHoles)
		t.loading = false
	}
	t.rebuildOverlay()
	t.updateStatus()
}

// settingsChanged applies the sliders/checkboxes to the selected shape (and
// stays as the default for new clicks). Blur changes rebuild every shape.
func (t *traceUI) settingsChanged(blurChanged bool) {
	if blurChanged {
		t.rebuildWork()
		if t.palette != nil && t.allAutoLayers() {
			t.runAutoDetect() // untouched auto layers: rebuild the set for the new colors (nothing is lost or duplicated)
			return
		}
		t.followPalette()
		for _, r := range t.regions {
			t.recompute(r)
		}
		t.list.UnselectAll()
		if t.sel >= 0 {
			t.list.Select(t.sel)
		}
	} else {
		t.nextTol, t.nextGlobal, t.nextHoles = t.tol.Value, t.global.Checked, t.holes.Checked
		if t.sel >= 0 {
			r := t.regions[t.sel]
			r.Add.Tol, r.Add.Global, r.FillHoles = t.tol.Value, t.global.Checked, t.holes.Checked
			t.recompute(r)
		}
	}
	t.refreshAll()
}

func (t *traceUI) deleteSelected() {
	if t.sel < 0 {
		return
	}
	t.regions = append(t.regions[:t.sel], t.regions[t.sel+1:]...)
	t.sel = -1
	t.list.UnselectAll()
	t.refreshAll()
}

func (t *traceUI) rename() {
	if t.sel < 0 {
		return
	}
	r := t.regions[t.sel]
	e := widget.NewEntry()
	e.SetText(r.Name)
	dialog.NewForm("Rename shape", "OK", "Cancel", []*widget.FormItem{widget.NewFormItem("Name", e)}, func(ok bool) {
		if ok && strings.TrimSpace(e.Text) != "" {
			r.Name = strings.TrimSpace(e.Text)
			t.list.Refresh()
		}
	}, t.win).Show()
}

func (t *traceUI) sizeOf(r *traceRegion) string {
	if r.pieces == 0 {
		return "empty"
	}
	return t.ui.units().size(r.w, r.h)
}

func (t *traceUI) measure(r *traceRegion) {
	paths := t.tracePaths(r)
	r.pieces, r.holes, r.w, r.h = 0, 0, 0, 0
	if len(paths) == 0 {
		return
	}
	d := &cutcore.Design{Paths: paths}
	if r.FillHoles {
		// No holes are written, so every outline is a separate piece, even one
		// that happens to lie inside another piece of the same color.
		r.pieces = len(paths)
	} else {
		d.Analyze()
		for _, p := range d.Paths {
			if p.Depth%2 == 0 {
				r.pieces++
			} else {
				r.holes++
			}
		}
	}
	lo, hi := d.Bounds()
	r.w, r.h = hi.X-lo.X, hi.Y-lo.Y
}

// piecesText is "4 pieces", or "4 pieces, 2 holes" when holes are kept.
func (r *traceRegion) piecesText() string {
	s := plural(r.pieces, "piece", "pieces")
	if r.holes > 0 {
		s += ", " + plural(r.holes, "hole", "holes")
	}
	return s
}

func (t *traceUI) tracePaths(r *traceRegion) []cutcore.Path {
	if r.Mask == nil {
		return nil
	}
	mask := r.Mask
	if px := t.overlapPx(); px != 0 && r != t.baseRegion() {
		if px > 0 {
			mask = mask.Dilate(px) // grown a little so it overlaps what it sits against
		} else {
			mask = mask.Erode(-px) // shrunk a little so a band of the layer below shows
		}
	}
	ps := cutcore.Trace(mask, cutcore.TraceOptions{MMPerPx: t.mmPerPx, FillHoles: r.FillHoles, MinArea: t.minAreaPx()})
	for i := range ps {
		ps[i].Color = r.Color
		ps[i].Layer = r.Name
	}
	return ps
}

func (t *traceUI) refreshAll() {
	if t.overlapMM() != 0 {
		t.remeasureAll() // which shape is the base can change as shapes come and go
	}
	t.rebuildOverlay()
	t.list.Refresh()
	t.updateStatus()
}

func (t *traceUI) updateStatus() {
	w, h := float64(t.src.Bounds().Dx())*t.mmPerPx, float64(t.src.Bounds().Dy())*t.mmPerPx
	msg := fmt.Sprintf("%s · picture %s\n", plural(len(t.regions), "shape", "shapes"), t.ui.units().size(w, h))
	if t.sel >= 0 && t.sel < len(t.regions) {
		r := t.regions[t.sel]
		if r.pieces > 1 {
			msg += fmt.Sprintf("%s: %d separate pieces, each cut on its own", r.Name, r.pieces)
			if r.holes > 0 {
				msg += fmt.Sprintf(" (plus %s)", plural(r.holes, "hole", "holes"))
			}
		} else {
			msg += fmt.Sprintf("Selected: %s (sliders change it)", r.Name)
		}
	} else {
		msg += "Nothing selected (sliders set the next click)"
	}
	if t.autoMat != nil && t.autoMat.Checked && len(t.regions) > 0 {
		msg += "\nCardstock: " + t.cardstockSummary()
	}
	if t.mode != nil && t.mode.Selected == modeSubtract {
		msg += "\nSubtracting: click the part to remove (e.g. the nose from the face)."
	}
	t.status.SetText(msg)
}

// deselect clears the selection, so the sliders only set defaults for new clicks.
func (t *traceUI) deselect() {
	t.sel = -1
	t.list.UnselectAll()
	t.rebuildOverlay()
	t.updateStatus()
}

// rebuildOverlay tints every shape and draws the selected one with a bright
// edge, so it is clear what has been picked.
func (t *traceUI) rebuildOverlay() {
	if len(t.regions) == 0 {
		t.view.SetOverlay(nil)
		return
	}
	b := t.src.Bounds()
	ov := image.NewNRGBA(b)
	for i, r := range t.regions {
		if r.Mask == nil {
			continue
		}
		tint := color.NRGBA{255, 0, 200, 70}
		if i == t.sel {
			tint = color.NRGBA{255, 0, 90, 120}
		}
		for y := 0; y < b.Dy(); y++ {
			for x := 0; x < b.Dx(); x++ {
				if !r.Mask.At(x, y) {
					continue
				}
				c := tint
				if i == t.sel && (!r.Mask.At(x-1, y) || !r.Mask.At(x+1, y) || !r.Mask.At(x, y-1) || !r.Mask.At(x, y+1)) {
					c = color.NRGBA{255, 255, 0, 255}
				}
				ov.SetNRGBA(x, y, c)
			}
		}
	}
	t.view.SetOverlay(ov)
}

// ── Output ───────────────────────────────────────────────────────────────────

// createDesign writes every shape's outline to an SVG and opens it in the
// main window for materials and per-color export.
func (t *traceUI) createDesign() {
	var paths []cutcore.Path
	for _, r := range t.regions {
		paths = append(paths, t.tracePaths(r)...)
	}
	if len(paths) == 0 {
		t.ui.showError("Nothing to save", fmt.Errorf("click a color in the picture to make at least one shape"))
		return
	}
	for i := range paths {
		paths[i].ID = i
	}
	w, h := float64(t.src.Bounds().Dx())*t.mmPerPx, float64(t.src.Bounds().Dy())*t.mmPerPx
	var buf bytes.Buffer
	if err := cutcore.WriteSVGPage(&buf, paths, w, h); err != nil {
		t.ui.showError("Could not build the SVG", err)
		return
	}
	base := strings.TrimSuffix(filepath.Base(t.path), filepath.Ext(t.path)) + "_traced.svg"
	saveDir := traceSaveDir(t.path)
	if t.designPath != "" { // editing an existing trace: offer to replace that design
		base, saveDir = filepath.Base(t.designPath), filepath.Dir(t.designPath)
	}
	dlg := dialog.NewFileSave(func(wc fyne.URIWriteCloser, err error) {
		if err != nil {
			t.ui.showError("Could not save", err)
			return
		}
		if wc == nil {
			return
		}
		out := wc.URI().Path()
		_, werr := wc.Write(buf.Bytes())
		wc.Close()
		if werr != nil {
			t.ui.showError("Could not save", werr)
			return
		}
		saveErr := t.finishDesignFiles(out)
		if err := t.ui.openPath(out); err != nil {
			t.ui.showError("Saved, but could not open", err)
			return
		}
		if saveErr != nil {
			t.ui.showError("Trace settings not saved", saveErr)
		}
		t.ui.inside.SetChecked(false) // layers overlap on purpose here: do not treat what lies inside a piece as its cut-outs
		if t.autoMat.Checked {
			var colors []cutcore.Color
			for _, r := range t.regions {
				colors = append(colors, r.Color)
			}
			t.ui.autoAssignByColor(colors)
		}
		t.force = true
		t.win.Close()
	}, t.win)
	dlg.SetFileName(base)
	if dir, err := storage.ListerForURI(storage.NewFileURI(saveDir)); err == nil {
		dlg.SetLocation(dir)
	}
	dlg.Show()
}

// minAreaPx converts the "ignore specks" setting (mm²) to picture pixels.
func (t *traceUI) minAreaPx() float64 {
	px := t.specks.Value / (t.mmPerPx * t.mmPerPx)
	return math.Max(px, 1)
}

// rebuildWork recreates the picture that clicks are matched against: blurred,
// then optionally reduced to a few flat colors. That picture is also what is
// shown, so the user sees exactly what the clicks will hit.
func (t *traceUI) rebuildWork() {
	t.work = cutcore.Blur(t.src, int(t.blur.Value))
	t.palette = nil
	shown := t.src
	if k := int(t.colors.Value); k >= 2 {
		t.work, t.palette = cutcore.Quantize(t.work, k)
		shown = t.work
	}
	t.view.SetPicture(shown)
}

// autoDetect makes one shape per palette color (the background color is
// skipped), each cut whole and stacked biggest first: the dark outline color
// becomes the full silhouette, the colors above it the layers that sit on top.
func (t *traceUI) autoDetect() {
	if len(t.regions) > 0 {
		dialog.NewConfirm("Replace shapes?", "Auto-detect replaces the shapes you have made so far.", func(ok bool) {
			if ok {
				t.runAutoDetect()
			}
		}, t.win).Show()
		return
	}
	t.runAutoDetect()
}

func (t *traceUI) runAutoDetect() {
	if t.palette == nil {
		t.colors.SetValue(8) // flatten to 8 colors first, like converting to 8-color paint
		t.rebuildWork()
	}
	bg, share := cutcore.BorderColor(t.work)
	seeds := t.paletteSeeds()
	var made []*traceRegion
	for _, c := range t.palette {
		if share > 0.4 && c == bg {
			continue // the page, not a shape
		}
		p, ok := seeds[c]
		if !ok {
			continue
		}
		pc := c
		r := &traceRegion{Add: pickSpec{X: p.X, Y: p.Y, Tol: 6, Global: true}, FillHoles: true, Pal: &pc}
		t.recompute(r)
		// A color that exists only as a thin halo between two others (anti-aliased
		// edges) is not a piece anyone could cut: skip it.
		if r.Mask.Count() >= 4 && r.Mask.Solidity(2) >= 0.15 {
			made = append(made, r)
		}
	}
	area := func(r *traceRegion) float64 {
		var a float64
		for _, p := range t.tracePaths(r) {
			a += polyArea(p.Points)
		}
		return a
	}
	areas := map[*traceRegion]float64{}
	for _, r := range made {
		areas[r] = area(r)
	}
	sort.SliceStable(made, func(i, j int) bool { return areas[made[i]] > areas[made[j]] })
	made2 := made[:0]
	for _, r := range made {
		if areas[r] > 0 {
			made2 = append(made2, r)
		}
	}
	for i, r := range made2 {
		r.Name = fmt.Sprintf("Layer %d · %s", i+1, cutcore.ColorName(r.Color))
		t.recompute(r) // refresh the cached size under the final name/order
	}
	t.regions, t.sel = made2, -1
	t.list.UnselectAll()
	t.refreshAll()
}

// closeDesign leaves the main window empty.
func (u *cutUI) closeDesign() {
	if u.design == nil {
		return
	}
	// Unsaved changes were already asked about before a trace started.
	u.design, u.file, u.note = nil, "", ""
	u.undo, u.redo, u.dirty, u.cleanDepth = nil, nil, false, 0
	u.view.SetDesign(nil)
	u.updateTitle()
	u.refresh()
}

// autoAssignByColor gives every piece of the open design whose color is one of
// colors a cardstock named after that color ("Dark brown cardstock"). An
// existing material with that name is reused, so the user's own stock list wins;
// otherwise one is added. Colors that name the same stock share one material,
// and therefore one cutting pass.
func (u *cutUI) autoAssignByColor(colors []cutcore.Color) {
	if u.design == nil {
		return
	}
	var added, used []string
	changed := false
	seen := map[cutcore.Color]bool{}
	for _, c := range colors {
		if seen[c] {
			continue
		}
		seen[c] = true
		name := cutcore.ColorName(c) + " cardstock"
		i := u.materialByName(name)
		if i < 0 {
			u.mats = append(u.mats, cutcore.Material{Name: name, Color: c})
			i = len(u.mats) - 1
			added = append(added, name)
			changed = true
		}
		var ids []int
		for k := range u.design.Paths {
			if p := &u.design.Paths[k]; p.Material == "" && p.Color == c {
				ids = append(ids, k)
			}
		}
		u.design.Assign(ids, u.mats[i])
		if len(ids) > 0 && !containsString(used, name) {
			used = append(used, name)
		}
	}
	if changed {
		u.saveMaterials()
	}
	u.saveAssignments()
	u.undo, u.redo = nil, nil
	u.markSaved() // the traced result is the starting point that Don't save returns to
	u.note = fmt.Sprintf("Assigned %s from the picture's colors.", plural(len(used), "cardstock", "cardstocks"))
	if len(added) > 0 {
		u.note += fmt.Sprintf(" %d new in your materials list.", len(added))
	}
	u.refresh()
}

func containsString(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// requestClose asks before throwing away shapes that were never turned into a design.
func (t *traceUI) requestClose() {
	if t.force || len(t.regions) == 0 {
		t.win.Close()
		return
	}
	dialog.NewConfirm("Close without creating the design?",
		fmt.Sprintf("You have %s that have not been saved as a design.", plural(len(t.regions), "shape", "shapes")),
		func(ok bool) {
			if ok {
				t.force = true
				fyne.Do(t.win.Close)
			}
		}, t.win).Show()
}

// paletteSeeds maps each flat color of the reduced picture to one pixel that has it.
func (t *traceUI) paletteSeeds() map[cutcore.Color]image.Point {
	seeds := map[cutcore.Color]image.Point{}
	b := t.work.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			o := t.work.PixOffset(x, y)
			c := cutcore.Color{R: t.work.Pix[o], G: t.work.Pix[o+1], B: t.work.Pix[o+2]}
			if _, ok := seeds[c]; !ok {
				seeds[c] = image.Pt(x, y)
			}
		}
	}
	return seeds
}

// followPalette keeps auto-detected layers meaningful after Blur or Colors
// changed the flat colors: each layer moves to the nearest color of the new
// palette (a layer that now has the same color as an earlier one is dropped).
// With Colors off a layer falls back to an ordinary click at the same spot.
func (t *traceUI) followPalette() {
	var seeds map[cutcore.Color]image.Point
	if t.palette != nil {
		seeds = t.paletteSeeds()
	}
	taken := map[cutcore.Color]bool{}
	kept := t.regions[:0]
	selected := t.regions
	var sel *traceRegion
	if t.sel >= 0 && t.sel < len(selected) {
		sel = selected[t.sel]
	}
	for _, r := range t.regions {
		if r.Pal == nil {
			kept = append(kept, r)
			continue
		}
		if seeds == nil { // colors turned off: become a normal, touching-area click
			r.Pal = nil
			if r.Mask != nil {
				if x, y, ok := interiorPoint(r.Mask); ok {
					r.Add.X, r.Add.Y = x, y
				}
			}
			r.Add.Global, r.Add.Tol = false, 40
			kept = append(kept, r)
			continue
		}
		best, bd := cutcore.Color{}, 1<<30
		for c := range seeds {
			dr, dg, db := int(c.R)-int(r.Pal.R), int(c.G)-int(r.Pal.G), int(c.B)-int(r.Pal.B)
			if d := dr*dr + dg*dg + db*db; d < bd {
				best, bd = c, d
			}
		}
		if taken[best] {
			continue
		}
		taken[best] = true
		p := seeds[best]
		r.Add.X, r.Add.Y = p.X, p.Y
		pc := best
		r.Pal = &pc
		kept = append(kept, r)
	}
	t.regions = kept
	t.sel = -1
	for i, r := range t.regions {
		if r == sel {
			t.sel = i
		}
	}
}

// allAutoLayers is true when every shape came from Auto-detect and none was
// added by hand, so the whole set can be regenerated safely.
func (t *traceUI) allAutoLayers() bool {
	if len(t.regions) == 0 {
		return false
	}
	for _, r := range t.regions {
		if r.Pal == nil {
			return false
		}
	}
	return true
}

// interiorPoint finds a pixel well inside the mask (every pixel within 2 is also
// in it), a much better place to click again than an edge pixel.
func interiorPoint(m *cutcore.Mask) (int, int, bool) {
	fx, fy, found := 0, 0, false
	for y := m.Rect.Min.Y; y < m.Rect.Max.Y; y++ {
		for x := m.Rect.Min.X; x < m.Rect.Max.X; x++ {
			if !m.At(x, y) {
				continue
			}
			if !found {
				fx, fy, found = x, y, true
			}
			if m.At(x-2, y) && m.At(x+2, y) && m.At(x, y-2) && m.At(x, y+2) &&
				m.At(x-2, y-2) && m.At(x+2, y+2) {
				return x, y, true
			}
		}
	}
	return fx, fy, found
}

// cardstockSummary totals the pieces per cardstock name, the way the cut list
// will show them: layers whose colors share a name are cut from the same cardstock.
func (t *traceUI) cardstockSummary() string {
	var order []string
	pieces := map[string]int{}
	for _, r := range t.regions {
		n := cutcore.ColorName(r.Color)
		if _, ok := pieces[n]; !ok {
			order = append(order, n)
		}
		pieces[n] += r.pieces
	}
	parts := make([]string, len(order))
	for i, n := range order {
		parts[i] = fmt.Sprintf("%s %d", n, pieces[n])
	}
	return strings.Join(parts, ", ")
}

// traceWindowSize is the remembered Trace Picture window size, or the default
// when none is saved or the saved one is not sensible (size only: Fyne cannot
// restore window position, same as the main window).
func traceWindowSize(a fyne.App) fyne.Size {
	w := a.Preferences().FloatWithFallback(prefTraceWinW, defaultTraceWinW)
	h := a.Preferences().FloatWithFallback(prefTraceWinH, defaultTraceWinH)
	if w < minTraceWinW || w > maxTraceWinDim {
		w = defaultTraceWinW
	}
	if h < minTraceWinH || h > maxTraceWinDim {
		h = defaultTraceWinH
	}
	return fyne.NewSize(float32(w), float32(h))
}

// saveGeometry remembers this window's size for the next trace.
func (t *traceUI) saveGeometry() {
	size := t.win.Canvas().Size()
	if size.Width < minTraceWinW || size.Height < minTraceWinH {
		return // not laid out yet, or collapsed: keep the last good size
	}
	p := t.ui.app.Preferences()
	p.SetFloat(prefTraceWinW, float64(size.Width))
	p.SetFloat(prefTraceWinH, float64(size.Height))
}

// unitsChanged refreshes everything the trace window shows in lengths after the
// user switched units in Preferences.
func (t *traceUI) unitsChanged() {
	t.specksVal.SetText(t.ui.units().speckLabel(t.specks.Value))
	t.list.Refresh()
	t.updateStatus()
}

// overlapMM is the Overlap / inset setting in millimeters: positive grows each layer
// (overlap), negative shrinks it (inset), 0 is off.
func (t *traceUI) overlapMM() float64 {
	if t.overlap == nil {
		return 0
	}
	return t.overlap.Value
}

// overlapPx is the setting in picture pixels, with the same sign (never 0 unless the
// setting is off).
func (t *traceUI) overlapPx() int {
	mm := t.overlapMM()
	if mm == 0 {
		return 0
	}
	px := int(math.Max(1, math.Round(math.Abs(mm)/t.mmPerPx)))
	if mm < 0 {
		return -px
	}
	return px
}

// baseRegion is the biggest shape: the bottom layer everything else sits on. It is
// not grown by Overlap, so the finished piece keeps its true outer size.
func (t *traceUI) baseRegion() *traceRegion {
	var base *traceRegion
	for _, r := range t.regions {
		if r.Mask != nil && (base == nil || r.boxArea > base.boxArea) {
			base = r
		}
	}
	return base
}

func (t *traceUI) remeasureAll() {
	for _, r := range t.regions {
		t.measure(r)
	}
}
