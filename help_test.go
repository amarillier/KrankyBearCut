package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"cut/internal/i18n"
)

// labelTexts collects the text of every Label in a canvas tree.
func labelTexts(o fyne.CanvasObject, out *[]string) {
	switch v := o.(type) {
	case *widget.Label:
		*out = append(*out, v.Text)
	case *container.Scroll:
		labelTexts(v.Content, out)
	case *fyne.Container:
		for _, c := range v.Objects {
			labelTexts(c, out)
		}
	}
}

// The Help window showed the template's "TODO" text for a whole release because
// help.go had its own copy of the text and never read the help file. Guard it.
func TestHelpWindowShowsTheRealHelpNotTheTemplate(t *testing.T) {
	a := test.NewApp()
	if err := i18n.Init(); err != nil {
		t.Fatal(err)
	}
	showHelp(a)
	var texts []string
	labelTexts(helpWindow.Content(), &texts)
	all := strings.Join(texts, "\n")
	for _, bad := range []string{"TODO", "placeholder help text", "template"} {
		if strings.Contains(all, bad) {
			t.Errorf("Help still contains template text %q", bad)
		}
	}
	for _, want := range []string{"TRY IT: THE SAMPLE PICTURE", "TRACE A PICTURE", "MENUS AND SHORTCUTS", "MORE INFORMATION"} {
		if !strings.Contains(all, want) {
			t.Errorf("Help is missing its %q section", want)
		}
	}
}

func TestAboutShowsTheRealDescription(t *testing.T) {
	a := test.NewApp()
	if err := i18n.Init(); err != nil {
		t.Fatal(err)
	}
	showAbout(a)
	var texts []string
	labelTexts(aboutWindow.Content(), &texts)
	all := strings.Join(texts, "\n")
	if strings.Contains(all, "A cross-platform Fyne application") {
		t.Error("About still shows the template description")
	}
	if !strings.Contains(all, "Silhouette") {
		t.Errorf("About should describe this app: %q", all)
	}
}

// A hard-coded /blob/main/ link is a 404 until a branch called main exists on
// GitHub (this repository began life on a branch named allanm).
func TestLinksPointAtTheDefaultBranchNotMain(t *testing.T) {
	files, _ := filepath.Glob("*.go")
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), "KrankyBearCut/blob/main") {
			t.Errorf("%s links to /blob/main/: use /blob/HEAD/ so it works on any default branch", f)
		}
	}
	if !strings.HasSuffix(licenseURLString, "/blob/HEAD/LICENSE") {
		t.Errorf("license link = %s", licenseURLString)
	}
}

// Every section of the help appears exactly once. (A bad text edit once repeated a
// hundred lines, including whole sections, and nothing noticed.)
func TestHelpSectionsAppearOnce(t *testing.T) {
	lines := strings.Split(i18nHelpForTest(t), "\n")
	seen := map[string]int{}
	for i := 1; i < len(lines); i++ {
		if strings.HasPrefix(lines[i], "━━━") && strings.TrimSpace(lines[i-1]) != "" {
			seen[strings.TrimSpace(lines[i-1])]++
		}
	}
	if len(seen) < 10 {
		t.Fatalf("expected at least 10 sections, found %d: %v", len(seen), seen)
	}
	for name, n := range seen {
		if n != 1 {
			t.Errorf("help section %q appears %d times", name, n)
		}
	}
	// And no two non-blank lines of any length are repeated back to back in bulk.
	long := map[string]int{}
	for _, l := range lines {
		if len(strings.TrimSpace(l)) > 60 {
			long[l]++
		}
	}
	dups := 0
	for _, n := range long {
		if n > 1 {
			dups++
		}
	}
	if dups > 3 {
		t.Errorf("%d long help lines are repeated: part of the help is probably duplicated", dups)
	}
}

func i18nHelpForTest(t *testing.T) string {
	t.Helper()
	if err := i18n.Init(); err != nil {
		t.Fatal(err)
	}
	return i18n.HelpBody("KrankyBear Cut")
}
