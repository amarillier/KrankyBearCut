# KrankyBear Cut

Cross-platform Fyne app, created from the KrankyBear template.

- Names live in build/app.env; the version in VERSION (build/version.sh X.Y.Z).
- Build: build/compile-all.sh; installers via installerbear.yaml (kbinstallerbear).
- Windows software-OpenGL fallback: internal/startup/mesa_fallback*.go, assets/mesa-win.
- Keep go 1.27.x / Fyne 2.8.x; run build/tools/dep-scan.sh before releases.

## What this app is (KrankyBear Cut)

Plans multi-material paper-cutting jobs for Silhouette cutters. A design (SVG, or a PNG/JPG
traced by clicking colors) is split by material into one DXF/SVG file per cardstock; each
file is one pass in Silhouette Studio. The user is a US developer; the main end user (his
wife) cuts layered cardstock pictures, looks at the original image on screen (no printing),
and works in inches. US English spelling everywhere ("color", never "colour").

## Where things live

- `internal/cutcore/` - GUI-free core: model, SVG import, dash stitching, sequencing,
  materials, mat layout, DXF/SVG export. Picture tracing: `trace.go` (Pick, Trace, Mask:
  CleanSpecks/Dilate/Erode), `quantize.go` (k-means color reduction), `colorname.go`.
- Main window: `cutui.go`, `undo.go` (undo, dirty flag, Save prompts), `recent.go`.
- Canvas: `designview.go`, `designrender.go`. Trace window: `tracewin.go`, `picview.go`,
  `tracesession.go` (`.kbtrace.json`, Edit Trace). `units.go` (inches/mm), `samples.go`,
  `windows.go` (Hide All / Show All tracker).
- User text: `assets/i18n/help_en.txt`, `about_en.txt`, `license_en.txt`, `updates_en.txt`,
  and `ReleaseNotes.md`. Each is **duplicated** (`internal/i18n/embedded_defaults/`,
  `assets/ReleaseNotes.md`): edit one, copy to the other. Tests fail if they differ.
- Help and About are read through `internal/i18n` (`help.go` calls `helpDocument()`); never
  hard-code their text in Go.

## Rules learned the hard way (all have tests)

- Lengths are stored and written in **millimeters**; `units.go` only changes display/typing.
- Every show/hide of an app window goes through `windowShow`/`windowHide` (`windows.go`).
- Tracing must be deterministic (no map-order dependence); `TestTraceIsDeterministic`.
- GitHub links use `/blob/HEAD/` (the repo may have no `main` branch).
- Cache anything that asks the OS for the locale (`lang.SystemLocale` spawns a process).
- Code that edits text with `index()` must search from the right offset, then check the diff
  (a bad edit once duplicated 100 lines of help and deleted two release-note bullets).
- After changing docs/UI text, look at the real window (a headless render is fine).
- The sample-guide numbers in Help/README (e.g. 6 layers / ~31 pieces) were measured on
  `assets/images/KrankyBear.png`; re-measure if tracing or auto-detect changes.

## Status (version 0.2.0 in progress; 0.1.0 released)

Done: SVG import, materials, passes, per-material DXF/SVG export with mat layout, undo/save
prompts, Trace Picture (click or Auto-detect layers, color reduction, cardstock naming),
Edit Trace, Overlap/inset, units, sample picture, Hide All/Show All, real Help/About.
Next: the user's wife tests the full chain on Windows (trace -> save -> open in Silhouette
Studio -> cut -> assemble). Fix what she finds before adding features.

## Roadmap (agreed order; keep this list current)

1. Verify exports in real Silhouette Studio editions (Basic/Designer/Business): size, units
   (DXF is mm), orientation, dashed fold lines. [being tested by the user and his wife]
2. Line-art clipart (black/white drawings). The wife's wanted result (2026-12-03): the black
   lines are NOT cut as separate pieces; each cut piece is the white area PLUS its outline, out
   to the OUTER edge of the line (dog head = whole white head + black outline). Tiny areas
   (paws, toes, short separator lines) are too small for cardstock: absorb them into the larger
   neighbor ("a body with paws is enough"). Already works: clicking an enclosed area (Auto-detect
   misses some areas, clicking each is easy). Plan: (a) line-art Auto-detect = one piece per
   enclosed light area, skip outside background; (b) Line edge Inner/Center/OUTER, Outer the
   default for line art: measure line width (stroke width via distance transform), grow each
   piece into the line only (geodesic dilate limited to dark pixels, so corners stay crisp);
   (c) "Merge small areas" threshold that unions a small piece into its neighbor with the
   longest shared border (opposite of Ignore specks, which drops); (d) click mode that ADDS an
   area to the selected shape; (e) Close small gaps only if a real leak appears. Lines: she has no pen in
   her cutter and probably wants none (maybe added by hand later) -> no black layer/pen export
   unless she asks. Second sample: test/LineArtDogCat.png (gitignored, only local) is the test
   picture; do NOT bundle it unless its license is known (use a CC0/own drawing instead). Also
   test/cat-and-dog-sharing-a-heart.png (talerie.com, CC BY-NC 4.0 per its page: non-commercial +
   credit; NOT bundled, test only: NC conflicts with a GPL app others may redistribute). It is a
   good stress test: yarn ball hatching, broken heart, open tail/whisker lines, tiny areas;
   assets/images/KrankyBearLineArt.svg/.png is our own original line-art bear (drawn from
   scratch for this, safe to ship; NOT yet wired in as a sample); a second sample needs a samples submenu/chooser (findSample finds one picture today) and a
   Help exercise measured after Auto-detect/Outer exist. Overlapping
   neighbors are expected with Outer; the mat layout separates them. No line drawing/editing.
3. Fragile/tiny piece warnings (flag pieces thinner or smaller than a cuttable size).
4. Paper estimate per cardstock ("Dark brown: about half a sheet").
5. Undo/redo inside the Trace window.
6. Autosave a draft of an unfinished trace (today a trace closed without Create design is lost).
7. Smaller ideas: mirror for iron-on vinyl; true curve fitting (fewer points, smoother cuts);
   blade/force notes per material; on-screen assembly view next to the original picture
   (printing is NOT needed); a stepped (cumulative) inset for concentric designs; remember the
   Materials/Passes divider position; modifier key to zoom on trackpads; scale down huge
   pictures; convert remaining British spellings in old code comments.
8. Low priority: DXF import (SVG + picture tracing cover most designs); direct USB cutter
   control (niche).

## Releasing

`build/version.sh X.Y.Z`, write `## Version X.Y.Z` notes (newest first; "Future ideas" stays
at the top), `build/compile-all.sh`, commit, tag/release. The user pushes (`git push allanm`)
and releases; do not push.

---

# KrankyBear Fyne app — conventions & hard-won lessons

This is a cross-platform Go + Fyne v2 desktop app template (macOS, Windows, Linux).
Projects are created by copying this template and running `build/new-app.sh "KrankyBear New App
Name" "Icon.png"`. The notes below are conventions the author wants in **every**
project plus gotchas that cost real debugging time — apply them proactively when
building new features so we don't rediscover them.

## Fyne threading: `fyne.Do` is mandatory

`FyneApp.toml` sets `[Migrations] fyneDo = true`. **Every UI update from a non-main
goroutine must be wrapped in `fyne.Do(func(){ ... })`** (label/icon/table refresh,
slider value, menu rebuild, window show/hide). Examples: playback/state callbacks,
folder/library scans, progress tickers, and anything fired from a system-tray
callback (tray callbacks run off the main goroutine).

`fyne.Do` (wait=false) **enqueues** onto the main loop's func queue once the app is
running — it does *not* run inline — and the queue is drained only after
`glfwPollEvents` returns. Two consequences we rely on:
- **Never mutate/replace a window or the main menu from inside its own callback.**
  Defer it with `fyne.Do`. Rebuilding the main menu inside a menu item's click
  crashes macOS (`NSMenu _updateForTracking … unrecognized selector`) because the
  native menu is still tracking. Use `fyne.Do(func(){ win.SetMainMenu(...) })`.
  (Pattern: checkable View-menu toggles that rebuild the menu to update checkmarks.)

## Quitting cleanly (this bit us hard — "app not responding" hang on Windows)

Do teardown in this exact order and **stop background work first**:

```
func (u *ui) quit() {
    u.stopTicker()                       // stop any perpetual fyne.Do tickers FIRST
    saveMainWindowGeometry(u.app, u.win) // persist size (see below)
    u.player.Stop()                      // stop audio / release resources
    u.app.Quit()
}
```

- Call `quit()` **directly on the main thread** from the window close-intercept and
  the main-menu Quit item. From the **system-tray** Quit item, wrap it:
  `func(){ fyne.Do(u.quit) }` (tray is off-main).
- **A long-lived ticker goroutine that calls `fyne.Do` every N ms must be stoppable
  and stopped before `Quit()`.** Give it a `done chan struct{}` + `sync.Once`;
  `select` on it in the loop.
- Also explicitly close child windows (Help/About/Update) if you track them.

### NEVER fire a callback while holding a mutex (this caused a Windows quit hang)

The single nastiest bug we hit: a `Player` held `p.mu` and called its `OnChange`
callback under the lock. `OnChange` was `func(){ fyne.Do(u.refreshNowPlaying) }`, and
`refreshNowPlaying` calls `Player.Current()` which locks `p.mu` **again**. Normally
`fyne.Do` *enqueues* (deferred), so the callback runs later after the lock is freed —
fine. But **on the main goroutine during a window/menu callback, `fyne.Do` runs
INLINE**, so the callback executes synchronously and re-locks `p.mu` on the same
goroutine → self-deadlock. Symptoms were maddening: tray Quit always worked (tray
callbacks are off-main, so `fyne.Do` enqueues), X/menu Quit hung intermittently
(main goroutine, inline), and it differed standalone-vs-installed.

**Rule: compute under the lock, `Unlock()`, *then* fire `OnChange`/`OnPlayCounted`.**
Never call user callbacks (or anything that might re-enter your own locks) while
holding a lock. Have internal `*Locked` helpers NOT fire; their callers fire after
unlocking.

Debugging a Windows hang (release `.exe` has no console): add a watchdog goroutine in
`quit()` that, after ~4s, writes `runtime.Stack(buf, true)` (all goroutines) to a
temp file — on a clean quit the process exits first so no file appears; if it hangs,
the file shows exactly which goroutine is blocked and on what. (Or `go run .` in
PowerShell for a console + Ctrl+Break.)

## System tray + main menu (mirror them)

Provide the same actions in the **main menu** and the **system-tray menu**:
Show/Hide all windows, About, Help, Check for Update, License, Play/Pause, Prev, Next, Stop, Quit. Tray setup goes through
`a.(desktop.App).SetSystemTrayMenu/Icon`. All tray callbacks wrap bodies in
`fyne.Do`.

## Hide all / show all windows (+ pause)

- A menu/tray action and a **boss-key hotkey** (default **Alt+H**; avoid Cmd+H,
  macOS reserves it) hide the main window **and every open secondary window
  together**, and **pause audio** where the app plays sound.
- **No hotkey to show/resume** (by design): reveal via tray/menu, then press play.
  Canvas shortcuts only fire on a focused window, so a hidden window can't be
  un-hidden by hotkey anyway.
- Fyne has no `Window.IsVisible()`. Track "open" state yourself (a small registry of
  managed windows with an `open` flag; show*/close-intercept set it) so show-all
  restores exactly the set that was open.
- Also offer **Alt+P** play/pause as a quick media hotkey.

## Window size persistence

Remember and restore the **main window size** across launches via `a.Preferences()`
(`SetFloat`/`FloatWithFallback`), with sanity bounds (e.g. 400×300 floor, 8000²
ceiling). Restore in `main()` via `win.Resize(...)`, save in `quit()`. **Size only —
Fyne has no reliable cross-platform window position/display restore.** Don't attempt
position.

## About / Help / Update dialogs

- Icons: `canvas.ImageFillContain` at **256px** (`ImageFillOriginal` renders the
  source's native size, which is too big) via branding.go's
  `newBrandingDialogImage` -- don't hand-roll `canvas.NewImageFromResource` +
  `ImageFillOriginal` in about.go/update.go, that's the bug this replaced.
  Keep these windows small (About ~480×620, Update ~480×420).
- **Update checker** uses the normal app icon when the version is current or an
  update is available, and the **HardHat** icon when the **local build is newer than
  the latest published release** (compare `appVersion` vs the release tag with
  hashicorp/go-version).
- **Throttle update checks so they're not invasive.** Do ONE automatic check on the
  first launch each day (silent unless an update is found), and keep an
  always-available manual "Check for Updates" in the Help + tray menus.
  go-update-checker supports this directly:
  - `updatechecker.SetCheckStatePath(<per-user dir>/latestcheck-<App>.json)` — store
    the cache beside the app's other per-user data (os.UserConfigDir()/<App>/, where
    Fyne also keeps preferences). Use a **repo-specific filename** (the library
    caches only tag/name, not which repo, so a bare latestcheck.json could clash).
  - Automatic launch check: `updatechecker.New(..., minDaysInterval=1, ...)`, run in
    a goroutine, and only pop the dialog if an update is available.
  - Manual check: `minDaysInterval=0` (never throttled — always hits GitHub).
  - **The checker is UNAUTHENTICATED and reads `/releases/latest`.** So for it to
    work the GitHub repo must be **public** AND have a **published Release** — a
    plain git *tag* is not enough, and a private repo 404s on everything. Symptom
    if missing: it silently reports "you are running the latest version" (empty
    RemoteTag). Also surface the "ahead" case (local newer than the release →
    HardHat bear) in BOTH the manual and the auto launch check.
  Proven in ../TaniumQuest internal/ui/updatecheck.go.

## Release Notes viewer (releasenotes.go)

Same singleton-window pattern as About/Help/Update (`SetCloseIntercept` →
`Hide()`, not `Close()`), wired into both the Help menu and tray menu ("mirror
them" above) right after the plain Help item. Reads
`ReleaseNotes.md`/`.txt` (and their all-lowercase `releasenotes.md`/`.txt`
spellings, since Linux's filesystem is case-sensitive and not every
KrankyBear-family project necessarily named the file identically) from
disk **at runtime**, not embedded via `go:embed` — release notes only
grow over a project's life (one real KrankyBear project's is already close to
400KB), and an embed bakes that size into every build permanently whether or
not the window is ever opened. Rendered through Fyne's own built-in
`widget.NewRichTextFromMarkdown` (no new dependency, confirmed present in Fyne
v2.8.1's `widget/markdown.go`) — a plain `.txt` still reads fine as plain
paragraphs through it, so this is a strict upgrade over `widget.NewLabel` even
for a project that never writes real Markdown.

**Checks two directories relative to the running executable, in order: `""`
(flat) and `"assets"`.** This matters because this template's own
package.sh/.iss do NOT install ReleaseNotes.txt to the same relative location
on every OS — a real, easy-to-miss inconsistency worth knowing before
retrofitting this onto any sibling project:
- Windows (Inno `[Files] DestDir: "{app}"`) and Linux (`.deb`/`.rpm` via fpm,
  `/opt/<App>/ReleaseNotes.txt`) both land it **flat, directly beside the
  binary**.
- macOS (`package.sh`'s `.app` bundle build) lands it at
  `Contents/MacOS/assets/ReleaseNotes.txt` — one directory **below** the
  binary at `Contents/MacOS/<name>`, inside the same `assets/` folder icons
  and i18n packs already use there.

If neither is found (a standalone binary copied without its accompanying
files — a real, expected case, not a bug), the window says so plainly with a
link to the project's GitHub page, rather than silently showing nothing or
shelling out to the OS's default text viewer/editor (deliberately avoided —
most installers do this, and it reads as an afterthought bolted onto the app
rather than a real part of it).

**The file read + `NewRichTextFromMarkdown` build both happen in a
background goroutine, not inline in `showReleaseNotes`.** Found the hard
way: on a project whose release notes file is already close to 400KB, doing
both synchronously before the window even appeared froze the whole app (a
macOS spinning-wait-cursor) for several seconds — this runs on the main
goroutine (a Help-menu click) or one already wrapped in `fyne.Do` (the tray
item), so blocking there blocks everything. The fix: show the window
immediately with a small loading indicator
(`widget.NewLabel`+`widget.NewProgressBarInfinite`), do the read/parse in a
plain `go func(){...}()`, then swap `scroll.Content` to the real
`*widget.RichText` and call `scroll.Refresh()` inside `fyne.Do` once it's
ready. Call `loadingBar.Stop()` before dropping it, so its animation
goroutine doesn't keep running after it's no longer shown. Most projects'
release notes stay small enough that this is imperceptible either way —
this only matters once one grows large — but it costs nothing to always do
it this way, so don't skip it "because this project's release notes are
small" when retrofitting elsewhere.

**`scroll.Refresh()` alone is NOT enough to make the swap actually appear
on screen — a real bug, found via hands-on testing 2026-09-14, not a
hypothetical.** The symptom: the window opens with the loading indicator,
the real content finishes loading correctly in the background, but never
visibly appears — until something else happens (closing and reopening the
window, or clicking the menu item a *second* time while it's already
open), at which point the already-loaded content suddenly shows up
"almost instantly". Root-caused by reading Fyne v2.8.1's own source, not
guessed: `internal/widget/scroller.go`'s `scrollContainerRenderer.Refresh()`
re-associates `Objects()[0]` with the new content and calls `Layout()` —
correct, but neither of those touches the **canvas's own dirty flag**.
The actual repaint trigger is the canvas's `Refresh(obj)` method
(`internal/driver/common/canvas.go`: pushes to a refresh queue and calls
`SetDirty()`) — exactly what the 60Hz paint loop's `CheckDirtyAndClear()`
gates a repaint on (`internal/driver/glfw/loop.go`). Without it, the
content swap is correct in memory but never gets painted until something
else incidentally marks the canvas dirty. **Fix: add one more line inside
the same `fyne.Do`, right after `scroll.Refresh()`:**
`releaseNotesWindow.Canvas().Refresh(scroll)` — `fyne.Canvas.Refresh(CanvasObject)`
is the real, public API for "this object's content changed, please
repaint it" (`canvas.go` in the fyne module root), not a hack. General
lesson for any future in-place content swap in a Fyne app: a widget's own
`.Refresh()` doesn't guarantee a repaint when you've mutated its content
out from under an already-rendered tree — the canvas's own `Refresh(obj)`
does, and this class of bug isn't caught by Fyne's headless
`test.NewApp()`/`test.NewWindow()` test harness either (its canvas
doesn't appear to gate a real paint the same way), so it can pass every
unit test and still be broken in the real app.

**Retrofitting onto an existing (non-template-derived) project:** copy
`releasenotes.go` verbatim, then verify — don't assume — that project's own
package.sh/.iss actually uses the same flat-Windows/Linux,
assets-subdir-macOS split before trusting `releaseNotesSearchDirs` as-is;
grep that project's own packaging script for `ReleaseNotes.txt` first (as
this template's own history did) rather than copying the search-dir list on
faith. Also update `help.go`'s "Release Notes" mention if it still points at
"Check for Updates" from before this existed.

## Windows EXE icon (`.syso` via go-winres)

The Windows file icon comes from `rsrc_windows_amd64.syso`, built by `go-winres make`
from `winres/winres.json`. Two rules:
1. **`go-winres make` needs a normal PNG ≤256×256.** It rejects large source PNGs
   ("image size too big") and PNG-compressed `.ico` ("image: unknown format"). So
   `winres.json` points at a 256px `<icon>-win.png` (build/new-app.sh generates it with
   `sips`).
2. **Regenerate the `.syso` — don't let it go stale.** `compile-win.sh` runs
   `go-winres make --arch amd64` on the Mac before syncing, so icon/version changes
   always reach the build. (`go install github.com/tc-hib/go-winres@latest`.)

The **runtime window/taskbar icon** is separate (Fyne `win.SetIcon` from bundled.go)
and unaffected by the `.syso`. Windows Explorer also caches EXE icons, so a correct
rebuild may still show the old icon until the cache refreshes.

## go-gl/glfw module path is hardcoded in two places — keep it in sync with go.mod

`compile-windows.ps1` and `prepare-deps.ps1` each have an explicit
`go mod download github.com/go-gl/gl github.com/go-gl/glfw/vX.Y/glfw` line, on top
of the plain `go mod download` that already runs first — this is meant as an early,
clear failure for the OpenGL modules specifically, not the thing that actually
fetches them. **The `vX.Y` here is a literal string, not something Go resolves for
you**, so when a Fyne upgrade bumps the pinned `github.com/go-gl/glfw/vA.B/glfw`
version in `go.mod` (e.g. `v3.3` → `v3.4`), these two lines don't move with it and
start failing with `go: module github.com/go-gl/glfw/vX.Y/glfw: not a known
dependency` — even though the build is otherwise fine, since the bare `go mod
download` right before it already pulled the correct version. **Whenever `go.mod`'s
go-gl/glfw version changes, grep both `.ps1` files for `glfw/v` and update the
hardcoded path to match** (bit KrankyBearInstallerBear on 2026-09-03: `go.mod` had
moved to `v3.4` but both scripts still said `v3.3`).

## Mesa3D OpenGL fallback (Windows) — optional, off by default

Fyne needs real hardware OpenGL to create its window at all — on a VM or
locked-down host without one, this crashes/hangs with a bare "Fyne error:
window creation error" instead of anything actionable. `internal/startup`
(ported from `../TaniumMigrator`, also in `../KrankyBearCommander`) probes
real OpenGL via a hidden GLFW window **before** `app.New()`/`NewWithID()`
(GLFW allows only one Init/Terminate cycle per process, shared with Fyne's
own driver — this ordering is not optional), and on failure moves a bundled
Mesa3D software renderer (`opengl32.dll` + `libgallium_wgl.dll`) next to the
exe and relaunches itself once (`-mesa-gl-fallback`) so Windows' DLL search
order picks it up. **Rasterizer (updated 2026-10-13, back-ported from
`../TaniumMigrator`/`../TaniumClientMigrator`):** the default is Mesa's fast
`llvmpipe` (`GALLIUM_DRIVER=llvmpipe`). Forcing `softpipe` always — what this
template used to do — made software rendering needlessly slow; softpipe is now
used only when the CPU lacks SSE4.1 (the conservative hypervisor vCPU class,
e.g. Proxmox kvm64/qemu64, where llvmpipe's per-CPU JIT hangs after the first
frame), or on request. Overrides, all checked on every launch: the
`-mesa-gl-compat` flag or `mesa-fallback\.force-mesa-compat` marker forces
softpipe; `-mesa-gl-performance` or `.force-mesa-performance` forces llvmpipe
even on a conservative CPU; `.force-mesa-fallback` skips the hardware probe.
Each marker has a `.sample` file in `assets/mesa-win/` (rename to enable; the
text inside is never read). The About window shows which path is in use
(`startup.MesaFallbackActive()`).

The decision logic lives in `internal/startup/mesa_fallback_logic.go` with every
Windows-only call injected (`mfEnv`), so `mesa_fallback_logic_test.go` runs it on
any OS; only the real probe, DLL move and relaunch in `mesa_fallback_windows.go`
need a Windows host to exercise.

**This is wired into `main.go` unconditionally** (a `-mesa-gl-fallback` flag
+ `-mesa-gl-compat`/`-mesa-gl-performance` flags + `startup.EnsureWindowsOpenGLReady(...)` call), but is inert by default: the
actual Mesa DLLs are gitignored (`*.dll`) and **not** shipped in this
template or committed to any project's own repo — only the small
`assets/mesa-win/MESA_VERSION` (the pinned upstream build, currently
`26.1.6` from `pal1000/mesa-dist-win`'s `-release-mingw.7z` releases) and
the three `.force-mesa-*.sample` marker files (see above; `.force-mesa-fallback`
skips the probe and forces software rendering, e.g. on a golden VM template) travel
with the template. To
actually enable the fallback for a given project: extract
`x64/opengl32.dll` and `x64/libgallium_wgl.dll` from that Mesa release into
`assets/mesa-win/`, and the existing `compile-win.sh` step + Inno `[Files]`
entries pick them up automatically (`skipifsourcedoesntexist` means the
installer still builds fine for a project that never adds them). A project
that's Linux/macOS-only, or doesn't care about no-GL VMs, needs to do
nothing — the no-op `!windows` build and the missing DLLs mean this never
does anything on its own.

**`get-mesa.sh`** (repo root, ported from `../TaniumMigrator` 2026-08-13)
automates checking for and fetching newer Mesa releases instead of doing the
above by hand: `./get-mesa.sh` compares `assets/mesa-win/MESA_VERSION`
against the latest GitHub release and stages the two DLLs under
`mesa-staging/<version>/` for manual Windows testing (never touches
`assets/mesa-win/` on its own); `--check` just reports whether a newer
version exists; `--install` copies the staged DLLs into `assets/mesa-win/`
and bumps `MESA_VERSION`, but only after you confirm (y/N prompt) you've
actually tested them on a real no-GPU Windows host; `--zip` (combine with
`--install`, or run standalone anytime) builds `bin/mesa-fallback.zip` — the
portable-build download — as a `mesa-fallback/` folder containing both DLLs
plus `MESA_VERSION` and the three `.force-mesa-*.sample` files, mirroring the Inno staging above. `-h`
for the full flag list. `mesa-staging/` is gitignored; `get-mesa.sh` itself
is carved out of the template's blanket `*.sh` gitignore rule. **Attribution (2026-10-13):** `tools/fetch_mesa_licenses.sh [version]`
(run by `get-mesa.sh --install`) fetches Mesa's own licence texts for the pinned version from its release tag into
`assets/mesa-win/licenses/` plus `MESA-LICENSE.rst`, and writes `MESA-NOTICE.txt` (names Mesa, the mesa-dist-win packaging and the LLVM that is
built into `libgallium_wgl.dll` for llvmpipe). These small files ARE tracked, unlike the DLLs; the Inno script, `installerbear.yaml`,
`compile-all.sh`'s bundle and the portable zip all ship them beside the DLLs, and About points to the notice. Re-run the script after every
Mesa update so the texts match the version shipped. `tools/check_mesa_updates.sh` (exit 2 = a newer
release exists) runs from `compile-all.sh` (`--skip-mesa-check`, `--ignore-mesa-update`), which also runs
`dep-scan` if available, `go vet`/`go test` (`--skip-tests`), and stages `bin/mesa-fallback/` + `mesa-fallback.zip`. Linux builds use
`-tags x11` (no Wayland backend, which needs a newer libwayland than older distributions have).

**Document this for the end user, not just in this file.** Both this
template's own `README.md` ("Cross-platform support" → Windows) and
`help.go` (a "WINDOWS: SOFTWARE OPENGL FALLBACK" section, once the app has
real help text and isn't all `TODO` placeholders — see ../KrankyBearCommander's
`help.go` for the section to mirror) should say: it's automatic, invisible
on a normal machine with working hardware OpenGL, and only engages on a VM
or locked-down host that has none. Also note the one manual step worth
knowing: if the automatic switch can't complete (e.g. a non-writable install
directory), or to skip the one-time probe-and-relaunch delay outright on a
host already known to need it (a golden VM image reused for many identical
no-GPU VMs), manually moving `opengl32.dll` and `libgallium_wgl.dll` out of
the installed `mesa-fallback` folder and into the same folder as the `.exe`
itself makes the fallback active from that machine's very first launch,
with no probing at all. Any project's `ReleaseNotes.txt` should carry a
one-line mention the first time this fallback (or `get-mesa.sh`) ships or is
newly documented for it, same as any other user-facing change.

**Keep `opengl.go`'s `go-gl/glfw` major version matched to whatever Fyne's
own desktop driver imports** — check
`fyne.io/fyne/v2/internal/driver/glfw/*.go` in the module cache for the
current import path (currently `go-gl/glfw/v3.4/glfw`, matching this
template's own `go.mod`). Fyne switched its driver from
`go-gl/glfw/v3.3/glfw` to `v3.4/glfw` in 2.8.0 (for default Wayland
support); a probe left on the old major version builds fine on its own but
fails the *link* the moment both v3.3 and v3.4 end up in the same binary —
two cgo packages each compiling their own copy of the same C GLFW sources,
so the linker sees the same C symbol names twice ("duplicate symbol" on
macOS, "multiple definition" on Windows/Linux). `go build`/`go vet` on a
single package won't catch this; it only surfaces at actual link time on
each platform, so re-verify with a real build (including a Windows
cross-build) after any future Fyne version bump, in this template and in
every already-created project copied from it before this note existed
(confirmed and fixed this way while upgrading KrankyBearProcessMiner to
2.8.1, 2026-09-02).

**If retrofitting an already-existing (non-template-derived) project**: copy
`internal/startup/*` verbatim (window-title string in `opengl.go` is
already generic, no per-app text to change), wire the flag + call into
`main.go` the same way, add the `compile-win.sh` copy block and the Inno
`[Files]`/`[UninstallDelete]` entries — check whether that project's own
`.iss` already does a blanket `assets\*` wildcard copy (needs the
`Excludes: "mesa-win\*"` addition, this template's own `.iss` does) or lists
assets individually like `../TaniumMigrator`'s (doesn't need it).

**Found and fixed while adding this (2026-08-05):** this template's own
`Inno/KrankyBearTemplate.iss` `[UninstallRun]` Parameters string was
truncated (missing its closing quotes and a `Flags:` clause) — would fail
ISCC compilation outright. Already-created projects copied from this
template before the fix likely have the same truncated line; check
`[UninstallRun]` in any of them before next building their installer.

## Linux desktop integration

`package.sh` installs, for both `.deb` and `.rpm`:
- `/usr/share/applications/<name>.desktop`
- `/usr/share/icons/hicolor/256x256/apps/<name>.png` (reuse the 256px `-win.png`)
- a best-effort post-install hook running `update-desktop-database` /
  `gtk-update-icon-cache`.

`.desktop` `Name`/`Comment`/`Categories` come from `build-config.sh`
(`KB_PROJECT_TITLE`, `KB_DESKTOP_COMMENT`, `KB_DESKTOP_CATEGORIES`) so the template
stays generic.

## Renaming for a new project

`build/new-app.sh "New App Name" "Icon.png"` rewrites text/identifiers/icons across the
tree, including the build/package scripts: `krankybear-template` → `krankybear-<name>`
and bare `template`/`template.exe`/`-o template` → `<shortname>` in compile-*.sh,
package.sh, mkAllZip.sh. It also generates the 256px `<icon>-win.png`, repoints
`winres.json`, and regenerates the `.syso`. Keep new template-wide tooling generic so
it survives the rename.

**Customize the PROSE that build/new-app.sh does NOT touch** (it only rewrites
names/identifiers/icons/scripts). After renaming a new project, edit:
- `help.go` — the `helpText` block and the header label (placeholder in the template).
- `README.md` — description + Features (placeholder in the template).
- `about.go` — the `description` label (placeholder: "A cross-platform Fyne application").
- `ReleaseNotes.txt` — title line + the version/feature list.
- `FyneApp.toml` — the `[Development]`/`[Release]` HelperText if you use it.
These carry placeholder content on purpose; leaving them stale is how a previous
project's wording (e.g. a file-diff tool's help) leaks into a new app.

## i18n (planned — prepare, don't retrofit)

Internationalization via `assets/i18n` language packs is a wanted future capability;
build with it in mind (avoid hard-coding user-facing strings where cheap). Reference
implementation: **../TaniumGeminatus** (its Go files + `assets/i18n/` cover about,
help, license, update-checker, and normal app prompts). Don't implement until asked.

## gopsutil process sampling: some "cheap" fields fork a subprocess (macOS)

If a project periodically samples the full process list (Task Manager/Activity
Monitor-style apps), don't assume every `gopsutil/v4/process.Process` field getter is
a cheap struct/syscall read. On Darwin, `Name`, `Ppid`, `CPUPercent`, `MemoryPercent`,
`MemoryInfo`, `Cmdline`, and `CreateTime` come from a `sysctl`/`kinfo_proc` read —
cheap. **`Status()` forks a `ps` subprocess per call** (`callPsWithContext` in
gopsutil's `process_darwin.go`). Calling it for every process on every sample tick
means one `ps` fork per process per tick. In KrankyBearProcessMiner this alone
sustained >30% CPU at a 2s interval with ~400-600 processes; moving it to an
on-demand fetch (only for the single currently-selected/displayed process, via a
`FetchProcessDetail`-style helper that opens its own `process.Process` handle rather
than touching the sampler's cached one) dropped steady-state CPU to ~9%.

**Rule:** in a periodic sampler, fetch only the fields the *list view* renders for
every row, every tick. Anything shown only in a detail/selected-item pane (cmdline,
start time, status, or any other field you haven't verified is syscall-only) should
be fetched on demand for that one item instead of batched into the per-tick loop.
Check a gopsutil field's actual platform implementation before trusting it's a cheap
read — some quietly shell out.

### gopsutil `cpu.Info()` clock speed: don't trust a naive `<= 0` check

On Apple Silicon, `cpu.Info()[i].Mhz` doesn't cleanly return `0` when it can't report
real clock speed (there's no fixed clock speed to report — Apple Silicon scales
dynamically). Confirmed empirically on an M4 Pro: it returns `Mhz=4`, some other
meaningless counter, not `0`. A naive `if mhz <= 0 { return "N/A" }` check misses
this and silently renders `4/1000 = "0.00 GHz"` — worse than N/A, because it looks
like a real (if oddly precise) reading. **Use a realistic floor instead of exactly
0** — e.g. 100 MHz, since no real desktop/laptop CPU has run slower than that in
decades — to catch garbage values whatever they happen to be, not just literal
zero. Same caution applies to any other gopsutil field known to be unreliable on a
given platform: verify what it actually returns there rather than assuming it fails
cleanly.

## Build / verify habits

- `go build ./...` and `go vet ./...` after changes. On macOS the linker prints
  `ld: warning: ignoring duplicate libraries: '-lobjc'` — harmless, ignore it.
- Launch-test the GUI headlessly to catch init crashes (run a few seconds, confirm
  the process stays up). Prefer a small `*_test.go` for non-GUI core logic (DB,
  ratings, version compare) since playback/UI isn't automatable.
- Reference companion apps for established patterns: **../TaniumQuest** (window mgmt,
  tray, window-size persistence) and **../TaniumGeminatus** (i18n).
