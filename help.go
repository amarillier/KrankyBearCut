package main

import (
	"net/url"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"cut/internal/i18n"
)

var helpWindow fyne.Window

const (
	projectURL = "https://github.com/amarillier/KrankyBearCut"
	// /blob/HEAD/ is the repository's default branch, whatever it is called: a
	// hard-coded /blob/main/ link is a 404 until a branch named main exists.
	licenseURLString = projectURL + "/blob/HEAD/LICENSE"
)

// helpDocument is the help text: assets/i18n/help_<lang>.txt beside the app if there
// is one, otherwise the copy embedded in the binary (internal/i18n/embedded_defaults).
func helpDocument() string { return i18n.HelpBody(appName) }

// showHelp displays the help document (see helpDocument). Edit the help in
// assets/i18n/help_en.txt, and copy it to internal/i18n/embedded_defaults/help_en.txt
// (a test fails when the two differ).
func showHelp(a fyne.App) {
	if helpWindow != nil && helpWindow.Content().Visible() {
		windowShow(helpWindow)
		helpWindow.RequestFocus()
		return
	}

	helpWindow = a.NewWindow(appName + " - Help")
	helpWindow.SetIcon(resourceKrankyBearCutPng)

	helpText := helpDocument()

	// Monospace and no wrapping: the help text lines up its columns and tables with
	// spaces, and its lines are written to fit this window's width.
	helpLabel := widget.NewLabel(helpText)
	helpLabel.TextStyle = fyne.TextStyle{Monospace: true}
	helpLabel.Wrapping = fyne.TextWrapOff

	// Links - update URLs for your project
	githubURL, _ := url.Parse(projectURL)
	githubLink := widget.NewHyperlink("Visit GitHub Repository", githubURL)
	githubLink.Alignment = fyne.TextAlignCenter

	licenseURL, _ := url.Parse(licenseURLString)
	licenseLink := widget.NewHyperlink("View License", licenseURL)
	licenseLink.Alignment = fyne.TextAlignCenter

	// Create scrollable area with minimum size for better readability
	scrollContent := container.NewScroll(helpLabel)
	scrollContent.SetMinSize(fyne.NewSize(860, 550))

	// Layout with better proportions
	header := container.NewVBox(
		widget.NewLabelWithStyle(appName+" - Help", fyne.TextAlignCenter, fyne.TextStyle{Bold: true}),
		widget.NewSeparator(),
	)

	footer := container.NewVBox(
		widget.NewSeparator(),
		container.NewCenter(container.NewHBox(githubLink, licenseLink)),
	)

	content := container.NewBorder(header, footer, nil, nil, scrollContent)

	helpWindow.SetContent(container.NewPadded(content))
	helpWindow.Resize(fyne.NewSize(940, 720))

	helpWindow.SetCloseIntercept(func() {
		windowHide(helpWindow)
	})

	windowShow(helpWindow)
}

// "Now this is not the end. It is not even the beginning of the end. But it is, perhaps, the end of the beginning." Winston Churchill, November 10, 1942
