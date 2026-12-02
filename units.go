package main

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"

	"fyne.io/fyne/v2/lang"
)

// Units: lengths are always stored and computed in millimeters (DXF/SVG files, the cut
// list, every preference value). The user's chosen units only change what is shown and
// what is typed. The default follows the system region: inches in the US (and the few
// other places that use them), millimeters elsewhere.

type unitSystem int

const (
	unitMM unitSystem = iota
	unitInch
)

const (
	prefUnits  = "units" // "in" or "mm"
	mmPerInch  = 25.4
	unitLabelI = "Inches"
	unitLabelM = "Millimeters"
)

// defaultUnitsFor picks inches for the regions that use them, from a locale string
// such as "en-US" or "en_US.UTF-8".
func defaultUnitsFor(locale string) unitSystem {
	l := strings.ToUpper(strings.NewReplacer("_", "-", ".", "-").Replace(locale))
	for _, region := range []string{"-US", "-LR", "-MM"} { // United States, Liberia, Myanmar
		if strings.Contains(l, region) {
			return unitInch
		}
	}
	return unitMM
}

// units is the user's choice, or the system default when they have not made one.
func (u *cutUI) units() unitSystem {
	switch u.app.Preferences().String(prefUnits) {
	case "in":
		return unitInch
	case "mm":
		return unitMM
	}
	return systemDefaultUnits()
}

var (
	sysUnitsOnce sync.Once
	sysUnits     unitSystem
)

// systemDefaultUnits looks the system region up once. Asking for the locale can start
// an external process (on macOS it does), and units() runs for every row and label.
func systemDefaultUnits() unitSystem {
	sysUnitsOnce.Do(func() { sysUnits = defaultUnitsFor(lang.SystemLocale().String()) })
	return sysUnits
}

func (u *cutUI) setUnits(us unitSystem) {
	v := "mm"
	if us == unitInch {
		v = "in"
	}
	u.app.Preferences().SetString(prefUnits, v)
}

func (us unitSystem) short() string {
	if us == unitInch {
		return "in"
	}
	return "mm"
}

func (us unitSystem) label() string {
	if us == unitInch {
		return unitLabelI
	}
	return unitLabelM
}

func (us unitSystem) fromMM(mm float64) float64 {
	if us == unitInch {
		return mm / mmPerInch
	}
	return mm
}

func (us unitSystem) toMM(v float64) float64 {
	if us == unitInch {
		return v * mmPerInch
	}
	return v
}

// num formats a length for display or for an entry box: whole millimeters, or inches
// to two decimals with trailing zeros dropped ("0.4", "6").
func (us unitSystem) num(mm float64) string {
	v := us.fromMM(mm)
	if us == unitMM {
		return strconv.FormatFloat(math.Round(v*10)/10, 'f', -1, 64)
	}
	return strconv.FormatFloat(math.Round(v*100)/100, 'f', -1, 64)
}

// size formats a width and height: "131 × 128 mm" or "5.16 × 5.04 in".
func (us unitSystem) size(wmm, hmm float64) string {
	if us == unitInch {
		return fmt.Sprintf("%.2f × %.2f in", wmm/mmPerInch, hmm/mmPerInch)
	}
	return fmt.Sprintf("%.0f × %.0f mm", wmm, hmm)
}

// speckLabel describes the "Ignore specks" size (stored in mm²). Inches users get the
// side of an equivalent square, which means something; square inches would not.
func (us unitSystem) speckLabel(mm2 float64) string {
	if us == unitInch {
		return fmt.Sprintf("about %.2f in square", math.Sqrt(mm2)/mmPerInch)
	}
	return fmt.Sprintf("%.1f mm²", mm2)
}

// parse reads a length the user typed in these units and returns millimeters.
func (us unitSystem) parse(text string) (float64, error) {
	v, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
	if err != nil {
		return 0, err
	}
	return us.toMM(v), nil
}

// defaultTraceWidthMM is the first-run width for a traced picture: 6 in, or 150 mm.
func defaultTraceWidthMM(us unitSystem) float64 {
	if us == unitInch {
		return 6 * mmPerInch
	}
	return 150
}

// lengthLabel shows a small length such as the overlap: "0.3 mm" or "0.012 in".
func (us unitSystem) lengthLabel(mm float64) string {
	if us == unitInch {
		return fmt.Sprintf("%.3f in", mm/mmPerInch)
	}
	return fmt.Sprintf("%.1f mm", mm)
}

// overlapLabel describes the Overlap / inset slider: "off", "grow 0.3 mm", "shrink 0.012 in".
func (us unitSystem) overlapLabel(mm float64) string {
	switch {
	case mm > 0.0001:
		return "grow " + us.lengthLabel(mm)
	case mm < -0.0001:
		return "shrink " + us.lengthLabel(-mm)
	}
	return "off"
}
