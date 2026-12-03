# KrankyBear Cut - Release Notes

## Future ideas

In rough order:

- Check the exported DXF and SVG files in every Silhouette Studio edition (Basic, Designer,
  Business) and note any differences here. (Being tested now.)
- Line-art clipart (black and white drawings): each cut piece would be an enclosed white area
  plus its outline, out to the outer edge of the line (the whole dog head including its black
  outline); the black lines themselves are not cut. Tiny areas such as paws, toes and short
  separator lines would be merged into the larger neighbor, since cardstock cannot show that
  detail. Clicking an area already works. Plan: an Auto-detect for line art (one piece per
  enclosed area, which today misses some); a Line edge choice (Inner / Center / Outer) that
  measures the line width and grows each piece into the line only; a Merge small areas
  setting; and a click mode that adds an area to the selected shape. A second sample picture (line
  art, with its own guided exercise) once we have one that is free to ship. No line drawing or
  editing, so a large gap in a line would still leak.
- Warnings for fragile pieces: flag pieces that are too thin or too small to cut cleanly.
- A paper estimate per cardstock ("Dark brown: about half a sheet").
- Undo and redo inside the Trace Picture window.
- Keep a draft of an unfinished trace (today a trace closed without Create design is lost).
- Smaller ideas: mirror for iron-on vinyl; true curve fitting (fewer points, smoother cuts);
  blade and force notes per material; an on-screen assembly view next to the original picture;
  a stepped inset for concentric designs (each layer smaller than the one below); remember the
  Materials / Cutting passes divider position; a modifier key for trackpad zoom; scale down very
  large pictures.
- DXF import. Designs open from SVG and traced pictures today, which covers most designs, so
  this is lower priority.
- Direct cutter (USB) control. A niche feature: worth it only if it proves useful.

## Version 0.2.0 - December 02, 2026

- Fixed: after choosing a shape (especially an Auto-detect layer, which uses Tolerance 6 and
  "Select every match"), the next click on the picture made a new shape with those same
  settings and could select every similar area at once. New clicks now always use the settings
  you last set yourself; choosing a shape only shows that shape's own values.
- Edit a trace later: Create design now saves the trace beside the design
  (`<name>.svg.kbtrace.json`: the picture, every slider and every shape with its clicks). Open
  the design and choose File > Edit Trace of This Design to bring the window back exactly as
  you left it, adjust it and create the design again. If the picture has moved the app asks you
  to find it. Creating over the same file clears the old material assignments, which belonged
  to the old outlines.
- Fixed: tracing the same picture twice could give slightly different outlines (the order the
  edges were walked was random), so Edit Trace did not reproduce exactly what was saved. Tracing
  is now deterministic.
- Overlap / inset: an optional Trace Picture setting (off by default). Slide right to grow every
  layer except the base by a fraction of a millimeter, for pieces that sit side by side (Fill
  holes off). Slide left to shrink them, so a thin band of the layer beneath shows around each
  upper layer, like the border of a mat. The base layer always keeps its size.
- Units: File > Preferences > Units for lengths switches between inches and millimeters. The
  first time, the app picks inches on a US system and millimeters elsewhere. It applies to the
  Trace Picture finished width (which converts what you typed when you change the unit), shape
  and picture sizes, Ignore specks, and the export margin and gap. Files are still written in
  millimeters.
- View > Hide All Windows and View > Show All Windows (also in the system tray menu). Hide All
  hides the main window and every window left open (Trace Picture, Help, About, Release Notes,
  Update). Show All brings back exactly those, or, when nothing was hidden, raises every open
  window, which finds a Help or About window left open behind the main window. A window you had
  closed stays closed.

## Version 0.1.0

First release.

### Designs, materials and passes

- Open a design from an SVG exported by Silhouette Studio: File > Open Design, drag and drop,
  File > Open Recent (last 10), or reopen the last design at startup (File > Preferences).
- Dashed outlines in Studio exports are joined back into continuous cut lines, and a dashed
  fold or score line is treated as one line.
- Define materials (name and color) and click pieces to assign them. Right-click clears. A
  piece's cut-outs follow it.
- Undo and Redo (Edit menu, Ctrl/Cmd+Z and Ctrl/Cmd+Shift+Z) for assignment changes. Save with
  File > Save (Ctrl/Cmd+S): the design reopens as you left it, and the app asks about unsaved
  changes before opening another design, starting a trace or quitting.
- The Cutting passes list shows one pass per material and what is in each. Click a pass to
  outline its pieces; the view zooms in only when they are small, and returns to where it was
  when you click elsewhere.
- The Materials and Cutting passes lists share the right-hand panel with a draggable divider.
  Pan and zoom with the mouse; drawing is fast even on large designs.

### Trace Picture

- Turn a PNG or JPEG that has colors but no cut lines into cuttable shapes: File > Trace
  Picture (or drop the picture on the window), set the finished width, then click each color
  region.
- Tolerance and Blur adjust the selected shape live. "Select every match" picks all areas of
  a color at once. A second click mode cuts an area out of the selected shape. Fill holes keeps
  a layer whole under the one that sits on top. Deselect (or Esc) clears the selection.
- Colors reduces the picture to a few flat colors so shading and noise stop leaving specks, and
  Ignore specks (default 4 mm²) drops pieces too small to cut.
- Auto-detect makes one whole shape per color, stacked as layers: the outline color becomes the
  full silhouette with the other colors on top. Layers rebuild cleanly when Blur or Colors change.
- The shapes list shows how many separate pieces each shape is cut as, and the status line totals
  the pieces per cardstock exactly as the cut list does.
- Create design writes an SVG of the outlines and opens it. Each color is named as a cardstock
  ("Dark brown cardstock"); your own material of that name is reused or one is added, and the
  pieces are assigned, so the passes are ready to export. Traced designs use the same per-material
  passes and mat layout as Studio SVGs.
- Starting a trace closes any open design first. The Trace Picture window remembers its size and
  asks before closing with unsaved shapes. A traced design is saved in Documents/KrankyBear Cut
  Projects when the picture's folder is read-only.
- A sample picture ships with the app (installed in a samples folder): File > Open Sample
  Picture, with a step-by-step guide in Help and the README to try different settings.

### Export

- Export one file per pass as DXF (all Silhouette Studio editions) or SVG (Designer Edition and
  up). Pieces are cut inner-before-outer with short blade travel.
- Optional compact layout: each pass's pieces are gathered into a cluster on a Letter, 12x12, A4
  or 12x24 mat, rotated only when needed and spilled onto more mats when they do not fit.
- The export dialog remembers format, layout, mat size, margin, gap and folder.

### Help and fixes

- Help, README and About describe every feature, and the app uses US spelling throughout.
- Fixed: Help and About showed the template's placeholder text, and the License and release-notes
  links pointed at a `main` branch that does not exist on GitHub yet. They now show the real text
  and use the repository's default branch.
- Fixed: the red click highlight stayed on a piece after you assigned it, tinting the new color
  so the click looked like it had not worked.
