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

	view   *designView
	list   *widget.List
	status *widget.Label
	passes *widget.Label
	inside *widget.Check

	note         string // extra status text, e.g. how many assignments were restored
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
	u.passes = widget.NewLabel("")
	u.passes.Wrapping = fyne.TextWrapWord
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

	passScroll := container.NewVScroll(u.passes)
	passScroll.SetMinSize(fyne.NewSize(0, 130))
	right := container.NewBorder(
		nil,
		container.NewVBox(widget.NewSeparator(), u.status, widget.NewSeparator(),
			widget.NewLabelWithStyle("Cutting passes", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
			passScroll, export),
		nil, nil, matBox)

	left := container.NewBorder(nil, container.NewHBox(fit,
		widget.NewLabel("Click a piece to assign the selected material · right-click removes · wheel zooms · drag pans")),
		nil, nil, u.view)
	split := container.NewHSplit(left, right)
	split.Offset = 0.68
	return split
}

// ── Opening designs ──────────────────────────────────────────────────────────

func (u *cutUI) openDesign() {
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
	u.note = u.restoreAssignments()
	u.recordRecent(path)
	u.view.SetDesign(d)
	u.win.SetTitle(appName + " – " + filepath.Base(path))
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
	u.view.SetHighlight(id)
	if secondary {
		u.design.UnassignPiece(id, u.inside.Checked)
		u.commit()
		return
	}
	if u.active < 0 || u.active >= len(u.mats) {
		u.status.SetText("Select a material in the list first, then click a piece.")
		return
	}
	u.design.AssignPiece(id, u.mats[u.active], u.inside.Checked && u.design.Paths[id].Closed)
	u.commit()
}

func (u *cutUI) assignRemaining() {
	if u.design == nil || u.active < 0 || u.active >= len(u.mats) {
		u.status.SetText("Select a material, then use this to give it every outline that has none yet.")
		return
	}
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
		u.passes.SetText("")
		return
	default:
		total, un := len(u.design.Paths), len(u.design.Unassigned())
		msg := fmt.Sprintf("%d of %d outlines have a material.", total-un, total)
		if u.note != "" {
			msg += " " + u.note
		}
		u.status.SetText(msg)
	}
	u.passes.SetText(u.passSummary())
}

// passSummary lists the cutting passes in the order Sequence will use: one per
// material (or per color for outlines with no material), by first appearance.
func (u *cutUI) passSummary() string {
	var keys []string
	label := map[string]string{}
	count := map[string]int{}
	for i := range u.design.Paths {
		p := &u.design.Paths[i]
		k := p.GroupKey()
		if _, ok := label[k]; !ok {
			keys = append(keys, k)
			if p.Material != "" {
				label[k] = p.Material
			} else {
				label[k] = fmt.Sprintf("Unassigned #%02x%02x%02x", p.Color.R, p.Color.G, p.Color.B)
			}
		}
		count[k]++
	}
	var b strings.Builder
	for i, k := range keys {
		fmt.Fprintf(&b, "%d. %s – %d outlines\n", i+1, label[k], count[k])
	}
	return strings.TrimRight(b.String(), "\n")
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

func (u *cutUI) exportOptions() {
	format := widget.NewSelect([]string{"DXF (all Silhouette Studio editions)", "SVG (Designer Edition and up)"}, nil)
	format.SetSelectedIndex(0)
	margin := widget.NewEntry()
	margin.SetText("10")
	dialog.ShowForm("Export cutting passes", "Choose folder…", "Cancel",
		[]*widget.FormItem{
			widget.NewFormItem("Format", format),
			widget.NewFormItem("Mat margin (mm)", margin),
		},
		func(ok bool) {
			if !ok {
				return
			}
			m, err := strconv.ParseFloat(strings.TrimSpace(margin.Text), 64)
			if err != nil || m < 0 {
				dialog.ShowInformation("Margin", "Enter the margin as a number of millimetres, 0 or more.", u.win)
				return
			}
			ext := "dxf"
			if format.SelectedIndex() == 1 {
				ext = "svg"
			}
			u.chooseFolderAndWrite(ext, m)
		}, u.win)
}

func (u *cutUI) chooseFolderAndWrite(ext string, margin float64) {
	dlg := dialog.NewFolderOpen(func(dir fyne.ListableURI, err error) {
		if err != nil {
			dialog.ShowError(err, u.win)
			return
		}
		if dir == nil {
			return
		}
		u.design.Analyze()
		base := strings.TrimSuffix(filepath.Base(u.file), filepath.Ext(u.file))
		files, err := cutcore.WriteGroupFiles(dir.Path(), base, ext, cutcore.Sequence(u.design), margin)
		if err != nil {
			dialog.ShowError(err, u.win)
			return
		}
		names := make([]string, len(files))
		for i, f := range files {
			names[i] = filepath.Base(f)
		}
		dialog.ShowInformation("Export complete",
			fmt.Sprintf("Wrote %d files to\n%s\n\n%s\n\nOpen each in Silhouette Studio in turn, load that material, and cut.",
				len(files), dir.Path(), strings.Join(names, "\n")), u.win)
	}, u.win)
	dlg.Show()
}

var errUnsupported = errors.New("only SVG designs can be opened so far")

func (u *cutUI) showError(title string, err error) {
	dialog.ShowError(fmt.Errorf("%s: %w", title, err), u.win)
}

// preferences shows the small settings dialog.
func (u *cutUI) preferences() {
	reopen := widget.NewCheck("Open the last design when the app starts", func(on bool) {
		u.app.Preferences().SetBool(prefReopenLast, on)
	})
	reopen.SetChecked(u.app.Preferences().Bool(prefReopenLast))
	clear := widget.NewButton("Clear recent files", u.clearRecents)
	dialog.NewCustom("Preferences", "Close", container.NewVBox(
		reopen,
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
	}{{fyne.KeyO, u.openDesign}, {fyne.KeyE, u.exportPasses}} {
		fn := s.fn
		u.win.Canvas().AddShortcut(&desktop.CustomShortcut{KeyName: s.key, Modifier: fyne.KeyModifierShortcutDefault},
			func(fyne.Shortcut) { fn() })
	}
}

// commit is refresh plus saving the assignments, for every change the user makes.
func (u *cutUI) commit() {
	u.note = ""
	u.saveAssignments()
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
