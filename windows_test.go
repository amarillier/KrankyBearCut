package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"

	"cut/internal/i18n"
)

func resetWindowRecord() {
	managedWindowVisible = map[fyne.Window]bool{}
	hiddenByHideAll = nil
}

func TestHideAllThenShowAllRestoresExactlyTheOpenWindows(t *testing.T) {
	resetWindowRecord()
	a := test.NewApp()
	main := a.NewWindow("main")
	open1 := a.NewWindow("help")
	dismissed := a.NewWindow("about")
	open2 := a.NewWindow("trace")
	for _, w := range []fyne.Window{main, open1, dismissed, open2} {
		windowShow(w)
	}
	windowHide(dismissed) // the user closed About before

	hideAllAppWindows(a)
	for _, w := range []fyne.Window{main, open1, open2} {
		if isWindowConsideredVisible(w) {
			t.Errorf("%s should be hidden after Hide All", w.Title())
		}
	}

	showAllAppWindows(a, main)
	for _, w := range []fyne.Window{main, open1, open2} {
		if !isWindowConsideredVisible(w) {
			t.Errorf("%s should be back after Show All", w.Title())
		}
	}
	if isWindowConsideredVisible(dismissed) {
		t.Error("a window dismissed before Hide All must stay dismissed")
	}
	if len(hiddenByHideAll) != 0 {
		t.Error("the Hide All snapshot should be spent after Show All")
	}
}

// Show All with nothing hidden is the "where did my Help window go" case: it must
// not bring back windows the user closed, and must not forget those still open.
func TestShowAllWithoutHideAllRaisesOpenWindowsOnly(t *testing.T) {
	resetWindowRecord()
	a := test.NewApp()
	main, open, closed := a.NewWindow("main"), a.NewWindow("help"), a.NewWindow("about")
	for _, w := range []fyne.Window{main, open, closed} {
		windowShow(w)
	}
	windowHide(closed)
	showAllAppWindows(a, main)
	if !isWindowConsideredVisible(main) || !isWindowConsideredVisible(open) {
		t.Error("open windows stay open")
	}
	if isWindowConsideredVisible(closed) {
		t.Error("Show All must not resurrect a window the user closed")
	}
}

func TestHideAllTwiceDoesNotLoseTheSnapshot(t *testing.T) {
	resetWindowRecord()
	a := test.NewApp()
	main, other := a.NewWindow("main"), a.NewWindow("help")
	windowShow(main)
	windowShow(other)
	hideAllAppWindows(a)
	hideAllAppWindows(a) // everything is already hidden: nothing new to snapshot
	showAllAppWindows(a, main)
	if !isWindowConsideredVisible(main) {
		t.Error("main window must come back")
	}
	_ = other
}

// The real windows hide themselves when closed (their close handlers run in the real
// GUI, not in the test driver), so guard the wiring: every Show and Hide of an app
// window must go through windowShow / windowHide, or Hide All / Show All would bring
// back a window the user had closed.
func TestAppWindowsAreShownAndHiddenOnlyThroughTheTracker(t *testing.T) {
	files, _ := filepath.Glob("*.go")
	direct := regexp.MustCompile(`\b(helpWindow|aboutWindow|releaseNotesWindow|updateWindow|u\.win|t\.win|win)\.(Show|Hide)\(\)`)
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") || f == "windows.go" || f == "main.go" {
			continue // windows.go is the tracker itself; main.go's ShowAndRun is the app start
		}
		b, _ := os.ReadFile(f)
		for n, line := range strings.Split(string(b), "\n") {
			if direct.MatchString(line) {
				t.Errorf("%s:%d shows or hides a window directly (use windowShow/windowHide): %s", f, n+1, strings.TrimSpace(line))
			}
		}
	}
}

// Opening Help or About, then Hide All and Show All, brings them back; opening them
// again from the menu afterwards still works.
func TestHelpAndAboutSurviveHideAllShowAll(t *testing.T) {
	resetWindowRecord()
	a := test.NewApp()
	if err := i18n.Init(); err != nil {
		t.Fatal(err)
	}
	helpWindow, aboutWindow = nil, nil
	main := a.NewWindow("main")
	windowShow(main)
	showHelp(a)
	showAbout(a)
	hideAllAppWindows(a)
	if isWindowConsideredVisible(helpWindow) || isWindowConsideredVisible(aboutWindow) || isWindowConsideredVisible(main) {
		t.Fatal("Hide All should hide everything")
	}
	showAllAppWindows(a, main)
	if !isWindowConsideredVisible(helpWindow) || !isWindowConsideredVisible(aboutWindow) {
		t.Error("Help and About should be back")
	}
	windowHide(helpWindow) // what its close handler does
	showHelp(a)
	if !isWindowConsideredVisible(helpWindow) {
		t.Error("Help should open again from the menu after being closed")
	}
}

func TestMenusHaveHideAndShowAllWindows(t *testing.T) {
	u, w := newTestUI(t)
	menu := buildMenu(u.app, w, u)
	found := map[string]bool{}
	for _, m := range menu.Items {
		if m.Label != "View" {
			continue
		}
		for _, it := range m.Items {
			found[it.Label] = true
		}
	}
	if !found["Hide All Windows"] || !found["Show All Windows"] {
		t.Errorf("View menu items = %v, want Hide All Windows and Show All Windows", found)
	}
}
