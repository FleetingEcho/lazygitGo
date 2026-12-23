package app

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"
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

func TestRainAngleKeepsStraightDownApartFromUnset(t *testing.T) {
	t.Cleanup(func() { setBackdrop(appSettings{}) })
	down, left, far := 0.0, -20.0, 90.0
	for _, c := range []struct {
		angle *float64
		want  float64
		text  string
	}{{nil, defaultRainAngle, "↘ 7°"}, {&down, 0, "↓ 0°"}, {&left, -20, "↙ 20°"}, {&far, maxRainAngle, "↘ 45°"}} {
		// As the settings file keeps it.
		data, err := json.Marshal(appSettings{RainAngle: c.angle})
		if err != nil {
			t.Fatal(err)
		}
		var kept appSettings
		if err := json.Unmarshal(data, &kept); err != nil {
			t.Fatal(err)
		}
		got := normalizeRainAngle(kept.RainAngle)
		if got != c.want || rainAngleText(got) != c.text {
			t.Errorf("angle %v %q, want %v %q", got, rainAngleText(got), c.want, c.text)
		}
		setBackdrop(kept)
		if slant := rainSlant(); (slant > 0) != (c.want > 0) || (slant < 0) != (c.want < 0) {
			t.Errorf("%v degrees slants %v", c.want, slant)
		}
	}
}

func TestBackdropRestsInAnInactiveWindow(t *testing.T) {
	t.Cleanup(func() { setBackdrop(appSettings{}) })
	a, tt, _ := newScreenshotHarness(t, true)
	a.settings.BackdropEffect = "rain"
	a.settingsChanged()
	redraw()
	tt.Frame()
	moves := func() bool {
		before := backdropClock.seconds
		for range 90 {
			tt.Advance(time.Second / 60)
		}
		return backdropClock.seconds > before+1
	}
	if !moves() {
		t.Fatal("the rain does not fall")
	}
	tt.SetWindowActive(false)
	at, still := backdropClock.seconds, tt.Image()
	if moves() || backdropClock.seconds != at {
		t.Fatal("the rain falls in an inactive window")
	}
	// Whatever else paints there leaves the picture as it was.
	redraw()
	tt.Frame()
	if !bytes.Equal(still.Pix, tt.Image().Pix) {
		t.Error("the resting picture changed")
	}
	tt.SetWindowActive(true)
	if jump := backdropClock.seconds - at; jump > 0.2 {
		t.Errorf("the rain jumped %.2f seconds on", jump)
	}
	if !moves() {
		t.Error("the rain did not go on")
	}
}
