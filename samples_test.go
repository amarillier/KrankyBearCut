package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestSampleIsFoundInACheckoutAndOpensATrace(t *testing.T) {
	path, ok := findSample()
	if !ok {
		t.Fatal("assets/images/KrankyBear.png should be found when run from the repository")
	}
	if filepath.Base(path) != sampleFileName {
		t.Errorf("sample path = %q", path)
	}
	u, _ := newTestUI(t)
	u.openSample() // opens the width prompt; must not panic
}

func TestWritableDirAndSaveLocationFallBackToProjectsFolder(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("directory permissions work differently on Windows")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	open := t.TempDir()
	if !writableDir(open) {
		t.Fatal("a normal temp dir is writable")
	}
	if got := traceSaveDir(filepath.Join(open, "pic.png")); got != open {
		t.Errorf("writable picture folder: save dir = %q, want %q", got, open)
	}

	ro := filepath.Join(t.TempDir(), "installed")
	if err := os.Mkdir(ro, 0o500); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(ro, 0o700)
	if os.Geteuid() == 0 {
		t.Skip("root can write anywhere")
	}
	if writableDir(ro) {
		t.Fatal("a read-only folder must not count as writable")
	}
	want := filepath.Join(home, "Documents", projectsDirName)
	if got := traceSaveDir(filepath.Join(ro, sampleFileName)); got != want {
		t.Errorf("read-only picture folder: save dir = %q, want %q", got, want)
	}
	if st, err := os.Stat(want); err != nil || !st.IsDir() {
		t.Errorf("projects folder should have been created: %v", err)
	}
}
