# KrankyBear Cut

Plan multi-material cutting jobs for Silhouette cutters (Cameo, Portrait). Open a
design, say which paper, card or vinyl each piece is cut from, and export one
ready-to-cut file per material, with the pieces gathered together on a mat. Each file
is one pass in Silhouette Studio, so there is no dragging pieces on and off the
canvas between colors.

Cross-platform (Windows, macOS, Linux), built with Go and [Fyne](https://fyne.io).

## Using it

1. **File > Open Design** (or drag an `.svg` onto the window). An SVG exported from
   Silhouette Studio works.
2. Pick a material, then click pieces to assign it. Right-click clears.
3. Check the **Cutting passes** list. Click a pass to see its pieces.
4. **File > Export Passes**: DXF (every Silhouette Studio edition) or SVG (Designer
   Edition and up), one file per material.
5. Open each file in Silhouette Studio, load that material and cut.

Assignments are saved beside the design (`<name>.svg.kbcut.json`), so a job reopens
as you left it. Help > Help has the full guide.

## Status

Early. SVG import works; DXF and picture (PNG/JPG) import are planned, as is possibly
cutting directly over USB. The exported files still need checking across Silhouette
Studio editions. See `ReleaseNotes.md`.

## Build

```
build/compile-all.sh        # macOS, Linux and Windows builds, then the installers
build/version.sh 0.2.0      # set the version in ONE place (VERSION); everything else follows
```

See build/ for the scripts (hosts: build/hosts.env.sample) and CLAUDE.md for the conventions.

## Layout

- `internal/cutcore/` - the GUI-free core: path model, SVG import, dash stitching,
  cut sequencing, material assignment, mat layout and DXF/SVG export.
- `designview.go`, `designrender.go`, `cutui.go`, `recent.go` - the Fyne interface.

# License
See LICENSE - GPL v3
