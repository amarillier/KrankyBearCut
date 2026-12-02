package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"fyne.io/fyne/v2"
)

const (
	prefRecentFiles = "recentFiles"
	prefReopenLast  = "reopenLastDesign"
	maxRecentFiles  = 10
)

// addRecent returns list with path moved to the front, without duplicates,
// capped at max entries.
func addRecent(list []string, path string, max int) []string {
	out := make([]string, 0, max)
	out = append(out, path)
	for _, p := range list {
		if p != path && len(out) < max {
			out = append(out, p)
		}
	}
	return out
}

func removeRecent(list []string, path string) []string {
	out := make([]string, 0, len(list))
	for _, p := range list {
		if p != path {
			out = append(out, p)
		}
	}
	return out
}

// recentLabel shows the file name plus its folder (home abbreviated to ~), so
// two files with the same name in different folders can be told apart.
func recentLabel(path string) string {
	dir := filepath.Dir(path)
	if home, err := os.UserHomeDir(); err == nil && strings.HasPrefix(dir, home) {
		dir = "~" + strings.TrimPrefix(dir, home)
	}
	return filepath.Base(path) + "   (" + dir + ")"
}

func (u *cutUI) loadRecents() {
	u.recents = nil
	var list []string
	if raw := u.app.Preferences().String(prefRecentFiles); raw != "" && json.Unmarshal([]byte(raw), &list) == nil {
		for _, p := range list {
			if p != "" && len(u.recents) < maxRecentFiles {
				u.recents = append(u.recents, p)
			}
		}
	}
}

func (u *cutUI) saveRecents() {
	if b, err := json.Marshal(u.recents); err == nil {
		u.app.Preferences().SetString(prefRecentFiles, string(b))
	}
}

// recordRecent puts path at the top of the recent list and asks for the menu
// to be rebuilt.
func (u *cutUI) recordRecent(path string) {
	u.recents = addRecent(u.recents, path, maxRecentFiles)
	u.saveRecents()
	u.menuChanged()
}

func (u *cutUI) clearRecents() {
	u.recents = nil
	u.saveRecents()
	u.menuChanged()
}

// menuChanged rebuilds the main menu after the recent list changes. Rebuilding
// from inside a menu callback crashes macOS while the native menu is still
// tracking (CLAUDE.md), so it is deferred a moment as well as put on the Fyne
// main loop.
func (u *cutUI) menuChanged() {
	if u.onMenuChange == nil {
		return
	}
	time.AfterFunc(60*time.Millisecond, func() { fyne.Do(u.onMenuChange) })
}

// recentMenuItem is File ▸ Open Recent, listing up to ten files plus Clear.
func (u *cutUI) recentMenuItem() *fyne.MenuItem {
	var items []*fyne.MenuItem
	for _, p := range u.recents {
		path := p
		items = append(items, fyne.NewMenuItem(recentLabel(path), func() { u.openRecent(path) }))
	}
	if len(items) == 0 {
		none := fyne.NewMenuItem("(no recent files)", nil)
		none.Disabled = true
		items = append(items, none)
	} else {
		items = append(items, fyne.NewMenuItemSeparator(), fyne.NewMenuItem("Clear Recent Files", u.clearRecents))
	}
	mi := fyne.NewMenuItem("Open Recent", nil)
	mi.ChildMenu = fyne.NewMenu("", items...)
	return mi
}

// openRecent opens a file from the recent list; one that has gone missing is
// dropped from the list so it stops cluttering the menu.
func (u *cutUI) openRecent(path string) { u.confirmDiscard(func() { u.openRecentNow(path) }) }

func (u *cutUI) openRecentNow(path string) {
	if err := u.openPath(path); err != nil {
		u.recents = removeRecent(u.recents, path)
		u.saveRecents()
		u.menuChanged()
		u.showError("Could not open "+filepath.Base(path), err)
	}
}

// reopenLastDesign opens the most recent file at startup when the preference
// is on. A missing file is dropped quietly: nobody asked for a dialog at launch.
func (u *cutUI) reopenLastDesign() {
	if !u.app.Preferences().Bool(prefReopenLast) || len(u.recents) == 0 {
		return
	}
	path := u.recents[0]
	if err := u.openPath(path); err != nil {
		u.recents = removeRecent(u.recents, path)
		u.saveRecents()
	}
}

// handleDrop opens the first dropped file: an SVG design, or a PNG/JPEG to trace.
func (u *cutUI) handleDrop(_ fyne.Position, uris []fyne.URI) {
	for _, uri := range uris {
		if uri.Scheme() != "file" {
			continue
		}
		if isPictureExt(uri.Path()) {
			u.tracePicture(uri.Path())
			return
		}
		if !strings.EqualFold(filepath.Ext(uri.Path()), ".svg") {
			u.showError("Cannot open "+uri.Name(), errUnsupported)
			return
		}
		path, name := uri.Path(), uri.Name()
		u.confirmDiscard(func() {
			if err := u.openPath(path); err != nil {
				u.showError("Could not open "+name, err)
			}
		})
		return
	}
}
