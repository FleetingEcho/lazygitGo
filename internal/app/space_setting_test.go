package app

import (
	"testing"
)

func TestBackdropChoiceDrawsInNord(t *testing.T) {
	t.Cleanup(func() { setBackdrop(appSettings{}) })
	a, tt, _ := newScreenshotHarness(t, false)
	a.settings.Theme = "Nord"
	a.settingsChanged()
	redraw()
	tt.Frame()
	if a.settings.BackdropEffect != "" {
		t.Fatal("there is an effect by default:", a.settings.BackdropEffect)
	}
	plain := tt.Image()
	a.settings.BackdropEffect = "stars"
	a.settingsChanged()
	redraw()
	tt.Frame()
	lit := tt.Image()
	changed := 0
	for y := lit.Bounds().Min.Y; y < lit.Bounds().Max.Y; y++ {
		for x := lit.Bounds().Min.X; x < lit.Bounds().Max.X; x++ {
			if lit.At(x, y) != plain.At(x, y) {
				changed++
			}
		}
	}
	if changed < 50 {
		t.Fatal("no stars drawn in Nord:", changed)
	}
}

func TestRainFallsAndSplashesAtTheFoot(t *testing.T) {
	const w, h = 300, 200
	falling, splashing := 0, 0
	for i := range 40 {
		last := rainDropAt(i, w, h, 0, 1, rainSplash)
		for step := 1; step < 120; step++ {
			drop := rainDropAt(i, w, h, float64(step)/60, 1, rainSplash)
			switch {
			case drop.x < 0 || drop.x > w || drop.y < 0 || drop.y > h+drop.length:
				t.Fatalf("drop %d left the area: %+v", i, drop)
			case drop.splash >= 0:
				splashing++
				if drop.y != h {
					t.Fatalf("drop %d splashed above the foot: %+v", i, drop)
				}
			default:
				falling++
				if drop.turn == last.turn && drop.y < last.y {
					t.Fatalf("drop %d rose: %+v then %+v", i, last, drop)
				}
			}
			last = drop
		}
	}
	if falling == 0 || splashing == 0 {
		t.Fatalf("falling %d, splashing %d", falling, splashing)
	}
}
