package main

import (
	"fmt"
	"path/filepath"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"cut/internal/cutcore"
)

const maxUndo = 100

// assignState is one outline's material assignment, enough to put it back.
type assignState struct {
	Material  string
	Color     cutcore.Color
	OrigColor cutcore.Color
}

func (u *cutUI) captureState() []assignState {
	if u.design == nil {
		return nil
	}
	s := make([]assignState, len(u.design.Paths))
	for i, p := range u.design.Paths {
		s[i] = assignState{p.Material, p.Color, p.OrigColor}
	}
	return s
}

func (u *cutUI) applyState(s []assignState) {
	if u.design == nil || len(s) != len(u.design.Paths) {
		return
	}
	for i := range u.design.Paths {
		p := &u.design.Paths[i]
		p.Material, p.Color, p.OrigColor = s[i].Material, s[i].Color, s[i].OrigColor
	}
}

// pushUndo records the assignments as they are now. Call it before every
// change a click makes, so Undo can put that change back.
func (u *cutUI) pushUndo() {
	if u.design == nil {
		return
	}
	u.undo = append(u.undo, u.captureState())
	if len(u.undo) > maxUndo {
		u.undo = u.undo[1:]
		u.cleanDepth--
	}
	u.redo = nil
}

// resetUndo forgets the history, for changes that cannot be undone safely
// (editing or removing a material renames what the assignments point at).
func (u *cutUI) resetUndo() {
	u.undo, u.redo = nil, nil
	u.cleanDepth = -1 // there is no saved state to get back to by undoing
}

func (u *cutUI) undoAssign() {
	if len(u.undo) == 0 {
		u.status.SetText("Nothing to undo.")
		return
	}
	u.redo = append(u.redo, u.captureState())
	u.applyState(u.undo[len(u.undo)-1])
	u.undo = u.undo[:len(u.undo)-1]
	u.afterHistoryMove("Undone.")
}

func (u *cutUI) redoAssign() {
	if len(u.redo) == 0 {
		u.status.SetText("Nothing to redo.")
		return
	}
	u.undo = append(u.undo, u.captureState())
	u.applyState(u.redo[len(u.redo)-1])
	u.redo = u.redo[:len(u.redo)-1]
	u.afterHistoryMove("Redone.")
}

// afterHistoryMove updates the unsaved flag: back at the saved depth means
// nothing is unsaved any more.
func (u *cutUI) afterHistoryMove(msg string) {
	u.dirty = len(u.undo) != u.cleanDepth
	u.updateTitle()
	u.refresh()
	u.status.SetText(msg + " " + u.status.Text)
}

// markSaved records that the saved assignments now equal what is on screen.
func (u *cutUI) markSaved() {
	u.dirty = false
	u.cleanDepth = len(u.undo)
	u.updateTitle()
}

// saveNow writes the assignments beside the design (File > Save).
func (u *cutUI) saveNow() {
	if u.design == nil || u.file == "" {
		return
	}
	u.note = ""
	u.saveAssignments()
	if u.note == "" {
		u.markSaved()
		u.note = "Saved."
	}
	u.refresh()
}

func (u *cutUI) updateTitle() {
	title := appName
	if u.file != "" {
		title += " – " + filepath.Base(u.file)
		if u.dirty {
			title += " *"
		}
	}
	u.win.SetTitle(title)
}

// confirmDiscard runs next straight away when nothing is unsaved; otherwise it
// asks whether to save first, and runs next after Save or Don't save (not Cancel).
func (u *cutUI) confirmDiscard(next func()) {
	if !u.dirty || u.design == nil {
		next()
		return
	}
	windowShow(u.win) // the tray's Quit can arrive while the window is hidden
	var d dialog.Dialog
	finish := func(save bool) {
		d.Hide()
		fyne.Do(func() { u.finishDiscard(save, next) })
	}
	msg := widget.NewLabel(fmt.Sprintf("You changed the materials in %q and have not saved.", filepath.Base(u.file)))
	msg.Wrapping = fyne.TextWrapWord
	buttons := container.NewGridWithColumns(2,
		widget.NewButton("Don't save", func() { finish(false) }),
		widget.NewButton("Save", func() { finish(true) }),
	)
	d = dialog.NewCustom("Unsaved changes", "Cancel", container.NewVBox(msg, buttons), u.win)
	d.Show()
}

// finishDiscard applies the user's answer, then continues.
func (u *cutUI) finishDiscard(save bool, next func()) {
	if save {
		u.saveNow()
		if u.dirty { // could not write the file: stay, the status line says why
			return
		}
	} else {
		u.markSaved() // the unsaved changes are given up
	}
	next()
}

// quit leaves the app, asking about unsaved changes first.
func (u *cutUI) quit(a fyne.App, win fyne.Window) {
	u.confirmDiscard(func() {
		if u.traceWin != nil {
			u.traceWin.saveGeometry() // quitting does not always close it first
		}
		quitApp(a, win)
	})
}
