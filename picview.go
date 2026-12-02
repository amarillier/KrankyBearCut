package main

import (
	"image"
	"image/color"
	"math"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// picView shows a picture with a translucent overlay marking the selected
// regions. Wheel zooms about the pointer, dragging pans, Fit() resets. All
// methods run on the main goroutine.
type picView struct {
	widget.BaseWidget
	img        *image.NRGBA
	overlay    *image.NRGBA // same size as img; alpha marks regions
	zoom       float64
	panX, panY float64
	onTap      func(x, y int)
	raster     *canvas.Raster
}

func newPicView(onTap func(x, y int)) *picView {
	v := &picView{zoom: 1, onTap: onTap}
	v.raster = canvas.NewRaster(v.generate)
	v.raster.ScaleMode = canvas.ImageScaleSmooth
	v.raster.SetMinSize(fyne.NewSize(minViewSize, minViewSize))
	v.ExtendBaseWidget(v)
	return v
}

func (v *picView) CreateRenderer() fyne.WidgetRenderer { return widget.NewSimpleRenderer(v.raster) }

func (v *picView) SetImage(img *image.NRGBA) {
	v.img, v.overlay = img, nil
	v.Fit()
}

// SetPicture swaps the shown pixels (same size) without resetting zoom or pan.
func (v *picView) SetPicture(img *image.NRGBA) { v.img = img; v.Refresh() }

// SetOverlay replaces the region overlay (nil clears it).
func (v *picView) SetOverlay(o *image.NRGBA) { v.overlay = o; v.Refresh() }

func (v *picView) Fit() {
	v.zoom, v.panX, v.panY = 1, 0, 0
	v.Refresh()
}

// xform maps image pixels to widget (Fyne unit) coordinates.
func (v *picView) xform() viewXform {
	s := v.Size()
	w, h := float64(s.Width), float64(s.Height)
	if v.img == nil || w <= 0 || h <= 0 {
		return viewXform{scale: 1}
	}
	iw, ih := float64(v.img.Bounds().Dx()), float64(v.img.Bounds().Dy())
	sc := math.Min((w-2*viewMargin)/iw, (h-2*viewMargin)/ih)
	if sc <= 0 {
		sc = 1
	}
	f := viewXform{scale: sc, ox: (w - sc*iw) / 2, oy: (h - sc*ih) / 2}
	cx, cy := w/2, h/2
	f.scale *= v.zoom
	f.ox = cx + (f.ox-cx)*v.zoom + v.panX
	f.oy = cy + (f.oy-cy)*v.zoom + v.panY
	return f
}

// generate is the raster callback; w and h are device pixels.
func (v *picView) generate(w, h int) image.Image {
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	bg := color.NRGBAModel.Convert(theme.Color(theme.ColorNameBackground)).(color.NRGBA)
	for i := 0; i < len(out.Pix); i += 4 {
		out.Pix[i], out.Pix[i+1], out.Pix[i+2], out.Pix[i+3] = bg.R, bg.G, bg.B, 255
	}
	s := v.Size()
	if v.img == nil || s.Width <= 0 {
		return out
	}
	k := float64(w) / float64(s.Width)
	f := v.xform()
	sc, ox, oy := f.scale*k, f.ox*k, f.oy*k
	b := v.img.Bounds()
	for py := 0; py < h; py++ {
		iy := int(math.Floor((float64(py) - oy) / sc))
		if iy < 0 || iy >= b.Dy() {
			continue
		}
		for px := 0; px < w; px++ {
			ix := int(math.Floor((float64(px) - ox) / sc))
			if ix < 0 || ix >= b.Dx() {
				continue
			}
			so := v.img.PixOffset(ix, iy)
			r, g, bl := int(v.img.Pix[so]), int(v.img.Pix[so+1]), int(v.img.Pix[so+2])
			if a := v.img.Pix[so+3]; a < 255 { // show transparency as the paper white
				t := int(a)
				r, g, bl = (r*t+255*(255-t))/255, (g*t+255*(255-t))/255, (bl*t+255*(255-t))/255
			}
			if v.overlay != nil {
				oo := v.overlay.PixOffset(ix, iy)
				if a := int(v.overlay.Pix[oo+3]); a > 0 {
					r = (r*(255-a) + int(v.overlay.Pix[oo])*a) / 255
					g = (g*(255-a) + int(v.overlay.Pix[oo+1])*a) / 255
					bl = (bl*(255-a) + int(v.overlay.Pix[oo+2])*a) / 255
				}
			}
			o := out.PixOffset(px, py)
			out.Pix[o], out.Pix[o+1], out.Pix[o+2] = uint8(r), uint8(g), uint8(bl)
		}
	}
	return out
}

func (v *picView) pixelAt(pos fyne.Position) (int, int, bool) {
	if v.img == nil {
		return 0, 0, false
	}
	f := v.xform()
	x := int(math.Floor((float64(pos.X) - f.ox) / f.scale))
	y := int(math.Floor((float64(pos.Y) - f.oy) / f.scale))
	b := v.img.Bounds()
	return x, y, x >= 0 && y >= 0 && x < b.Dx() && y < b.Dy()
}

// Tapped implements fyne.Tappable.
func (v *picView) Tapped(e *fyne.PointEvent) {
	if x, y, ok := v.pixelAt(e.Position); ok && v.onTap != nil {
		v.onTap(x, y)
	}
}

// Scrolled implements fyne.Scrollable: zoom keeping the point under the pointer fixed.
func (v *picView) Scrolled(e *fyne.ScrollEvent) {
	if v.img == nil {
		return
	}
	before := v.xform()
	ax, ay := (float64(e.Position.X)-before.ox)/before.scale, (float64(e.Position.Y)-before.oy)/before.scale
	v.zoom = math.Max(minZoom, math.Min(maxZoom, v.zoom*math.Exp(float64(e.Scrolled.DY)*0.01)))
	after := v.xform()
	v.panX += float64(e.Position.X) - (after.scale*ax + after.ox)
	v.panY += float64(e.Position.Y) - (after.scale*ay + after.oy)
	v.Refresh()
}

// Dragged implements fyne.Draggable: pan.
func (v *picView) Dragged(e *fyne.DragEvent) {
	v.panX += float64(e.Dragged.DX)
	v.panY += float64(e.Dragged.DY)
	v.Refresh()
}

// DragEnd implements fyne.Draggable.
func (v *picView) DragEnd() {}
