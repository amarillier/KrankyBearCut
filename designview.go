package main

import (
	"image"
	"math"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"cut/internal/cutcore"
)

const (
	viewMargin  = 12.0 // px of space around the fitted design
	hitTolPx    = 6.0  // how close a click must be to a fold/score line
	minZoom     = 0.2
	maxZoom     = 200.0
	minViewSize = 320
)

// designView draws a Design and turns clicks into path IDs. Mouse wheel zooms
// about the pointer, dragging pans, Fit() resets. All methods run on the main
// goroutine (they are Fyne event handlers or called from them).
type designView struct {
	widget.BaseWidget
	d          *cutcore.Design
	zoom       float64
	panX, panY float64
	highlight  int

	// onTap is called with the path ID under a click (-1 for none).
	onTap func(id int, secondary bool)

	raster *canvas.Raster
}

func newDesignView(onTap func(id int, secondary bool)) *designView {
	v := &designView{zoom: 1, highlight: -1, onTap: onTap}
	v.raster = canvas.NewRaster(v.generate)
	v.raster.ScaleMode = canvas.ImageScaleSmooth
	v.raster.SetMinSize(fyne.NewSize(minViewSize, minViewSize))
	v.ExtendBaseWidget(v)
	return v
}

func (v *designView) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(v.raster)
}

// SetDesign shows a new design, fitted to the window.
func (v *designView) SetDesign(d *cutcore.Design) {
	v.d = d
	v.highlight = -1
	v.Fit()
}

// Fit resets zoom and pan so the whole design is visible.
func (v *designView) Fit() {
	v.zoom, v.panX, v.panY = 1, 0, 0
	v.Refresh()
}

// SetHighlight marks one path with a heavier red line (-1 clears it).
func (v *designView) SetHighlight(id int) {
	v.highlight = id
	v.Refresh()
}

// xform is the design→canvas mapping in Fyne units for a w×h widget.
func (v *designView) xform(w, h float64) viewXform {
	f := fitView(v.d, w, h, viewMargin)
	cx, cy := w/2, h/2
	f.scale *= v.zoom
	f.ox = cx + (f.ox-cx)*v.zoom + v.panX
	f.oy = cy + (f.oy-cy)*v.zoom + v.panY
	return f
}

func (v *designView) unitXform() viewXform {
	s := v.Size()
	return v.xform(float64(s.Width), float64(s.Height))
}

// generate is the raster callback; w and h are device pixels.
func (v *designView) generate(w, h int) image.Image {
	s := v.Size()
	bg := theme.Color(theme.ColorNameBackground)
	if s.Width <= 0 || s.Height <= 0 || v.d == nil {
		return renderDesign(nil, w, h, viewXform{scale: 1}, bg, -1)
	}
	k := float64(w) / float64(s.Width) // device pixels per Fyne unit
	f := v.xform(float64(s.Width), float64(s.Height))
	f = viewXform{scale: f.scale * k, ox: f.ox * k, oy: f.oy * k}
	return renderDesign(v.d, w, h, f, bg, v.highlight)
}

func (v *designView) hit(pos fyne.Position) int {
	return hitTest(v.d, v.unitXform(), float64(pos.X), float64(pos.Y), hitTolPx)
}

// Tapped implements fyne.Tappable.
func (v *designView) Tapped(e *fyne.PointEvent) {
	if v.onTap != nil {
		v.onTap(v.hit(e.Position), false)
	}
}

// TappedSecondary implements fyne.SecondaryTappable (right click).
func (v *designView) TappedSecondary(e *fyne.PointEvent) {
	if v.onTap != nil {
		v.onTap(v.hit(e.Position), true)
	}
}

// Scrolled implements fyne.Scrollable: zoom keeping the point under the
// pointer fixed.
func (v *designView) Scrolled(e *fyne.ScrollEvent) {
	if v.d == nil {
		return
	}
	before := v.unitXform()
	anchor := before.toDesign(float64(e.Position.X), float64(e.Position.Y))
	z := v.zoom * math.Exp(float64(e.Scrolled.DY)*0.01)
	v.zoom = math.Max(minZoom, math.Min(maxZoom, z))
	after := v.unitXform()
	x, y := after.toScreen(anchor)
	v.panX += float64(e.Position.X) - x
	v.panY += float64(e.Position.Y) - y
	v.Refresh()
}

// Dragged implements fyne.Draggable: pan.
func (v *designView) Dragged(e *fyne.DragEvent) {
	v.panX += float64(e.Dragged.DX)
	v.panY += float64(e.Dragged.DY)
	v.Refresh()
}

// DragEnd implements fyne.Draggable.
func (v *designView) DragEnd() {}
