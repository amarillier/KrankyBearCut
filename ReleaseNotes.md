# KrankyBear Cut - Release Notes

## Version 0.1.0

First release.

- Open a design from an SVG exported by Silhouette Studio: File > Open Design, drag
  and drop, File > Open Recent (last 10), or reopen the last design at startup
  (File > Preferences).
- Dashed outlines in Studio exports are joined back into continuous cut lines, and a
  dashed fold or score line is treated as one line.
- Define materials (name and color) and click pieces to assign them. Right-click
  clears. A piece's cut-outs follow it. Materials and assignments are saved
  automatically, so a design reopens as you left it.
- The Cutting passes list shows one pass per material and what is in each. Click a
  pass to highlight and zoom to its pieces.
- Export one file per pass as DXF (all Silhouette Studio editions) or SVG (Designer
  Edition and up). Pieces are cut inner-before-outer with short blade travel.
- Optional compact layout: each pass's pieces are gathered into a cluster on a Letter,
  12x12, A4 or 12x24 mat, rotated only when needed and spilled onto more mats when
  they do not fit.
- The export dialog remembers format, layout, mat size, margin, gap and folder.
- Pan and zoom with the mouse; drawing is fast even on large designs.

Not yet:

- DXF and picture (PNG, JPG) import. Only SVG opens so far.
- Exported files have not yet been checked in every Silhouette Studio edition.
- No direct cutter (USB) control.
