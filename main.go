package main

import (
	_ "embed"
	"flag"
	"fmt"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/systray"

	"cut/internal/startup"
)

const (
	// appName    = "KrankyBear Cut"
	appAuthor = "Allan Marillier"
	appID     = "com.github.amarillier.KrankyBearCut"
)

// The version is the VERSION file, compiled in: edit that file (or run build/version.sh X.Y.Z), never a constant here.
//
//go:embed VERSION
var versionFile string

var appVersion = strings.TrimSpace(versionFile)

var appName = "KrankyBear Cut"
var appCopyright = buildCopyrightNotice()

func buildCopyrightNotice() string {
	const startYear = 2026
	currentYear := time.Now().Year()
	if currentYear <= startYear {
		return "Copyright (c) Allan Marillier, 2026"
	}
	return fmt.Sprintf("Copyright (c) Allan Marillier, 2026-%d", currentYear)
}

func main() {
	langFlag := flag.String("lang", "", "UI language code (e.g. en, de); overrides the saved preference for this run")
	mesaFallbackFlag := flag.Bool(startup.MesaFallbackFlagName, false, "internal: relaunch flag for the Mesa3D OpenGL fallback (Windows only)")
	// Override the Mesa fallback's automatic rasterizer pick (see startup.chooseGalliumDriver): llvmpipe is the fast default,
	// softpipe the safe one. Accepted on every OS so one command line works everywhere; only acts on Windows.
	mesaCompatFlag := flag.Bool(startup.MesaCompatFlagName, false, "Windows only: force the Mesa software-OpenGL fallback's safe, slower softpipe rasterizer (use if the app hangs after the first frame on a VM with a conservative virtual CPU, e.g. Proxmox kvm64/qemu64)")
	mesaPerformanceFlag := flag.Bool(startup.MesaPerformanceFlagName, false, "Windows only: force the fast llvmpipe rasterizer even if this host's CPU looks like a conservative virtual CPU (only once you have confirmed it does not hang)")
	openFlag := flag.String("open", "", "path of an SVG design to open at startup")
	flag.Parse()

	// Windows only (no-op elsewhere): prefer real hardware OpenGL, falling
	// back to the bundled Mesa3D software renderer (relaunching once) only
	// if the hardware probe fails. Must run before app.NewWithID — GLFW
	// only supports one Init/Terminate cycle per process, shared with
	// Fyne's own driver (see internal/startup/opengl.go, and CLAUDE.md's
	// "Mesa3D OpenGL fallback" section).
	startup.EnsureWindowsOpenGLReady(*mesaFallbackFlag, *mesaCompatFlag, *mesaPerformanceFlag)

	a := app.NewWithID(appID)
	a.SetIcon(resourceKrankyBearCutPng)
	setupI18n(a, *langFlag) // load message catalog + resolve UI language before building any UI
	loadTheme(a)

	win := a.NewWindow(appName)
	win.SetIcon(resourceKrankyBearCutPng)
	win.Resize(mainWindowLaunchSize(a)) // restore previous size (size only - Fyne can't restore position)
	ui := newCutUI(a, win)
	win.SetContent(ui.content())
	ui.onMenuChange = func() { win.SetMainMenu(buildMenu(a, win, ui)) }
	win.SetMainMenu(buildMenu(a, win, ui))
	setupSystemTray(a, win, ui)
	if *openFlag != "" {
		if err := ui.openPath(*openFlag); err != nil {
			dialog.ShowError(err, win)
		}
	} else {
		ui.reopenLastDesign()
	}

	// Closing the window quits the app. Deferred via fyne.Do so quit() runs on a
	// clean loop iteration outside whatever callback triggered it — quitting
	// directly from inside a menu-item click or close-intercept callback can hang
	// on Windows (see CLAUDE.md "Quitting cleanly").
	win.SetCloseIntercept(func() { fyne.Do(func() { ui.quit(a, win) }) })

	checkForUpdatesAuto(a) // quiet, once-per-day check; dialog only if an update exists

	win.ShowAndRun()
}

// ── Window geometry ──────────────────────────────────────────────────────────
// Fyne has no cross-platform window position/display restore, so only size is
// persisted (see CLAUDE.md "Window size persistence").

const (
	prefWinWidth  = "mainWindowWidth"
	prefWinHeight = "mainWindowHeight"
	minWinWidth   = 400
	minWinHeight  = 300
	maxWinDim     = 8000
	defaultWinW   = 900
	defaultWinH   = 650
)

func mainWindowLaunchSize(a fyne.App) fyne.Size {
	w := a.Preferences().FloatWithFallback(prefWinWidth, defaultWinW)
	h := a.Preferences().FloatWithFallback(prefWinHeight, defaultWinH)
	if w < minWinWidth || w > maxWinDim {
		w = defaultWinW
	}
	if h < minWinHeight || h > maxWinDim {
		h = defaultWinH
	}
	return fyne.NewSize(float32(w), float32(h))
}

func saveMainWindowGeometry(a fyne.App, win fyne.Window) {
	size := win.Canvas().Size()
	a.Preferences().SetFloat(prefWinWidth, float64(size.Width))
	a.Preferences().SetFloat(prefWinHeight, float64(size.Height))
}

// quitApp does teardown in the order CLAUDE.md calls out: stop background work
// first (none yet in this bare template — add tickers/players above this call
// as the app grows), then persist geometry, then quit.
func quitApp(a fyne.App, win fyne.Window) {
	saveMainWindowGeometry(a, win)
	a.Quit()
}

// ── Menu + tray (mirror each other; see CLAUDE.md "System tray + main menu") ──

func buildMenu(a fyne.App, win fyne.Window, ui *cutUI) *fyne.MainMenu {
	openItem := fyne.NewMenuItem("Open Design…", ui.openDesign)
	openItem.Shortcut = &desktop.CustomShortcut{KeyName: fyne.KeyO, Modifier: fyne.KeyModifierShortcutDefault}
	traceItem := fyne.NewMenuItem("Trace Picture…", ui.openPicture)
	traceItem.Shortcut = &desktop.CustomShortcut{KeyName: fyne.KeyT, Modifier: fyne.KeyModifierShortcutDefault}
	sampleItem := fyne.NewMenuItem("Open Sample Picture…", ui.openSample)
	editTraceItem := fyne.NewMenuItem("Edit Trace of This Design…", ui.editTrace)
	saveItem := fyne.NewMenuItem("Save", ui.saveNow)
	saveItem.Shortcut = &desktop.CustomShortcut{KeyName: fyne.KeyS, Modifier: fyne.KeyModifierShortcutDefault}
	exportItem := fyne.NewMenuItem("Export Passes…", ui.exportPasses)
	exportItem.Shortcut = &desktop.CustomShortcut{KeyName: fyne.KeyE, Modifier: fyne.KeyModifierShortcutDefault}
	quitItem := fyne.NewMenuItem("Quit", func() { fyne.Do(func() { ui.quit(a, win) }) })
	quitItem.IsQuit = true // also the macOS app-menu Quit, so unsaved changes are asked about there too
	fileMenu := fyne.NewMenu("File",
		openItem,
		traceItem,
		sampleItem,
		editTraceItem,
		ui.recentMenuItem(),
		saveItem,
		exportItem,
		fyne.NewMenuItemSeparator(),
		fyne.NewMenuItem("Preferences…", ui.preferences),
		fyne.NewMenuItemSeparator(),
		quitItem,
	)
	undoItem := fyne.NewMenuItem("Undo", ui.undoAssign)
	undoItem.Shortcut = &desktop.CustomShortcut{KeyName: fyne.KeyZ, Modifier: fyne.KeyModifierShortcutDefault}
	redoItem := fyne.NewMenuItem("Redo", ui.redoAssign)
	redoItem.Shortcut = &desktop.CustomShortcut{KeyName: fyne.KeyZ, Modifier: fyne.KeyModifierShortcutDefault | fyne.KeyModifierShift}
	editMenu := fyne.NewMenu("Edit", undoItem, redoItem)
	viewMenu := fyne.NewMenu("View",
		fyne.NewMenuItem("Hide All Windows", func() { hideAllAppWindows(a) }),
		fyne.NewMenuItem("Show All Windows", func() { showAllAppWindows(a, win) }),
		fyne.NewMenuItemSeparator(),
		fyne.NewMenuItem("Light Theme", func() { setLightTheme(a) }),
		fyne.NewMenuItem("Dark Theme", func() { setDarkTheme(a) }),
		fyne.NewMenuItem("System Theme", func() { setSystemTheme(a) }),
	)
	helpMenu := fyne.NewMenu("Help",
		fyne.NewMenuItem("Help", func() { showHelp(a) }),
		fyne.NewMenuItem("Release Notes", func() { showReleaseNotes(a) }),
		fyne.NewMenuItem("Check for Updates", func() { checkForUpdatesManual(a) }),
		fyne.NewMenuItem("About", func() { showAbout(a) }),
	)
	return fyne.NewMainMenu(fileMenu, editMenu, viewMenu, helpMenu)
}

// setupSystemTray mirrors the main menu. Tray callbacks fire off the main
// goroutine, so every body is wrapped in fyne.Do (CLAUDE.md "fyne.Do is
// mandatory").
func setupSystemTray(a fyne.App, win fyne.Window, ui *cutUI) {
	desk, ok := a.(desktop.App)
	if !ok {
		return // not a desktop driver
	}
	menu := fyne.NewMenu(appName,
		fyne.NewMenuItem("Hide All Windows", func() { fyne.Do(func() { hideAllAppWindows(a) }) }),
		fyne.NewMenuItem("Show All Windows", func() { fyne.Do(func() { showAllAppWindows(a, win) }) }),
		fyne.NewMenuItemSeparator(),
		fyne.NewMenuItem("Light Theme", func() { fyne.Do(func() { setLightTheme(a) }) }),
		fyne.NewMenuItem("Dark Theme", func() { fyne.Do(func() { setDarkTheme(a) }) }),
		fyne.NewMenuItem("System Theme", func() { fyne.Do(func() { setSystemTheme(a) }) }),
		fyne.NewMenuItemSeparator(),
		fyne.NewMenuItem("Help", func() { fyne.Do(func() { showHelp(a) }) }),
		fyne.NewMenuItem("Release Notes", func() { fyne.Do(func() { showReleaseNotes(a) }) }),
		fyne.NewMenuItem("Check for Updates", func() { checkForUpdatesManual(a) }),
		fyne.NewMenuItem("About", func() { fyne.Do(func() { showAbout(a) }) }),
		fyne.NewMenuItemSeparator(),
		fyne.NewMenuItem("Quit", func() { fyne.Do(func() { ui.quit(a, win) }) }),
	)
	desk.SetSystemTrayMenu(menu)
	desk.SetSystemTrayIcon(resourceKrankyBearCutPng)

	// Hover tooltip on the tray icon (Windows/macOS; no-op on Linux) --
	// desktop.App has no tooltip setter, but fyne.io/systray (what Fyne's
	// own driver already uses internally for the tray icon) does. Deferred
	// slightly since, unlike Fyne's own SetSystemTrayIcon call above, a raw
	// systray.SetTooltip call has no built-in retry/caching if the tray
	// isn't fully ready yet.
	time.AfterFunc(300*time.Millisecond, func() {
		systray.SetTooltip(appName)
	})
}

// "Now this is not the end. It is not even the beginning of the end. But it is, perhaps, the end of the beginning." Winston Churchill, November 10, 1942
