package main

import (
	"os"
	"path/filepath"

	"fyne.io/fyne/v2/dialog"
)

const (
	sampleFileName  = "KrankyBear.png"
	sampleRepoURL   = projectURL + "/blob/HEAD/assets/images/KrankyBear.png"
	projectsDirName = "KrankyBear Cut Projects"
)

// sampleCandidates lists where the bundled sample picture may be, most likely
// first. The installers put it in a samples folder beside the program (a Mac
// .app keeps extras in Contents/Resources); a source checkout has it in
// assets/images, found from the working directory or from bin/.
func sampleCandidates() []string {
	var dirs []string
	if exe, err := os.Executable(); err == nil {
		base := filepath.Dir(exe)
		dirs = append(dirs,
			filepath.Join(base, "samples"),
			filepath.Join(base, "assets", "samples"),
			filepath.Join(base, "..", "Resources", "samples"),
			filepath.Join(base, "..", "assets", "images"), // run from bin/ in a checkout
		)
	}
	dirs = append(dirs, "samples", filepath.Join("assets", "images"))
	out := make([]string, len(dirs))
	for i, d := range dirs {
		out[i] = filepath.Join(d, sampleFileName)
	}
	return out
}

// findSample returns the path of the bundled sample picture, if it is installed.
func findSample() (string, bool) {
	for _, p := range sampleCandidates() {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p, true
		}
	}
	return "", false
}

// openSample starts a trace on the bundled sample picture, so a new user can
// follow the guide in Help without hunting for a file.
func (u *cutUI) openSample() {
	path, ok := findSample()
	if !ok {
		dialog.ShowInformation("Sample picture not found",
			"The sample picture ("+sampleFileName+") is not installed beside this copy of the app.\n\n"+
				"You can download it from\n"+sampleRepoURL+"\nand open it with File > Trace Picture.", u.win)
		return
	}
	u.tracePicture(path)
}

// writableDir reports whether files can be created in dir (a sample inside
// Program Files or /Applications cannot be written beside).
func writableDir(dir string) bool {
	f, err := os.CreateTemp(dir, ".kbcut-write-*")
	if err != nil {
		return false
	}
	name := f.Name()
	f.Close()
	os.Remove(name)
	return true
}

// projectsDir is the user's folder for traced designs that cannot be saved beside
// their picture: Documents/KrankyBear Cut Projects, created when needed.
func projectsDir() (string, bool) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", false
	}
	dir := filepath.Join(home, "Documents", projectsDirName)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", false
	}
	return dir, true
}

// traceSaveDir is where Create design offers to save: beside the picture when
// that folder is writable, otherwise the projects folder.
func traceSaveDir(picture string) string {
	dir := filepath.Dir(picture)
	if writableDir(dir) {
		return dir
	}
	if p, ok := projectsDir(); ok {
		return p
	}
	return dir
}
