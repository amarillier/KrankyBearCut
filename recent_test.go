package main

import (
	"reflect"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/storage"
)

func TestAddRecentMovesToFrontDedupesAndCaps(t *testing.T) {
	got := addRecent([]string{"a", "b", "c"}, "b", 10)
	if !reflect.DeepEqual(got, []string{"b", "a", "c"}) {
		t.Errorf("move to front: %v", got)
	}
	var list []string
	for _, p := range []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11", "12"} {
		list = addRecent(list, p, maxRecentFiles)
	}
	if len(list) != 10 || list[0] != "12" || list[9] != "3" {
		t.Errorf("cap at 10 keeping newest: %v", list)
	}
	if got := removeRecent([]string{"a", "b"}, "a"); !reflect.DeepEqual(got, []string{"b"}) {
		t.Errorf("removeRecent: %v", got)
	}
}

// Regression: File ▸ Open Design panicked (nil pointer) because the file
// dialog was resized before it was shown.
func TestOpenDesignDialogDoesNotPanic(t *testing.T) {
	u, _ := newTestUI(t)
	u.openDesign()
}

func TestOpenRecordsRecentAndPersists(t *testing.T) {
	u, _ := newTestUI(t)
	if err := u.openPath("test/cat_christmas.svg"); err != nil {
		t.Skip("sample not present:", err)
	}
	if len(u.recents) != 1 {
		t.Fatalf("recents = %v", u.recents)
	}
	u2 := newCutUI(u.app, u.win)
	if len(u2.recents) != 1 || u2.recents[0] != u.recents[0] {
		t.Errorf("recents not persisted: %v", u2.recents)
	}
	u.clearRecents()
	if len(u.recents) != 0 {
		t.Error("clearRecents left entries")
	}
}

func TestReopenLastDesignHonoursPreference(t *testing.T) {
	u, _ := newTestUI(t)
	if err := u.openPath("test/cat_christmas.svg"); err != nil {
		t.Skip("sample not present:", err)
	}
	u2 := newCutUI(u.app, u.win)
	u2.reopenLastDesign() // preference off by default
	if u2.design != nil {
		t.Fatal("must not reopen when the preference is off")
	}
	u.app.Preferences().SetBool(prefReopenLast, true)
	u2.reopenLastDesign()
	if u2.design == nil {
		t.Fatal("should reopen the last design when the preference is on")
	}

	// A file that has since gone missing is dropped quietly.
	u3 := newCutUI(u.app, u.win)
	u3.recents = []string{"/no/such/file.svg"}
	u3.reopenLastDesign()
	if u3.design != nil || len(u3.recents) != 0 {
		t.Errorf("missing file: design=%v recents=%v", u3.design != nil, u3.recents)
	}
}

func TestDropOpensSVGAndRejectsOthers(t *testing.T) {
	u, _ := newTestUI(t)
	u.handleDrop(fyneZeroPos(), []fyneURI{storage.NewFileURI("/tmp/notes.txt")})
	if u.design != nil {
		t.Fatal("a .txt drop must not load anything")
	}
	u.handleDrop(fyneZeroPos(), []fyneURI{storage.NewFileURI("test/cat_christmas.svg")})
	if u.design == nil {
		t.Skip("sample not present")
	}
	if len(u.recents) != 1 {
		t.Errorf("dropped file should be recorded as recent: %v", u.recents)
	}
}

type fyneURI = fyne.URI

func fyneZeroPos() fyne.Position { return fyne.Position{} }
