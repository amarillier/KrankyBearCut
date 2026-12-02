# KrankyBear Cut

Get a multi-color paper-cutting job ready for a Silhouette cutter (Cameo, Portrait).
You decide which paper, card or vinyl each piece is cut from, and KrankyBear Cut writes
**one ready-to-cut file per material**, with that material's pieces gathered together on
a mat. Each file is one pass in Silhouette Studio, so there is no dragging pieces on and
off the canvas, and no digging through layers, between colors.

Two ways to start:

- **Open a design** that already has cut lines (an SVG, for example one exported from
  Silhouette Studio).
- **Trace a picture** (PNG or JPG) that has colors but no cut lines: public domain art,
  an AI-generated image, a photo of a card. Click the colors and the app makes the cut
  lines, instead of tracing, selecting and deleting points by hand.

Cross-platform (Windows, macOS, Linux), built with Go and [Fyne](https://fyne.io).

## What it does

### Plan the passes

- **Materials:** a named list (for example "Red cardstock") with a swatch color.
  Click a material, then click pieces to give them that material. Right-click clears.
  Cut-outs inside a piece follow it. Renaming or recoloring a material updates every
  piece using it.
- **Cutting passes:** one row per material, saying what is in it ("3 pieces, 1 dashed
  line"). Click a pass to outline its pieces in red, and zoom in if they are small.
- **Dashed fold and score lines:** Silhouette Studio exports these as many short dashes.
  The app joins them back into continuous lines and treats a dashed line as one.
- **Undo and Save:** Edit > Undo and Redo step through your assignments. Nothing is
  written until you choose File > Save, and the app asks before you lose unsaved changes.
  Assignments are saved beside the design (`<name>.svg.kbcut.json`) so a job reopens as
  you left it.

### Trace a picture

File > Trace Picture (or drop a `.png` or `.jpg` on the window):

1. Enter how wide the finished piece will be.
2. **Click a color** to make a shape from it (each leaf, each star, the ribbon, the cat),
   or press **Auto-detect shapes** to get one **layer per color**, stacked biggest first:
   the dark outline color becomes the whole silhouette and the other colors sit on top.
3. Fine-tune with the sliders, which change the selected shape straight away:
   **Tolerance** (how close a color must be), **Blur** (smooths grain and JPEG speckle),
   **Colors** (flattens shading into a few solid colors, like converting to 8 colors in
   an old paint program) and **Ignore specks** (drops pieces too small to cut).
4. **Select every match** picks all areas of a color at once. **Fill holes** keeps each
   layer whole so the next color can sit on top. A second click mode **cuts an area out
   of the selected shape**.
5. **Create design** saves the outlines as an SVG beside the picture and opens them. Each
   color is given a cardstock name ("Dark brown cardstock") and its pieces are assigned,
   so the passes are ready to export. The list shows how many separate pieces each shape
   is cut as, and totals them per cardstock like the cut list does.

**Come back to it later:** Create design also saves the trace beside the design. Open the
design and choose **File > Edit Trace of This Design** to get the window back exactly as you
left it. An optional **Overlap / inset** slider grows each layer slightly (for pieces that sit side
by side) or shrinks it (so a thin band of the layer beneath shows, like a mat border). The base
layer keeps its size.

### Try it on the sample

A sample picture (the KrankyBear mascot) is installed in a `samples` folder beside the app
(in a checkout it is `assets/images/KrankyBear.png`). **File > Open Sample Picture**, keep
the suggested width (6 in or 150 mm), press **Auto-detect shapes** and you get about 6 layers and 30
pieces. Then change one setting at a time and watch what happens:

| Change | Layers / pieces |
| --- | --- |
| Auto-detect as it comes (Colors 8, Blur 1, Ignore specks 4) | 6 / about 31 |
| Colors 4 (simplest) | 3 / 22 |
| Colors 12 / 16 (more shades) | 8 / 33 and 10 / 36 |
| Blur 0 / Blur 5 | 28 and 22 pieces |
| Ignore specks 1 / 10 / 20 | 66, 24 and about 18 pieces |
| Easiest to cut: Colors 4, Blur 3, Specks 10 | 3 / 19 |
| Most detail: Colors 12, Blur 0, Specks 1 | 10 / 47 |

Help > Help has the full walk-through, including Tolerance, Select every match and Fill
holes experiments. The traced design is saved in `Documents/KrankyBear Cut Projects`
when the picture's own folder is read-only, as an installed sample's is.

### Export for the cutter

File > Export Passes writes one file per pass:

- **DXF** (works in every Silhouette Studio edition) or **SVG** (Designer Edition and up).
- **Compact layout:** each pass's pieces are gathered into a cluster on a Letter, 12x12,
  A4 or 12x24 mat, turned only when needed, and spilled onto more mats when they do not
  fit. Or turn it off to keep the original positions (for example to line up a fold).
- **Cut order:** inner pieces before the piece around them, with short blade travel.
- Your last format, layout, mat size, margin, gap and folder are remembered.

### Everyday comfort

Open Recent (last 10), reopen the last design at startup, drag and drop, light/dark/system
theme, inches or millimeters (File > Preferences; inches by default on a US system), remembered window sizes (main and trace), Hide All / Show All Windows (View menu and
system tray) to tidy away or find open windows, a system tray menu, and a once-a-day
quiet check for updates.

## Shortcuts

Use Cmd instead of Ctrl on a Mac.

| Action | Shortcut |
| --- | --- |
| Open Design | Ctrl+O |
| Trace Picture | Ctrl+T |
| Open Sample Picture | File menu |
| Save | Ctrl+S |
| Export Passes | Ctrl+E |
| Undo / Redo | Ctrl+Z / Ctrl+Shift+Z (or Ctrl+Y) |
| Deselect a shape (Trace window) | Esc |

Mouse wheel zooms the canvas, drag pans, Fit view resets. Help > Help has the full guide.

## Status

Early. SVG import and picture tracing work; DXF import is planned, as is possibly cutting
directly over USB. The exported files still need checking across Silhouette Studio
editions. Traced outlines are smoothed polygons rather than true curves. See `ReleaseNotes.md`.

## Build

```
build/compile-all.sh        # macOS, Linux and Windows builds, then the installers
build/version.sh 0.2.0      # set the version in ONE place (VERSION); everything else follows
```

The installers (`installerbear.yaml`) ship `assets/i18n`, the release notes and the sample
picture (`assets/images/KrankyBear.png`, installed as `samples/KrankyBear.png`).

See build/ for the scripts (hosts: build/hosts.env.sample) and CLAUDE.md for the conventions.

## Layout

- `internal/cutcore/` - the GUI-free core: path model, SVG import, dash stitching, cut
  sequencing, material assignment, mat layout, DXF/SVG export, and picture tracing
  (`trace.go` color picking and outline tracing, `quantize.go` color reduction,
  `colorname.go` cardstock names).
- `cutui.go`, `undo.go`, `recent.go` - the main window, undo/save and recent files.
- `designview.go`, `designrender.go` - the design canvas.
- `tracewin.go`, `picview.go` - the Trace Picture window and its picture view.
- `samples.go` - finding the bundled sample picture and the projects folder.

# License
See LICENSE - GPL v3
