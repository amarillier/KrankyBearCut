package main

import "fyne.io/fyne/v2"

// Window management: View > Hide All Windows / Show All Windows (also in the system
// tray). Fyne has no Window.IsVisible, so the app records which windows it shows and
// hides. Every Show/Hide of an app window goes through windowShow / windowHide so
// the record stays true: a Help window the user closed must stay closed through a
// Hide All / Show All round trip, and a window they left open must come back.

// managedWindowVisible is the record. A window not in it counts as visible, which
// is right for a window nobody has hidden yet (the main window, a new window).
var managedWindowVisible = map[fyne.Window]bool{}

// hiddenByHideAll is the set Hide All hid, so Show All restores exactly that set.
var hiddenByHideAll []fyne.Window

func windowShow(w fyne.Window) {
	if w == nil {
		return
	}
	managedWindowVisible[w] = true
	w.Show()
}

func windowHide(w fyne.Window) {
	if w == nil {
		return
	}
	managedWindowVisible[w] = false
	w.Hide()
}

// windowForget drops a closed window from the record (it no longer exists).
func windowForget(w fyne.Window) { delete(managedWindowVisible, w) }

func isWindowConsideredVisible(w fyne.Window) bool {
	if w == nil {
		return false
	}
	if v, ok := managedWindowVisible[w]; ok {
		return v
	}
	return true
}

// hideAllAppWindows hides every window that is open right now (main window, trace,
// Help, About, Release Notes, Update) and remembers them for showAllAppWindows.
func hideAllAppWindows(a fyne.App) {
	hiddenByHideAll = hiddenByHideAll[:0]
	for _, w := range a.Driver().AllWindows() {
		if w == nil || !isWindowConsideredVisible(w) {
			continue // already dismissed: it stays dismissed
		}
		hiddenByHideAll = append(hiddenByHideAll, w)
		windowHide(w)
	}
}

// showAllAppWindows puts every open window back in front. After a Hide All it
// restores exactly the windows that were hidden. Otherwise it raises every window
// that is open, which is how a Help or About window left open behind the main
// window is found again. The main window goes first so the others end up on top.
func showAllAppWindows(a fyne.App, main fyne.Window) {
	set := hiddenByHideAll
	hiddenByHideAll = nil
	if len(set) == 0 {
		for _, w := range a.Driver().AllWindows() {
			if w != nil && isWindowConsideredVisible(w) {
				set = append(set, w)
			}
		}
	}
	if main != nil {
		windowShow(main)
		main.RequestFocus()
	}
	for _, w := range set {
		if w == main {
			continue
		}
		windowShow(w)
		w.RequestFocus()
	}
}
