package main

import (
	"fyne.io/fyne/v2"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"cut/internal/cutcore"
)

// A white card with a black body, a white cheek on it, and two red stars.
func tracePicture() *image.NRGBA {
	im := image.NewNRGBA(image.Rect(0, 0, 200, 160))
	fill := func(r image.Rectangle, c color.NRGBA) { draw.Draw(im, r, image.NewUniform(c), image.Point{}, draw.Src) }
	fill(im.Bounds(), color.NRGBA{250, 250, 250, 255})
	fill(image.Rect(80, 20, 190, 150), color.NRGBA{20, 20, 20, 255})
	fill(image.Rect(100, 50, 140, 90), color.NRGBA{250, 250, 250, 255})
	fill(image.Rect(10, 20, 40, 50), color.NRGBA{200, 30, 30, 255})
	fill(image.Rect(10, 90, 40, 120), color.NRGBA{200, 30, 30, 255})
	return im
}

func TestTraceWindowClicksMakeShapes(t *testing.T) {
	u, _ := newTestUI(t)
	tw := &traceUI{ui: u, path: filepath.Join(t.TempDir(), "p.png"), src: tracePicture(), mmPerPx: 0.5, sel: -1}
	tw.work = tw.src
	tw.win = u.app.NewWindow("trace")
	tw.win.SetContent(tw.content())
	tw.view.SetImage(tw.src)

	tw.tapped(20, 30)   // first star
	tw.tapped(150, 130) // black body
	if len(tw.regions) != 2 {
		t.Fatalf("regions = %d, want 2", len(tw.regions))
	}
	tw.tapped(25, 40) // already a shape: selects, does not add
	if len(tw.regions) != 2 || tw.sel != 0 {
		t.Errorf("click on existing shape: regions=%d sel=%d", len(tw.regions), tw.sel)
	}

	// Body keeps holes filled by default: cheek sits on top of a whole body.
	body := tw.tracePaths(tw.regions[1])
	if len(body) != 1 {
		t.Errorf("body outlines = %d, want 1 (hole filled)", len(body))
	}
	tw.regions[1].FillHoles = false
	if n := len(tw.tracePaths(tw.regions[1])); n != 2 {
		t.Errorf("with holes kept, body outlines = %d, want 2", n)
	}

	// With the first star selected, ticking "every match" grows it to both stars.
	tw.global.SetChecked(true)
	if n := tw.regions[0].Mask.Count(); n != 2*30*30 {
		t.Errorf("global star pick = %d px, want %d", n, 2*30*30)
	}
}

func TestTraceOutputRoundTripsThroughImport(t *testing.T) {
	u, _ := newTestUI(t)
	tw := &traceUI{ui: u, src: tracePicture(), mmPerPx: 0.5, sel: -1}
	tw.work = tw.src
	tw.win = u.app.NewWindow("trace")
	tw.win.SetContent(tw.content())
	tw.tapped(20, 30)
	tw.tapped(150, 130)

	var paths []cutcore.Path
	for _, r := range tw.regions {
		paths = append(paths, tw.tracePaths(r)...)
	}
	file := filepath.Join(t.TempDir(), "out.svg")
	f, _ := os.Create(file)
	if err := cutcore.WriteSVGPage(f, paths, 100, 80); err != nil {
		t.Fatal(err)
	}
	f.Close()
	if err := u.openPath(file); err != nil {
		t.Fatal(err)
	}
	if len(u.design.Paths) != 2 {
		t.Fatalf("reopened design has %d paths, want 2", len(u.design.Paths))
	}
	lo, hi := u.design.Bounds()
	if hi.X > 100.5 || hi.Y > 80.5 || lo.X < -0.5 {
		t.Errorf("shapes outside the 100x80 mm page: %v..%v", lo, hi)
	}
	// Two colors => two passes, ready for materials.
	if rows := u.buildPassRows(); len(rows) != 2 {
		t.Errorf("passes = %d, want 2", len(rows))
	}
}

// Env-gated: runs the real window over a real picture and saves a screenshot.
func TestTraceWindowSnapshot(t *testing.T) {
	out, img := os.Getenv("CUT_TRACEWIN_SNAPSHOT"), os.Getenv("CUT_TRACE_IMG")
	if out == "" || img == "" {
		t.Skip("set CUT_TRACEWIN_SNAPSHOT and CUT_TRACE_IMG")
	}
	f, err := os.Open(img)
	if err != nil {
		t.Skip(err)
	}
	pic, _, err := image.Decode(f)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	u, w := newTestUI(t)
	src := cutcore.ToNRGBA(pic)
	tw := &traceUI{ui: u, path: img, src: src, mmPerPx: 150.0 / float64(src.Bounds().Dx()), sel: -1}
	tw.win = w
	w.SetContent(tw.content())
	tw.view.SetImage(src)
	tw.blur.SetValue(2)
	tw.settingsChanged(true) // slider end builds the blurred copy
	for _, c := range [][2]int{{337, 90}, {72, 260}, {190, 620}, {215, 360}, {290, 300}, {450, 470}, {420, 650}} {
		tw.tapped(c[0], c[1])
	}
	tw.sel = -1
	tw.tol.SetValue(14) // cheek vs paper: tight tolerance (no shape selected, so only new clicks use it)
	tw.tapped(430, 280)
	tw.list.Select(len(tw.regions) - 1)
	w.Resize(fyne.NewSize(1100, 760))
	fo, err := os.Create(out)
	if err != nil {
		t.Fatal(err)
	}
	defer fo.Close()
	if err := png.Encode(fo, w.Canvas().Capture()); err != nil {
		t.Fatal(err)
	}
	for _, r := range tw.regions {
		t.Logf("%-10s %7d px  %s", r.Name, r.Mask.Count(), tw.sizeOf(r))
	}
}

// Env-gated: auto-detect on a real picture; saves the window and the layered result.
func TestTraceAutoDetectSnapshot(t *testing.T) {
	out, img := os.Getenv("CUT_AUTO_OUT"), os.Getenv("CUT_TRACE_IMG")
	if out == "" || img == "" {
		t.Skip("set CUT_AUTO_OUT (a directory) and CUT_TRACE_IMG")
	}
	f, err := os.Open(img)
	if err != nil {
		t.Skip(err)
	}
	pic, _, err := image.Decode(f)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	u, w := newTestUI(t)
	src := cutcore.ToNRGBA(pic)
	tw := &traceUI{ui: u, path: img, src: src, mmPerPx: 150.0 / float64(src.Bounds().Dx()), sel: -1}
	tw.win = w
	w.SetContent(tw.content())
	tw.view.SetImage(src)
	if k := os.Getenv("CUT_COLORS"); k != "" {
		n, _ := strconv.Atoi(k)
		tw.colors.SetValue(float64(n))
	}
	tw.runAutoDetect()
	w.Resize(fyne.NewSize(1100, 760))
	save := func(name string, im image.Image) {
		fo, err := os.Create(filepath.Join(out, name))
		if err != nil {
			t.Fatal(err)
		}
		defer fo.Close()
		png.Encode(fo, im)
	}
	save("auto_window.png", w.Canvas().Capture())

	d := &cutcore.Design{}
	for _, r := range tw.regions {
		for _, p := range tw.tracePaths(r) {
			p.ID = len(d.Paths)
			p.Material = r.Name
			d.Paths = append(d.Paths, p)
		}
		t.Logf("%-22s %7d px %s", r.Name, r.Mask.Count(), tw.sizeOf(r))
	}
	d.Analyze()
	v := fitView(d, 800, 800, 10)
	save("auto_layers.png", renderDesign(d, 800, 800, v, color.White, nil))
}

func TestAutoDetectMakesLayersAndSkipsBackground(t *testing.T) {
	u, _ := newTestUI(t)
	tw := &traceUI{ui: u, src: tracePicture(), mmPerPx: 0.5, sel: -1}
	tw.work = tw.src
	tw.win = u.app.NewWindow("trace")
	tw.win.SetContent(tw.content())
	tw.view.SetImage(tw.src)
	tw.colors.SetValue(3) // white page, black body, red stars
	tw.runAutoDetect()

	if len(tw.regions) != 2 {
		t.Fatalf("auto-detect made %d shapes, want 2 (body + stars; the page is skipped)", len(tw.regions))
	}
	// Biggest first: the black body (110x130 px) under the stars.
	body, stars := tw.regions[0], tw.regions[1]
	if body.Color.R > 60 {
		t.Errorf("first layer color = %v, want the dark body", body.Color)
	}
	if !body.FillHoles {
		t.Error("layers must be cut whole")
	}
	if n := stars.Mask.Count(); n < 2*30*30-20 || n > 2*30*30 { // color reduction may nick square corners
		t.Errorf("both stars should be one layer: %d px, want about %d", n, 2*30*30)
	}
	if stars.pieces != 2 {
		t.Errorf("stars layer reports %d pieces, want 2 separate pieces", stars.pieces)
	}
	if n := len(tw.tracePaths(body)); n != 1 {
		t.Errorf("body outlines = %d, want 1 whole silhouette under the cheek", n)
	}
}

func TestDeselectAndPieceCount(t *testing.T) {
	u, _ := newTestUI(t)
	tw := &traceUI{ui: u, src: tracePicture(), mmPerPx: 0.5, sel: -1}
	tw.work = tw.src
	tw.win = u.app.NewWindow("trace")
	tw.win.SetContent(tw.content())
	tw.view.SetImage(tw.src)
	tw.tapped(20, 30)
	tw.global.SetChecked(true) // grows the selected star to both stars
	r := tw.regions[0]
	if r.pieces != 2 {
		t.Errorf("pieces = %d, want 2", r.pieces)
	}
	if !strings.Contains(tw.status.Text, "2 separate pieces") {
		t.Errorf("status should reassure about 2 pieces: %q", tw.status.Text)
	}
	tw.deselect()
	if tw.sel != -1 || !strings.Contains(tw.status.Text, "Nothing selected") {
		t.Errorf("deselect: sel=%d status=%q", tw.sel, tw.status.Text)
	}
}

func TestTracingClosesOpenDesign(t *testing.T) {
	u, _ := newTestUI(t)
	u.setDesign(testDesign(), filepath.Join(t.TempDir(), "old.svg"))
	if u.design == nil {
		t.Fatal("setup")
	}
	u.showTraceWindow("x.png", tracePicture(), 0.5)
	if u.design != nil || u.file != "" {
		t.Error("starting a trace should leave the main window empty")
	}
	if u.traceWin == nil {
		t.Error("trace window should be open")
	}
}

func TestAutoAssignNamesCardstockFromTracedColors(t *testing.T) {
	u, _ := newTestUI(t)
	tw := &traceUI{ui: u, src: tracePicture(), mmPerPx: 0.5, sel: -1}
	tw.work = tw.src
	tw.win = u.app.NewWindow("trace")
	tw.win.SetContent(tw.content())
	tw.tapped(20, 30)   // red star
	tw.tapped(150, 130) // black body
	var paths []cutcore.Path
	var colors []cutcore.Color
	for _, r := range tw.regions {
		paths = append(paths, tw.tracePaths(r)...)
		colors = append(colors, r.Color)
	}
	file := filepath.Join(t.TempDir(), "out.svg")
	f, _ := os.Create(file)
	if err := cutcore.WriteSVGPage(f, paths, 100, 80); err != nil {
		t.Fatal(err)
	}
	f.Close()
	if err := u.openPath(file); err != nil {
		t.Fatal(err)
	}
	before := len(u.mats)
	u.autoAssignByColor(colors)

	if left := len(u.design.Unassigned()); left != 0 {
		t.Errorf("%d outlines still have no material", left)
	}
	have := map[string]int{}
	for _, p := range u.design.Paths {
		have[p.Material]++
	}
	if have["Red cardstock"] == 0 || have["Black cardstock"] == 0 {
		t.Errorf("materials = %v, want Red and Black cardstock", have)
	}
	if len(u.mats) != before {
		t.Errorf("Red/Black cardstock already exist, so none should be added (%d -> %d)", before, len(u.mats))
	}
	if rows := u.buildPassRows(); len(rows) != 2 || !strings.Contains(rows[0].Text+rows[1].Text, "cardstock") {
		t.Errorf("pass rows = %+v", rows)
	}
	// Saved: reopening restores the same assignments.
	u2 := newCutUI(u.app, u.win)
	if err := u2.openPath(file); err != nil {
		t.Fatal(err)
	}
	if len(u2.design.Unassigned()) != 0 {
		t.Error("assignments were not saved with the design")
	}
}

func TestPieceCountMatchesOutlinesWrittenWhenHolesFilled(t *testing.T) {
	// A black ring with a black dot inside the hole: with holes filled the dot is
	// a separate piece (2 outlines), not "a hole" of the ring.
	im := image.NewNRGBA(image.Rect(0, 0, 100, 100))
	paint := func(r image.Rectangle, c color.NRGBA) { draw.Draw(im, r, image.NewUniform(c), image.Point{}, draw.Src) }
	white, black := color.NRGBA{250, 250, 250, 255}, color.NRGBA{20, 20, 20, 255}
	paint(im.Bounds(), white)
	paint(image.Rect(10, 10, 90, 90), black)
	paint(image.Rect(25, 25, 75, 75), white)
	paint(image.Rect(45, 45, 55, 55), black)
	u, _ := newTestUI(t)
	tw := &traceUI{ui: u, src: im, mmPerPx: 0.5, sel: -1}
	tw.work = tw.src
	tw.win = u.app.NewWindow("trace")
	tw.win.SetContent(tw.content())
	tw.global.SetChecked(true) // dot + ring are one region
	tw.tapped(12, 12)
	r := tw.regions[0]
	if got := len(tw.tracePaths(r)); r.pieces != got {
		t.Errorf("pieces=%d but %d outlines are written", r.pieces, got)
	}
	if r.pieces != 2 {
		t.Errorf("pieces = %d, want 2 (the ring and the dot)", r.pieces)
	}
}

func TestAutoLayersFollowTheirColorWhenBlurOrColorsChange(t *testing.T) {
	u, _ := newTestUI(t)
	tw := &traceUI{ui: u, src: tracePicture(), mmPerPx: 0.5, sel: -1}
	tw.work = tw.src
	tw.win = u.app.NewWindow("trace")
	tw.win.SetContent(tw.content())
	tw.view.SetImage(tw.src)
	tw.colors.SetValue(3)
	tw.runAutoDetect()
	if len(tw.regions) != 2 {
		t.Fatalf("setup: %d layers", len(tw.regions))
	}
	byColor := func() (dark, red *traceRegion) {
		for _, r := range tw.regions {
			if r.Color.R < 60 {
				dark = r
			} else if r.Color.R > 150 && r.Color.G < 100 {
				red = r
			}
		}
		return
	}
	dark0, red0 := byColor()
	if dark0 == nil || red0 == nil {
		t.Fatal("setup: expected a dark and a red layer")
	}
	darkBefore, redBefore := dark0.Mask.Count(), red0.Mask.Count()

	tw.blur.SetValue(2)
	tw.settingsChanged(true)
	dark, red := byColor()
	if dark == nil || red == nil || len(tw.regions) != 2 {
		t.Fatalf("blur change lost or confused layers: %d layers, dark=%v red=%v", len(tw.regions), dark != nil, red != nil)
	}
	// Blur softens edges before colors are reduced, so a layer may gain or lose a
	// few pixels all round, but it is still that color's layer.
	for _, c := range []struct {
		name          string
		before, after int
	}{{"dark", darkBefore, dark.Mask.Count()}, {"red", redBefore, red.Mask.Count()}} {
		if c.after < c.before*7/10 || c.after > c.before*2 {
			t.Errorf("%s layer went from %d to %d px after blur 2", c.name, c.before, c.after)
		}
	}

	tw.colors.SetValue(1) // colors off: layers become ordinary clicks, none vanish
	tw.settingsChanged(true)
	if len(tw.regions) != 2 {
		t.Fatalf("turning Colors off changed the number of shapes to %d", len(tw.regions))
	}
	for i, r := range tw.regions {
		if r.Mask.Count() == 0 {
			t.Errorf("shape %d is empty after turning Colors off", i)
		}
		if r.Pal != nil {
			t.Errorf("shape %d should now be an ordinary shape", i)
		}
	}
}

func TestSubtractModeCutsAreaOutOfSelectedShape(t *testing.T) {
	u, _ := newTestUI(t)
	tw := &traceUI{ui: u, src: tracePicture(), mmPerPx: 0.5, sel: -1}
	tw.work = tw.src
	tw.win = u.app.NewWindow("trace")
	tw.win.SetContent(tw.content())
	tw.view.SetImage(tw.src)
	tw.global.SetChecked(false)
	tw.tapped(150, 130) // black body (cheek is white, so it is a hole)
	body := tw.regions[0]
	before := body.Mask.Count()
	tw.mode.SetSelected(modeSubtract)
	if !strings.Contains(tw.status.Text, "Subtracting") {
		t.Errorf("status should explain subtract mode: %q", tw.status.Text)
	}
	tw.sel = 0
	tw.tapped(100, 100) // click on the body again: its own color, so that area comes out
	if body.Mask.Count() >= before {
		t.Errorf("subtract did not remove anything: %d -> %d", before, body.Mask.Count())
	}
	if len(tw.regions) != 1 {
		t.Errorf("subtract must not create shapes: %d", len(tw.regions))
	}
}

func TestDefaultIgnoreSpecksIsPracticalCuttingSize(t *testing.T) {
	u, _ := newTestUI(t)
	tw := &traceUI{ui: u, src: tracePicture(), mmPerPx: 0.5, sel: -1}
	tw.work = tw.src
	tw.win = u.app.NewWindow("trace")
	tw.win.SetContent(tw.content())
	if tw.specks.Value != 4 {
		t.Errorf("default Ignore specks = %v mm², want 4", tw.specks.Value)
	}
}

func TestTraceStatusSummarisesCardstockTotalsLikeTheCutList(t *testing.T) {
	u, _ := newTestUI(t)
	tw := &traceUI{ui: u, src: tracePicture(), mmPerPx: 0.5, sel: -1}
	tw.work = tw.src
	tw.win = u.app.NewWindow("trace")
	tw.win.SetContent(tw.content())
	tw.view.SetImage(tw.src)
	tw.colors.SetValue(3)
	tw.runAutoDetect()
	if !strings.Contains(tw.status.Text, "Cardstock:") || !strings.Contains(tw.status.Text, "Black 1") {
		t.Errorf("status should total pieces per cardstock: %q", tw.status.Text)
	}
	if !strings.Contains(tw.regions[0].Name, "Black") {
		t.Errorf("auto layers should be named by their color: %q", tw.regions[0].Name)
	}
	tw.autoMat.SetChecked(false)
	if strings.Contains(tw.status.Text, "Cardstock:") {
		t.Errorf("no cardstock summary when naming is off: %q", tw.status.Text)
	}
}

func TestTraceWindowRemembersItsSize(t *testing.T) {
	u, _ := newTestUI(t)
	if got := traceWindowSize(u.app); got.Width != defaultTraceWinW || got.Height != defaultTraceWinH {
		t.Errorf("default size = %v", got)
	}
	u.showTraceWindow("x.png", tracePicture(), 0.5)
	tw := u.traceWin
	tw.win.Resize(fyne.NewSize(930, 640))
	tw.saveGeometry()
	if got := traceWindowSize(u.app); got.Width != 930 || got.Height != 640 {
		t.Errorf("remembered size = %v, want 930x640", got)
	}
	// A later trace opens at that size.
	tw.force = true
	tw.win.Close()
	u.showTraceWindow("y.png", tracePicture(), 0.5)
	if got := u.traceWin.win.Canvas().Size(); got.Width != 930 || got.Height != 640 {
		t.Errorf("new trace window size = %v, want 930x640", got)
	}
	// Nonsense saved values fall back to the default.
	u.app.Preferences().SetFloat(prefTraceWinW, 12)
	u.app.Preferences().SetFloat(prefTraceWinH, 99999)
	if got := traceWindowSize(u.app); got.Width != defaultTraceWinW || got.Height != defaultTraceWinH {
		t.Errorf("bad saved size gave %v", got)
	}
}

// Selecting an auto-detect layer loads its settings (Tolerance 6, every match) into
// the controls; the NEXT click must still use the defaults, not those.
func TestSelectingAShapeDoesNotChangeSettingsForNewClicks(t *testing.T) {
	u, _ := newTestUI(t)
	tw := &traceUI{ui: u, src: tracePicture(), mmPerPx: 0.5, sel: -1}
	tw.work = tw.src
	tw.win = u.app.NewWindow("trace")
	tw.win.SetContent(tw.content())
	tw.view.SetImage(tw.src)
	tw.colors.SetValue(3)
	tw.runAutoDetect()

	tw.selectRegion(0) // an auto layer: Tolerance 6, every match
	if !tw.global.Checked || tw.tol.Value != 6 {
		t.Fatalf("selecting a layer should show its own settings; got tol %v global %v", tw.tol.Value, tw.global.Checked)
	}
	tw.tapped(5, 5) // the white page: not part of any layer
	r := tw.regions[len(tw.regions)-1]
	if r.Add.Global || r.Add.Tol != 45 {
		t.Errorf("new shape inherited the selected layer's settings: tol %v global %v", r.Add.Tol, r.Add.Global)
	}

	// A control the user moves by hand DOES become the default for later clicks.
	tw.deselect()
	tw.tol.SetValue(20)
	tw.tapped(150, 20) // dark body edge region already a layer? use a fresh spot instead
	tw.tapped(120, 70) // the white cheek inside the body
	r = tw.regions[len(tw.regions)-1]
	if r.Add.Tol != 20 {
		t.Errorf("hand-set tolerance was not used for the next shape: %v", r.Add.Tol)
	}
	if got := tw.session(); got.Tolerance != 20 || got.Global {
		t.Errorf("session should save the click defaults, got tol %v global %v", got.Tolerance, got.Global)
	}
}
