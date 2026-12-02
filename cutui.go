package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/widget"

	"cut/internal/cutcore"
)

const prefMaterials = "materials"

// cutUI is the main screen: the design canvas on the left; materials, the
// cutting passes and Export on the right. Workflow: pick a material in the
// list, click pieces to give them that material (right-click removes it), then
// export one file per material so each pass is a single open-and-cut.
type cutUI struct {
	app fyne.App
	win fyne.Window

	design *cutcore.Design
	file   string

	mats   []cutcore.Material
	active int // index into mats, or -1

	view     *designView
	list     *widget.List
	status   *widget.Label
	passList *widget.List
	passRows []passRow
	inside   *widget.Check

	undo, redo   [][]assignState // assignment history for Undo / Redo
	cleanDepth   int             // len(undo) when last saved; -1 when no saved state is reachable
	dirty        bool            // assignments changed since they were last saved
	traceWin     *traceUI        // the Trace Picture window, when open
	note         string          // extra status text, e.g. how many assignments were restored
	recents      []string
	onMenuChange func() // rebuilds the main menu (set by main)
}

type savedMaterial struct {
	Name    string
	R, G, B uint8
}

func defaultMaterials() []cutcore.Material {
	return []cutcore.Material{
		{Name: "White cardstock", Color: cutcore.Color{R: 245, G: 245, B: 240}},
		{Name: "Black cardstock", Color: cutcore.Color{R: 40, G: 40, B: 45}},
		{Name: "Red cardstock", Color: cutcore.Color{R: 190, G: 30, B: 40}},
		{Name: "Green cardstock", Color: cutcore.Color{R: 90, G: 160, B: 70}},
		{Name: "Fold / score line", Color: cutcore.Color{R: 120, G: 120, B: 200}},
	}
}

func newCutUI(a fyne.App, win fyne.Window) *cutUI {
	u := &cutUI{app: a, win: win, active: -1}
	u.loadMaterials()
	u.loadRecents()
	u.view = newDesignView(u.tapped)
	u.status = widget.NewLabel("")
	u.status.Wrapping = fyne.TextWrapWord
	u.passList = widget.NewList(
		func() int { return len(u.passRows) },
		func() fyne.CanvasObject {
			l := widget.NewLabel("pass")
			l.Truncation = fyne.TextTruncateEllipsis
			return l
		},
		func(i widget.ListItemID, o fyne.CanvasObject) { o.(*widget.Label).SetText(u.passRows[i].Text) },
	)
	u.passList.OnSelected = func(id widget.ListItemID) { u.selectPass(id) }
	u.passList.OnUnselected = func(widget.ListItemID) {
		u.view.SetHighlights(nil)
		u.view.RestoreView() // put the view back where it was before the pass zoomed in
	}
	u.inside = widget.NewCheck("Include cut-outs inside the piece", nil)
	u.inside.SetChecked(true)

	u.list = widget.NewList(
		func() int { return len(u.mats) },
		func() fyne.CanvasObject {
			sw := canvas.NewRectangle(color.Black)
			sw.SetMinSize(fyne.NewSize(22, 22))
			sw.StrokeColor = color.NRGBA{128, 128, 128, 255}
			sw.StrokeWidth = 1
			return container.NewBorder(nil, nil, sw, nil, widget.NewLabel("material"))
		},
		func(i widget.ListItemID, o fyne.CanvasObject) {
			row := o.(*fyne.Container)
			m := u.mats[i]
			row.Objects[0].(*widget.Label).SetText(fmt.Sprintf("%s (%d)", m.Name, u.countFor(m.Name)))
			sw := row.Objects[1].(*canvas.Rectangle)
			sw.FillColor = color.NRGBA{m.Color.R, m.Color.G, m.Color.B, 255}
			sw.Refresh()
		},
	)
	u.list.OnSelected = func(id widget.ListItemID) { u.active = id; u.refresh() }
	u.list.OnUnselected = func(widget.ListItemID) { u.active = -1; u.refresh() }

	u.registerShortcuts()
	win.SetOnDropped(u.handleDrop)
	u.refresh()
	return u
}

// content builds the window layout.
func (u *cutUI) content() fyne.CanvasObject {
	add := widget.NewButton("Add", u.addMaterial)
	edit := widget.NewButton("Edit", u.editMaterial)
	del := widget.NewButton("Remove", u.removeMaterial)
	fit := widget.NewButton("Fit view", u.view.Fit)
	rest := widget.NewButton("Assign all unassigned", u.assignRemaining)
	export := widget.NewButtonWithIcon("Export passes…", nil, u.exportPasses)
	export.Importance = widget.HighImportance

	matBox := container.NewBorder(
		container.NewVBox(widget.NewLabelWithStyle("Materials", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
			container.NewGridWithColumns(3, add, edit, del)),
		container.NewVBox(u.inside, rest),
		nil, nil, u.list)

	// Materials above, passes below, with a draggable divider: whichever list
	// needs room can have it (a long materials list, or a design with many passes).
	passes := container.NewBorder(
		container.NewVBox(widget.NewSeparator(), u.status, widget.NewSeparator(),
			widget.NewLabelWithStyle("Cutting passes (click one to show it)", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})),
		export, nil, nil, u.passList)
	right := container.NewVSplit(matBox, passes)
	right.Offset = 0.5

	left := container.NewBorder(nil, container.NewHBox(fit,
		widget.NewLabel("Click a piece to assign the selected material · right-click removes · wheel zooms · drag pans")),
		nil, nil, u.view)
	split := container.NewHSplit(left, right)
	split.Offset = 0.6
	return split
}

// ── Opening designs ──────────────────────────────────────────────────────────

func (u *cutUI) openDesign() { u.confirmDiscard(u.showOpenDialog) }

func (u *cutUI) showOpenDialog() {
	dlg := dialog.NewFileOpen(func(r fyne.URIReadCloser, err error) {
		if err != nil {
			dialog.ShowError(err, u.win)
			return
		}
		if r == nil {
			return // cancelled
		}
		defer r.Close()
		d, err := cutcore.ImportSVG(r, cutcore.SVGOptions{})
		if err != nil {
			dialog.ShowError(fmt.Errorf("could not read %s: %w", r.URI().Name(), err), u.win)
			return
		}
		u.setDesign(d, r.URI().Path())
	}, u.win)
	dlg.SetFilter(storage.NewExtensionFileFilter([]string{".svg"}))
	dlg.Show() // no Resize: a FileDialog is only sized after Show, and Resize before it panics
}

// openPath loads a design from disk (used by the -open flag).
func (u *cutUI) openPath(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	d, err := cutcore.ImportSVG(f, cutcore.SVGOptions{})
	if err != nil {
		return err
	}
	u.setDesign(d, path)
	return nil
}

func (u *cutUI) setDesign(d *cutcore.Design, path string) {
	u.design, u.file = d, path
	u.undo, u.redo = nil, nil
	u.note = u.restoreAssignments()
	if _, ok := loadTraceSession(path); ok {
		u.note = strings.TrimSpace(u.note + " Made by Trace Picture: File > Edit Trace of This Design adjusts it.")
	}
	u.markSaved()
	u.recordRecent(path)
	u.view.SetDesign(d)
	u.refresh()
}

// ── Assigning ────────────────────────────────────────────────────────────────

func (u *cutUI) tapped(id int, secondary bool) {
	if u.design == nil {
		return
	}
	if id < 0 {
		u.view.SetHighlight(-1)
		return
	}
	// The red highlight only shows what was clicked when nothing changes. Once a
	// click assigns or clears a material the piece shows its real color: a
	// highlight left on top would tint it and make the change look like it failed.
	if secondary {
		u.pushUndo()
		u.design.UnassignPiece(id, u.inside.Checked)
		u.view.SetHighlight(-1)
		u.commit()
		return
	}
	if u.active < 0 || u.active >= len(u.mats) {
		u.view.SetHighlight(id)
		u.status.SetText("Select a material in the list first, then click a piece.")
		return
	}
	u.pushUndo()
	u.design.AssignPiece(id, u.mats[u.active], u.inside.Checked && u.design.Paths[id].Closed)
	u.view.SetHighlight(-1)
	u.commit()
}

func (u *cutUI) assignRemaining() {
	if u.design == nil || u.active < 0 || u.active >= len(u.mats) {
		u.status.SetText("Select a material, then use this to give it every outline that has none yet.")
		return
	}
	u.pushUndo()
	u.design.Assign(u.design.Unassigned(), u.mats[u.active])
	u.commit()
}

func (u *cutUI) countFor(name string) int {
	if u.design == nil {
		return 0
	}
	n := 0
	for i := range u.design.Paths {
		if u.design.Paths[i].Material == name {
			n++
		}
	}
	return n
}

// refresh redraws the canvas, material counts, status and pass list.
func (u *cutUI) refresh() {
	u.view.Refresh()
	u.list.Refresh()
	switch {
	case u.design == nil:
		u.status.SetText("Open a design (File ▸ Open Design…, Ctrl/Cmd+O). SVG exported from Silhouette Studio works.")
		u.passRows = nil
		u.passList.Refresh()
		return
	default:
		total, un := len(u.design.Paths), len(u.design.Unassigned())
		msg := fmt.Sprintf("%d of %d outlines have a material.", total-un, total)
		if u.note != "" {
			msg += " " + u.note
		}
		u.status.SetText(msg)
	}
	u.passRows = u.buildPassRows()
	u.passList.UnselectAll()
	u.passList.Refresh()
}

// passRow is one line of the cutting-pass list: what it is called, a plain
// description of what is in it, and which outlines belong to it.
type passRow struct {
	Text string
	IDs  []int
}

// buildPassRows lists the cutting passes in the order PlanExport uses: one per
// material (or per imported color for outlines with no material), by first
// appearance. Each row says what is in the pass, so "no material yet" is never a
// mystery: "3 pieces, 1 dashed line (20 dashes)".
func (u *cutUI) buildPassRows() []passRow {
	var keys []string
	label := map[string]string{}
	ids := map[string][]int{}
	for i := range u.design.Paths {
		p := &u.design.Paths[i]
		k := p.GroupKey()
		if _, ok := label[k]; !ok {
			keys = append(keys, k)
			if p.Material != "" {
				label[k] = p.Material
			} else {
				label[k] = fmt.Sprintf("No material yet (imported #%02x%02x%02x)", p.Color.R, p.Color.G, p.Color.B)
			}
		}
		ids[k] = append(ids[k], i)
	}
	unassignedGroups := 0
	for _, k := range keys {
		if strings.HasPrefix(k, "c:") {
			unassignedGroups++
		}
	}
	rows := make([]passRow, 0, len(keys))
	for n, k := range keys {
		if strings.HasPrefix(k, "c:") && unassignedGroups == 1 {
			label[k] = "No material yet" // one such group: its imported color means nothing to the user
		}
		rows = append(rows, passRow{
			Text: fmt.Sprintf("%d. %s – %s", n+1, label[k], u.describe(ids[k])),
			IDs:  ids[k],
		})
	}
	return rows
}

// describe says what a set of outlines is: closed pieces, dashed lines (with
// their dash count) and loose lines.
func (u *cutUI) describe(ids []int) string {
	pieces, dashes, lines := 0, 0, 0
	seen := map[int]bool{}
	inSet := map[int]bool{}
	for _, id := range ids {
		inSet[id] = true
	}
	for _, id := range ids {
		p := &u.design.Paths[id]
		if p.Closed {
			pieces++
			continue
		}
		if seen[id] {
			continue
		}
		n := 0
		for _, g := range u.design.LineGroup(id) {
			if inSet[g] && !seen[g] {
				seen[g] = true
				n++
			}
		}
		if n > 1 {
			lines++
			dashes += n
		} else {
			lines++
		}
	}
	var parts []string
	if pieces > 0 {
		parts = append(parts, plural(pieces, "piece", "pieces"))
	}
	if lines > 0 {
		s := plural(lines, "line", "lines")
		if dashes > 0 {
			s = plural(lines, "dashed line", "dashed lines") + fmt.Sprintf(" (%d dashes)", dashes)
		}
		parts = append(parts, s)
	}
	return strings.Join(parts, ", ")
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// selectPass highlights every outline of a pass and zooms to them, so even a
// row of tiny dashes can be found. Fit view returns to the whole design.
func (u *cutUI) selectPass(id widget.ListItemID) {
	if id < 0 || id >= len(u.passRows) {
		return
	}
	u.view.SetHighlights(u.passRows[id].IDs)
	u.view.ZoomTo(u.passRows[id].IDs)
}

// ── Materials list ───────────────────────────────────────────────────────────

func (u *cutUI) addMaterial() {
	u.materialDialog("Add material", cutcore.Material{Color: cutcore.Color{R: 200, G: 200, B: 200}}, -1)
}

func (u *cutUI) editMaterial() {
	if u.active < 0 || u.active >= len(u.mats) {
		u.status.SetText("Select a material to edit.")
		return
	}
	u.materialDialog("Edit material", u.mats[u.active], u.active)
}

// materialDialog adds (idx < 0) or edits a material: a name and a swatch color.
func (u *cutUI) materialDialog(title string, m cutcore.Material, idx int) {
	name := widget.NewEntry()
	name.SetText(m.Name)
	name.SetPlaceHolder("e.g. Red cardstock")
	col := m.Color
	swatch := canvas.NewRectangle(color.NRGBA{col.R, col.G, col.B, 255})
	swatch.SetMinSize(fyne.NewSize(48, 28))
	pick := widget.NewButton("Choose color…", func() {
		dialog.NewColorPicker("Material color", "Pick the color shown for this material", func(c color.Color) {
			r, g, b, _ := c.RGBA()
			col = cutcore.Color{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(b >> 8)}
			swatch.FillColor = color.NRGBA{col.R, col.G, col.B, 255}
			swatch.Refresh()
		}, u.win).Show()
	})
	form := dialog.NewCustomConfirm(title, "Save", "Cancel",
		container.NewVBox(widget.NewForm(widget.NewFormItem("Name", name)), container.NewHBox(swatch, pick)),
		func(ok bool) {
			if !ok {
				return
			}
			nm := strings.TrimSpace(name.Text)
			if nm == "" {
				dialog.ShowInformation("Name needed", "Give the material a name.", u.win)
				return
			}
			for i, o := range u.mats {
				if i != idx && strings.EqualFold(o.Name, nm) {
					dialog.ShowInformation("Already exists", "There is already a material called "+o.Name+".", u.win)
					return
				}
			}
			nu := cutcore.Material{Name: nm, Color: col}
			u.resetUndo()
			if idx < 0 {
				u.mats = append(u.mats, nu)
			} else {
				old := u.mats[idx]
				u.mats[idx] = nu
				if u.design != nil { // carry the rename/recolor to assigned outlines
					var ids []int
					for i := range u.design.Paths {
						if u.design.Paths[i].Material == old.Name {
							ids = append(ids, i)
						}
					}
					u.design.Unassign(ids)
					u.design.Assign(ids, nu)
				}
			}
			u.saveMaterials()
			u.commit()
		}, u.win)
	form.Resize(fyne.NewSize(380, 220))
	form.Show()
}

func (u *cutUI) removeMaterial() {
	if u.active < 0 || u.active >= len(u.mats) {
		u.status.SetText("Select a material to remove.")
		return
	}
	m := u.mats[u.active]
	dialog.NewConfirm("Remove material",
		fmt.Sprintf("Remove %q? The %d outlines using it become unassigned.", m.Name, u.countFor(m.Name)),
		func(ok bool) {
			if !ok {
				return
			}
			u.resetUndo()
			if u.design != nil {
				var ids []int
				for i := range u.design.Paths {
					if u.design.Paths[i].Material == m.Name {
						ids = append(ids, i)
					}
				}
				u.design.Unassign(ids)
			}
			u.mats = append(u.mats[:u.active], u.mats[u.active+1:]...)
			u.active = -1
			u.list.UnselectAll()
			u.saveMaterials()
			u.commit()
		}, u.win).Show()
}

func (u *cutUI) loadMaterials() {
	u.mats = defaultMaterials()
	raw := u.app.Preferences().String(prefMaterials)
	if raw == "" {
		return
	}
	var saved []savedMaterial
	if json.Unmarshal([]byte(raw), &saved) != nil || len(saved) == 0 {
		return
	}
	u.mats = u.mats[:0]
	for _, s := range saved {
		u.mats = append(u.mats, cutcore.Material{Name: s.Name, Color: cutcore.Color{R: s.R, G: s.G, B: s.B}})
	}
}

func (u *cutUI) saveMaterials() {
	saved := make([]savedMaterial, len(u.mats))
	for i, m := range u.mats {
		saved[i] = savedMaterial{m.Name, m.Color.R, m.Color.G, m.Color.B}
	}
	if b, err := json.Marshal(saved); err == nil {
		u.app.Preferences().SetString(prefMaterials, string(b))
	}
}

// ── Export ───────────────────────────────────────────────────────────────────

func (u *cutUI) exportPasses() {
	if u.design == nil {
		dialog.ShowInformation("Nothing to export", "Open a design first.", u.win)
		return
	}
	if n := len(u.design.Unassigned()); n > 0 {
		dialog.NewConfirm("Unassigned outlines",
			fmt.Sprintf("%d outlines have no material. They will be exported grouped by their imported color.\n\nExport anyway?", n),
			func(ok bool) {
				if ok {
					u.exportOptions()
				}
			}, u.win).Show()
		return
	}
	u.exportOptions()
}

// Export preferences, remembered between runs.
const (
	prefExportFormat  = "exportFormat" // 0 = DXF, 1 = SVG
	prefExportArrange = "exportArrange"
	prefExportMat     = "exportMat"
	prefExportMargin  = "exportMargin"
	prefExportGap     = "exportGap"
	prefExportDir     = "exportDir"
)

// matSizes are the cutting-area presets. Letter matches the page Silhouette
// Studio itself writes into its SVG exports.
var matSizes = []struct {
	Label string
	W, H  float64
}{
	{"Letter, 8.5 × 11 in", 215.9, 279.4},
	{"12 × 12 in", 304.8, 304.8},
	{"A4, 210 × 297 mm", 210, 297},
	{"12 × 24 in", 304.8, 609.6},
}

// exportPrefs are the export dialog's remembered choices.
type exportPrefs struct {
	Format      int // 0 = DXF, 1 = SVG
	Arrange     bool
	Mat         int
	Margin, Gap string
}

func (u *cutUI) loadExportPrefs() exportPrefs {
	p := u.app.Preferences()
	return exportPrefs{
		Format:  clampIndex(p.IntWithFallback(prefExportFormat, 0), 2),
		Arrange: p.BoolWithFallback(prefExportArrange, true),
		Mat:     clampIndex(p.IntWithFallback(prefExportMat, 0), len(matSizes)),
		Margin:  p.StringWithFallback(prefExportMargin, "10"),
		Gap:     p.StringWithFallback(prefExportGap, "5"),
	}
}

func (u *cutUI) saveExportPrefs(e exportPrefs) {
	p := u.app.Preferences()
	p.SetInt(prefExportFormat, e.Format)
	p.SetBool(prefExportArrange, e.Arrange)
	p.SetInt(prefExportMat, e.Mat)
	p.SetString(prefExportMargin, e.Margin)
	p.SetString(prefExportGap, e.Gap)
}

func (u *cutUI) exportOptions() {
	saved := u.loadExportPrefs()
	format := widget.NewSelect([]string{"DXF (all Silhouette Studio editions)", "SVG (Designer Edition and up)"}, nil)
	format.SetSelectedIndex(saved.Format)

	labels := make([]string, len(matSizes))
	for i, m := range matSizes {
		labels[i] = m.Label
	}
	mat := widget.NewSelect(labels, nil)
	mat.SetSelectedIndex(saved.Mat)

	us := u.units()
	toText := func(mmText string) string { // the saved value is in millimeters
		if mm, err := strconv.ParseFloat(strings.TrimSpace(mmText), 64); err == nil {
			return us.num(mm)
		}
		return mmText
	}
	margin := widget.NewEntry()
	margin.SetText(toText(saved.Margin))
	gap := widget.NewEntry()
	gap.SetText(toText(saved.Gap))

	arrange := widget.NewCheck("Arrange each pass's pieces in a compact cluster", func(on bool) {
		if on {
			mat.Enable()
			gap.Enable()
		} else {
			mat.Disable()
			gap.Disable()
		}
	})
	arrange.SetChecked(saved.Arrange)

	dialog.ShowForm("Export cutting passes", "Choose folder…", "Cancel",
		[]*widget.FormItem{
			widget.NewFormItem("Format", format),
			widget.NewFormItem("Layout", arrange),
			widget.NewFormItem("Mat size", mat),
			widget.NewFormItem("Mat margin ("+us.short()+")", margin),
			widget.NewFormItem("Gap between pieces ("+us.short()+")", gap),
		},
		func(ok bool) {
			if !ok {
				return
			}
			m, err1 := us.parse(margin.Text) // millimeters from here on
			g, err2 := us.parse(gap.Text)
			if err1 != nil || err2 != nil || m < 0 || g < 0 {
				dialog.ShowInformation("Numbers needed", "Enter the margin and gap as a number of "+strings.ToLower(us.label())+", 0 or more.", u.win)
				return
			}
			u.saveExportPrefs(exportPrefs{
				Format: format.SelectedIndex(), Arrange: arrange.Checked, Mat: mat.SelectedIndex(),
				Margin: strconv.FormatFloat(m, 'f', -1, 64), Gap: strconv.FormatFloat(g, 'f', -1, 64),
			})

			ext := "dxf"
			if format.SelectedIndex() == 1 {
				ext = "svg"
			}
			ms := matSizes[clampIndex(mat.SelectedIndex(), len(matSizes))]
			u.chooseFolderAndWrite(ext, cutcore.ExportOptions{
				Arrange: arrange.Checked, MatW: ms.W, MatH: ms.H, Margin: m, Gap: g,
			})
		}, u.win)
}

func clampIndex(i, n int) int {
	if i < 0 || i >= n {
		return 0
	}
	return i
}

func (u *cutUI) chooseFolderAndWrite(ext string, opt cutcore.ExportOptions) {
	dlg := dialog.NewFolderOpen(func(dir fyne.ListableURI, err error) {
		if err != nil {
			dialog.ShowError(err, u.win)
			return
		}
		if dir == nil {
			return
		}
		u.app.Preferences().SetString(prefExportDir, dir.Path())
		u.writeExport(dir.Path(), ext, opt)
	}, u.win)
	// Start where the last export went (SetLocation is safe before Show;
	// Resize is not).
	if last := u.app.Preferences().String(prefExportDir); last != "" {
		if l, err := storage.ListerForURI(storage.NewFileURI(last)); err == nil {
			dlg.SetLocation(l)
		}
	}
	dlg.Show()
}

// writeExport plans the passes, writes the files and reports what happened.
func (u *cutUI) writeExport(dir, ext string, opt cutcore.ExportOptions) {
	base := strings.TrimSuffix(filepath.Base(u.file), filepath.Ext(u.file))
	sheets := cutcore.PlanExport(u.design, opt)
	files, err := cutcore.WriteSheets(dir, base, ext, sheets, opt)
	if err != nil {
		dialog.ShowError(err, u.win)
		return
	}
	var lines []string
	oversize := 0
	for i, f := range files {
		lines = append(lines, fmt.Sprintf("%s  (%d outlines)", filepath.Base(f), len(sheets[i].Paths)))
		oversize += sheets[i].Oversize
	}
	msg := fmt.Sprintf("Wrote %d files to\n%s\n\n%s\n\nOpen each in Silhouette Studio in turn, load that material, and cut.",
		len(files), dir, strings.Join(lines, "\n"))
	if oversize > 0 {
		msg += fmt.Sprintf("\n\n%d piece(s) are larger than the mat and were placed as they are; check them before cutting.", oversize)
	}
	dialog.ShowInformation("Export complete", msg, u.win)
}

var errUnsupported = errors.New("only SVG designs and PNG or JPEG pictures can be opened")

func (u *cutUI) showError(title string, err error) {
	dialog.ShowError(fmt.Errorf("%s: %w", title, err), u.win)
}

// preferences shows the small settings dialog.
func (u *cutUI) preferences() {
	reopen := widget.NewCheck("Open the last design when the app starts", func(on bool) {
		u.app.Preferences().SetBool(prefReopenLast, on)
	})
	reopen.SetChecked(u.app.Preferences().Bool(prefReopenLast))
	unitsSel := widget.NewSelect([]string{unitLabelI, unitLabelM}, nil)
	unitsSel.SetSelected(u.units().label())
	unitsSel.OnChanged = func(sel string) {
		us := unitMM
		if sel == unitLabelI {
			us = unitInch
		}
		u.setUnits(us)
		if u.traceWin != nil {
			u.traceWin.unitsChanged()
		}
	}
	clear := widget.NewButton("Clear recent files", u.clearRecents)
	dialog.NewCustom("Preferences", "Close", container.NewVBox(
		reopen,
		container.NewBorder(nil, nil, widget.NewLabel("Units for lengths"), nil, unitsSel),
		widget.NewLabel(fmt.Sprintf("The last %d designs are listed under File ▸ Open Recent.", maxRecentFiles)),
		clear,
	), u.win).Show()
}

// registerShortcuts installs the keyboard shortcuts once (the menu only shows
// them, and is rebuilt whenever the recent list changes).
func (u *cutUI) registerShortcuts() {
	for _, s := range []struct {
		key fyne.KeyName
		fn  func()
	}{{fyne.KeyO, u.openDesign}, {fyne.KeyE, u.exportPasses}, {fyne.KeyT, u.openPicture}, {fyne.KeyS, u.saveNow}, {fyne.KeyZ, u.undoAssign}, {fyne.KeyY, u.redoAssign}} {
		fn := s.fn
		u.win.Canvas().AddShortcut(&desktop.CustomShortcut{KeyName: s.key, Modifier: fyne.KeyModifierShortcutDefault},
			func(fyne.Shortcut) { fn() })
	}
	u.win.Canvas().AddShortcut(&desktop.CustomShortcut{KeyName: fyne.KeyZ, Modifier: fyne.KeyModifierShortcutDefault | fyne.KeyModifierShift},
		func(fyne.Shortcut) { u.redoAssign() })
}

// commit is refresh plus marking the assignments unsaved, for every change the user makes.
func (u *cutUI) commit() {
	u.note = ""
	u.dirty = true // saved by File > Save, or when the prompt on closing asks
	u.updateTitle()
	u.refresh()
}

// saveAssignments writes the design's assignments beside the design file so
// they survive closing and reopening it. Failure (a read-only folder) is
// reported in the status line and never blocks working.
func (u *cutUI) saveAssignments() {
	if u.design == nil || u.file == "" {
		return
	}
	if err := cutcore.SaveSidecar(u.file, u.design.Snapshot(u.mats)); err != nil {
		u.note = "Could not save assignments: " + err.Error()
	}
}

// restoreAssignments reapplies saved assignments after opening a design and
// returns a short status note. Materials the sidecar knows but this machine's
// list lacks are added, so an assignment never points at nothing.
func (u *cutUI) restoreAssignments() string {
	s, ok := cutcore.LoadSidecar(u.file)
	if !ok {
		return ""
	}
	added := false
	for _, m := range s.Materials {
		if u.materialByName(m.Name) < 0 {
			u.mats = append(u.mats, m)
			added = true
		}
	}
	if added {
		u.saveMaterials()
	}
	restored, missed := u.design.Restore(s, func(name string) (cutcore.Material, bool) {
		if i := u.materialByName(name); i >= 0 {
			return u.mats[i], true
		}
		return cutcore.Material{}, false
	})
	switch {
	case restored == 0 && missed == 0:
		return ""
	case missed > 0:
		return fmt.Sprintf("Restored %d saved assignments; %d no longer match this design.", restored, missed)
	}
	return fmt.Sprintf("Restored %d saved assignments.", restored)
}

func (u *cutUI) materialByName(name string) int {
	for i, m := range u.mats {
		if m.Name == name {
			return i
		}
	}
	return -1
}
