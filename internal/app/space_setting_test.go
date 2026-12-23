package app

import (
	"bytes"
	"encoding/json"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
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
	a.settings.BackdropUnfocused = true
	a.settingsChanged()
	tt.SetWindowActive(false)
	if !moves() {
		t.Error("the rain rests in an inactive window though the user has it go on")
	}
}

func TestBackdropScenesDrawAndRest(t *testing.T) {
	t.Cleanup(func() { setBackdrop(appSettings{}) })
	a, tt, _ := newScreenshotHarness(t, true)
	shot := func(effect string) []byte {
		a.settings.BackdropEffect = effect
		a.settingsChanged()
		redraw()
		for range 40 {
			tt.Advance(time.Second / 30)
		}
		return bytes.Clone(tt.Image().Pix)
	}
	plain := shot("")
	for name := range backdropScenes {
		if bytes.Equal(plain, shot(name)) {
			t.Errorf("%s draws nothing", name)
		}
	}
	if !bytes.Equal(plain, shot("")) {
		t.Error("something is left of the last scene")
	}
}

func TestBackdropScenesStayInTheWindow(t *testing.T) {
	sheet := ui.Rect{W: 1280, H: 800}
	for name, scene := range backdropScenes {
		if scene.layOut == nil {
			continue
		}
		for _, slant := range []float64{-1, 0, 1} {
			now := sceneMoment{sheet: sheet, floor: backdropFloor{step: true, y: 766, left: 8, right: 1272}}
			now.choice = sceneChoice{name: name, scene: scene, speed: 1, amount: 1}
			if scene.windy {
				now.choice.slant = slant
			}
			for now.seconds = 0; now.seconds < 60; now.seconds += 1.7 {
				sprites := scene.layOut(now, nil)
				if len(sprites) == 0 || len(sprites) > 600 {
					t.Fatalf("%s has %d things at %.1f", name, len(sprites), now.seconds)
				}
				seen := 0
				for _, m := range sprites {
					x0, y0, x1, y1 := m.bounds()
					if m.alpha < 0 || m.alpha > 1 || !(x1 >= x0) || !(y1 >= y0) {
						t.Fatalf("%s: %+v", name, m)
					}
					if scene.lands && m.y > sheet.H {
						t.Fatalf("%s fell through the floor: %+v", name, m)
					}
					if x1 > 0 && x0 < sheet.W && y1 > 0 && y0 < sheet.H {
						seen++
					}
				}
				// Wind at 45 degrees needs a sky much wider than the window.
				if seen < len(sprites)/3 {
					t.Errorf("%s shows %d of %d at %.1f, slant %.0f", name, seen, len(sprites), now.seconds, slant)
				}
			}
		}
	}
}

func TestLightningIsSoftAndRare(t *testing.T) {
	lit, last := 0, 0.0
	const step = 1.0 / 30
	for i := range 30 * 600 {
		bright := lightningAt(float64(i) * step)
		if bright < 0 || bright > 1 || math.Abs(bright-last) > 0.5 {
			t.Fatalf("from %.2f to %.2f in one picture at %.2f", last, bright, float64(i)*step)
		}
		if bright > 0 {
			lit++
		}
		last = bright
	}
	if share := float64(lit) / (30 * 600); share < 0.03 || share > 0.12 {
		t.Errorf("lit for %.0f%% of the time", share*100)
	}
}
