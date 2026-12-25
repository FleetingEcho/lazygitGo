package app

import (
	"math"
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Koi keep near the window and swim on smoothly, head first.
func TestKoiSwimOnSmoothly(t *testing.T) {
	for _, sheet := range []ui.Rect{{W: 1280, H: 800}, {W: 2560, H: 1300}, {W: 700, H: 900}} {
		now := sceneMoment{sheet: sheet, choice: sceneChoice{speed: 1, amount: 1}}
		for i := range maxKoi {
			var last float64
			for step := range 4000 {
				at := float64(step) * 0.25
				x, y := now.koiWay(i, at)
				if x < -0.3*float64(sheet.W) || x > 1.3*float64(sheet.W) || y < -0.3*float64(sheet.H) || y > 1.3*float64(sheet.H) {
					t.Fatalf("koi %d is far outside of %v at %v: %v, %v", i, sheet, at, x, y)
				}
				bx, by := now.koiWay(i, at-0.25)
				speed := math.Hypot(x-bx, y-by) / 0.25
				if speed < 3 || speed > 110 {
					t.Fatalf("koi %d swims at %.1f DIPs a second at %v in %v", i, speed, at, sheet)
				}
				heading := math.Atan2(y-by, x-bx)
				if turned := math.Abs(math.Remainder(heading-last, 2*math.Pi)); step > 0 && turned > 0.35 {
					t.Fatalf("koi %d turns by %.2f at once at %v in %v", i, turned, at, sheet)
				}
				last = heading
			}
		}
	}
}

// The middle of the window stays clear of stems, and more of them is more shadow.
func TestBambooLeavesTheMiddleClear(t *testing.T) {
	var before int
	for _, amount := range []float64{minTune, 1, maxTune} {
		now := sceneMoment{sheet: ui.Rect{W: 1280, H: 800}, seconds: 20, choice: sceneChoice{speed: 1, amount: amount}}
		inks := now.layOutBamboo(nil)
		if len(inks) <= before || len(inks) > 4000 {
			t.Errorf("amount %v: %d shadows after %d", amount, len(inks), before)
		}
		before = len(inks)
		for _, ink := range inks {
			if ink.kind == bambooStem && ink.ax > 450 && ink.ax < 830 {
				t.Errorf("amount %v: a stem at %v", amount, ink.ax)
			}
		}
	}
}

// What the GPU draws can be drawn by the Tester too.
func TestPondAndBambooShaders(t *testing.T) {
	t.Cleanup(func() { setBackdrop(appSettings{}) })
	before := shadersRun
	shadersRun = func(*ui.Painter) bool { return true }
	t.Cleanup(func() { shadersRun = before })
	shots, frames := os.Getenv("MYGO_SHOTS"), 30
	if shots != "" {
		frames = 5 * 30
	}
	for _, effect := range []string{"bamboo", "koi", "country"} {
		a, tt, _ := newScreenshotHarness(t, true)
		a.settings.BackdropInLight = true
		for _, dark := range []bool{true, false} {
			tt.SetDark(dark)
			picture := func(effect string) int {
				a.settings.BackdropEffect = effect
				a.settingsChanged()
				redraw()
				for range frames {
					tt.Advance(time.Second / 30)
				}
				sum := 0
				for _, v := range tt.Image().Pix {
					sum += int(v)
				}
				return sum
			}
			if picture("") == picture(effect) {
				t.Errorf("%s does not show, dark %v", effect, dark)
			}
			if shots != "" {
				name := effect + "-light"
				if dark {
					name = effect + "-dark"
				}
				saveScreenshot(t, shots, name, tt)
			}
		}
	}
}
