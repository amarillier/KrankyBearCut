# KrankyBear Cut - Release Notes

## Unreleased

- Fixed: the Help window still showed the template's placeholder text and About showed a
  placeholder description. Both now show the real text (Help is read from help_en.txt).
- Fixed: the View License, License Information and release-notes links pointed at a `main`
  branch that does not exist on GitHub yet, so they were dead links. They now use the
  repository's default branch.
- A sample picture ships with the app (installed in a samples folder), with File > Open
  Sample Picture and a step-by-step guide in Help and the README: auto-detect it, then try
  different Colors, Blur, Ignore specks, Tolerance, Select every match and Fill holes and see
  exactly what each does. A traced design is saved in Documents/KrankyBear Cut Projects when
  the picture's folder is read-only.
- Help, README and About rewritten to cover every feature, and the app now uses US spelling
  (color, not color) throughout.
- Changing materials no longer saves instantly: Edit > Undo/Redo, File > Save, and a
  prompt (Save / Don't save / Cancel) before opening, tracing or quitting with unsaved
  changes. The Trace Picture window also asks before closing with unsaved shapes.
- The Trace Picture window remembers its size, like the main window.
- The Materials and Cutting passes lists share the right-hand panel with a draggable divider.
  In Trace Picture, auto layers are named by color and the status line totals pieces per
  cardstock, matching the cut list.
- Selecting a pass only zooms in when its pieces are small, and the view returns to where it
  was when you click elsewhere; it no longer leaves the canvas zoomed in.
- Fixed: the red click highlight stayed on a piece after you assigned it, tinting the new
  color so the click looked like it had not worked. It now clears as soon as a material is
  assigned or removed.
- The trace shapes list now counts pieces exactly as the cut list does. Ignore specks
  defaults to 4 mm² (tiny slivers along color edges were inflating piece counts), and
  auto-detected layers rebuild cleanly when Blur or Colors change.
  The two click modes are now described in plain words.
- Trace Picture: turn a PNG or JPEG that has colors but no cut lines into cuttable
  shapes. File > Trace Picture (or drop the picture on the window), set the finished
  width, then click each color region. Tolerance and Blur adjust the selected shape
  live; "every match" picks all areas of a color at once; Subtract takes part of a
  shape back out; Fill holes keeps a layer whole under the one that sits on top.
  Create design writes an SVG of the outlines and opens it for materials and export.
  Colors reduces the picture to a few flat colors (so shading and noise stop
  leaving specks), and Auto-detect makes one whole shape per color, stacked as
  layers: the outline color becomes the full silhouette with the other colors on top.
  The shapes list shows how many separate pieces each shape is cut as; Deselect (or
  Esc) clears the selection. Starting a trace closes any open design first.
  Create design also names each color as a cardstock ("Dark brown cardstock"), reuses
  your own material of that name or adds one, and assigns the pieces, so the passes
  are ready to export.
- Traced designs use the same per-material passes and mat layout as Studio SVGs.
  layout as Studio SVGs.

## Version 0.1.0

First release.

- Open a design from an SVG exported by Silhouette Studio: File > Open Design, drag
  and drop, File > Open Recent (last 10), or reopen the last design at startup
  (File > Preferences).
- Dashed outlines in Studio exports are joined back into continuous cut lines, and a
  dashed fold or score line is treated as one line.
- Define materials (name and color) and click pieces to assign them. Right-click
  clears. A piece's cut-outs follow it. Save with File > Save
  (Ctrl/Cmd+S): the design reopens as you left it, and the app asks about unsaved
  changes before opening another design, starting a trace or quitting.
- Undo and Redo (Edit menu, Ctrl/Cmd+Z and Ctrl/Cmd+Shift+Z) for assignment changes.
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

- DXF import. Designs open from SVG, or from a traced picture.
- Exported files have not yet been checked in every Silhouette Studio edition.
- No direct cutter (USB) control.
