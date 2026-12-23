package app

import (
	"testing"
)

func TestStarSkySwitchDrawsInNord(t *testing.T) {
	t.Cleanup(func() { setStarSky(false, 0) })
	a, tt, _ := newScreenshotHarness(t, false)
	a.settings.Theme = "Nord"
	if a.settings.HideStarSky {
		t.Fatal("the sky is not on by default")
	}
	a.settingsChanged()
	redraw()
	tt.Frame()
	lit := tt.Image()
	a.openSettings()
	a.settingsUI.page = settingsPageAppearance
	redraw()
	tt.Frame()
	if err := tt.Click("Show stars"); err != nil {
		t.Fatal(err)
	}
	if !a.settings.HideStarSky {
		t.Fatal("the switch did not turn the sky off")
	}
	a.closeSettings()
	a.settingsChanged()
	redraw()
	tt.Frame()
	dark := tt.Image()
	changed := 0
	for y := lit.Bounds().Min.Y; y < lit.Bounds().Max.Y; y++ {
		for x := lit.Bounds().Min.X; x < lit.Bounds().Max.X; x++ {
			if lit.At(x, y) != dark.At(x, y) {
				changed++
			}
		}
	}
	t.Log("pixels the stars changed:", changed)
	if changed < 50 {
		t.Fatal("no stars drawn in Nord:", changed)
	}
}
