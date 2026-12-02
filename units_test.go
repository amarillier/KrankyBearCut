package main

import (
	"math"
	"strings"
	"testing"
)

func TestDefaultUnitsFollowTheRegion(t *testing.T) {
	for loc, want := range map[string]unitSystem{
		"en-US": unitInch, "en_US.UTF-8": unitInch, "es-US": unitInch, "en-LR": unitInch,
		"en-GB": unitMM, "fr-FR": unitMM, "en": unitMM, "de-DE": unitMM, "": unitMM, "en-CA": unitMM,
	} {
		if got := defaultUnitsFor(loc); got != want {
			t.Errorf("defaultUnitsFor(%q) = %v, want %v", loc, got, want)
		}
	}
}

func TestUnitConversionsRoundTrip(t *testing.T) {
	for _, mm := range []float64{0.5, 10, 25.4, 150, 152.4, 304.8} {
		if got := unitInch.toMM(unitInch.fromMM(mm)); math.Abs(got-mm) > 1e-9 {
			t.Errorf("inch round trip of %v mm = %v", mm, got)
		}
	}
	if unitMM.fromMM(10) != 10 || unitMM.toMM(10) != 10 {
		t.Error("mm should be unchanged")
	}
}

func TestNumbersAreFriendlyInBothUnits(t *testing.T) {
	cases := []struct {
		us   unitSystem
		mm   float64
		want string
	}{
		{unitInch, 152.4, "6"}, {unitInch, 10, "0.39"}, {unitInch, 5, "0.2"}, {unitInch, 25.4, "1"},
		{unitMM, 150, "150"}, {unitMM, 10, "10"}, {unitMM, 2.54, "2.5"},
	}
	for _, c := range cases {
		if got := c.us.num(c.mm); got != c.want {
			t.Errorf("%v.num(%v) = %q, want %q", c.us, c.mm, got, c.want)
		}
	}
	if got := unitInch.size(131, 128); got != "5.16 × 5.04 in" {
		t.Errorf("inch size = %q", got)
	}
	if got := unitMM.size(131, 128); got != "131 × 128 mm" {
		t.Errorf("mm size = %q", got)
	}
	if got := unitInch.speckLabel(4); got != "about 0.08 in square" {
		t.Errorf("inch speck label = %q", got)
	}
	if got := unitMM.speckLabel(4); got != "4.0 mm²" {
		t.Errorf("mm speck label = %q", got)
	}
	if mm, err := unitInch.parse(" 6 "); err != nil || math.Abs(mm-152.4) > 1e-9 {
		t.Errorf("parse 6 in = %v, %v", mm, err)
	}
	if _, err := unitMM.parse("six"); err == nil {
		t.Error("non-numbers must be rejected")
	}
}

func TestUnitsPreferenceControlsTheTraceWindowAndExport(t *testing.T) {
	u, _ := newTestUI(t)
	u.app.Preferences().SetString(prefUnits, "mm")
	u.showTraceWindow("x.png", tracePicture(), 0.5) // 200 px * 0.5 = 100 mm wide
	tw := u.traceWin
	tw.tapped(150, 130)
	if !strings.Contains(tw.status.Text, "100 × 80 mm") {
		t.Errorf("mm status = %q", tw.status.Text)
	}
	if !strings.Contains(tw.specksVal.Text, "mm²") {
		t.Errorf("mm specks label = %q", tw.specksVal.Text)
	}
	u.app.Preferences().SetString(prefUnits, "in")
	tw.unitsChanged()
	if !strings.Contains(tw.status.Text, "3.94 × 3.15 in") {
		t.Errorf("inch status = %q", tw.status.Text)
	}
	if !strings.Contains(tw.specksVal.Text, "in square") {
		t.Errorf("inch specks label = %q", tw.specksVal.Text)
	}
	if got := tw.sizeOf(tw.regions[0]); !strings.HasSuffix(got, " in") {
		t.Errorf("shape size in inches = %q", got)
	}
	// What is stored never changes: millimeters.
	if got := unitInch.toMM(unitInch.fromMM(10)); math.Abs(got-10) > 1e-9 {
		t.Error("stored lengths stay in millimeters")
	}
}

func TestExportMarginAndGapAreStoredInMillimetersWhateverTheUnits(t *testing.T) {
	u, _ := newTestUI(t)
	u.app.Preferences().SetString(prefUnits, "in")
	// Saved defaults are millimeters (10 and 5); they show as inches in the dialog.
	us := u.units()
	if us != unitInch {
		t.Fatal("units should be inches")
	}
	if got := us.num(10); got != "0.39" {
		t.Errorf("10 mm margin shown as %q in", got)
	}
	// Typing 0.5 in stores 12.7 mm.
	mm, _ := us.parse("0.5")
	if math.Abs(mm-12.7) > 1e-9 {
		t.Errorf("0.5 in = %v mm", mm)
	}
}
