package app

import (
	"bytes"
	"encoding/json"
	"image"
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
			now.choice = sceneChoice{name: name, scene: scene, speed: 1, amount: 1, lie: defaultLie}
			if scene.windy {
				now.choice.slant = slant
			}
			for now.seconds = 0; now.seconds < 60; now.seconds += 1.7 {
				sprites := scene.layOut(now, nil)
				if len(sprites) == 0 || len(sprites) > maxFlutter {
					t.Fatalf("%s has %d things at %.1f", name, len(sprites), now.seconds)
				}
				seen := 0
				for _, m := range sprites {
					x0, y0, x1, y1 := m.bounds()
					if m.alpha < 0 || m.alpha > 1 || !(x1 >= x0) || !(y1 >= y0) {
						t.Fatalf("%s: %+v", name, m)
					}
					if name == "petals" && m.size > 12 {
						t.Fatalf("a petal %.0f across", 2*m.size)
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

// The effect shows over the Home picture, however solid the user made it.
func TestBackdropShowsOverTheHomePicture(t *testing.T) {
	t.Cleanup(func() { setBackdrop(appSettings{}) })
	a, tt := newBackgroundPickerShot(t)
	a.settings.HomeBackgroundOpacity = 1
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
	for _, effect := range []string{"stars", "rain", "snow", "aurora", "circuit", "fireworks"} {
		if bytes.Equal(plain, shot(effect)) {
			t.Errorf("the picture hides %s", effect)
		}
	}
	if !bytes.Equal(plain, shot("")) {
		t.Error("something is left of the last effect")
	}
}

func TestThemeMenuLeadsToTheBackgroundEffect(t *testing.T) {
	_, tt, _ := newScreenshotHarness(t, true)
	button, ok := tt.Find("Theme")
	if !ok {
		t.Fatalf("no theme button: %q", tt.Texts())
	}
	tt.ClickAt(ui.Point{X: button.X + button.W/2, Y: button.Y + button.H/2})
	redraw()
	tt.Frame()
	if err := tt.Click("Background effect"); err != nil {
		t.Fatal(err)
	}
	for range 30 {
		redraw()
		tt.Advance(time.Second / 30)
	}
	at, ok := tt.Find("Background effect")
	if !ok || at.Y < 100 || at.Y+at.H > 700 {
		t.Fatalf("Settings does not show the background effect: %+v %v", at, ok)
	}
	if soughtSetting != "" {
		t.Error("the setting was not looked for on the page")
	}
}

func TestSnowPilesUpAsDeepAsChosen(t *testing.T) {
	sheet := ui.Rect{W: 1280, H: 800}
	deepest := func(seconds, deep float64, step bool) (ledge, foot float32) {
		now := sceneMoment{sheet: sheet, seconds: seconds, choice: sceneChoice{scene: backdropScenes["snow"], speed: 1, amount: 1, deep: deep}}
		if step {
			now.floor = backdropFloor{step: true, y: 766, left: 8, right: 1272}
		}
		for _, m := range layOutSnow(now, nil) {
			if m.kind != spriteBank {
				continue
			}
			for x := m.x; x < m.x+m.angle; x++ {
				if top := m.top(x); top < 0 || top > m.size {
					t.Fatalf("snow %v high in a bank of %v", top, m.size)
				}
			}
			if m.y == sheet.H {
				foot = m.size
			} else {
				ledge = m.size
			}
		}
		return ledge, foot
	}
	if ledge, foot := deepest(600, 0, true); ledge != 0 || foot != 0 {
		t.Error("snow lies though none was asked for:", ledge, foot)
	}
	early, _ := deepest(10, 40, true)
	late, foot := deepest(600, 40, true)
	if early <= 0 || early >= late || late < 39 || late > 40 {
		t.Errorf("40 deep: %v soon and %v later", early, late)
	}
	if foot > 4 {
		t.Error("snow hides the bar at the foot:", foot)
	}
	if _, foot := deepest(600, 40, false); foot < 39 {
		t.Error("no snow at the foot of a window without a bar:", foot)
	}
	none, far := 0.0, 500.0
	if (backdropTune{}).deep() != defaultDeep || (backdropTune{Deep: &none}).deep() != 0 || (backdropTune{Deep: &far}).deep() != maxDeep {
		t.Error("the depth is not kept within its bounds")
	}
}

func TestBackdropStaysOutOfLightThemes(t *testing.T) {
	t.Cleanup(func() { setBackdrop(appSettings{}) })
	for _, effect := range []string{"stars", "rain", "snow", "circuit"} {
		a, tt, _ := newScreenshotHarness(t, true)
		// moves reports whether the effect runs, which it does only if drawn.
		moves := func() bool {
			redraw()
			tt.Frame()
			before := backdropClock.seconds
			for range 60 {
				tt.Advance(time.Second / 60)
			}
			return backdropClock.seconds > before+0.5
		}
		a.settings.BackdropEffect = effect
		a.settingsChanged()
		if !moves() {
			t.Errorf("%s does not run in a dark theme", effect)
		}
		tt.SetDark(false)
		if moves() {
			t.Errorf("%s runs in a light theme", effect)
		}
		hidden := bytes.Clone(tt.Image().Pix)
		a.settings.BackdropEffect = ""
		a.settingsChanged()
		redraw()
		tt.Frame()
		if !bytes.Equal(hidden, tt.Image().Pix) {
			t.Errorf("%s shows in a light theme", effect)
		}
		a.settings.BackdropEffect, a.settings.BackdropInLight = effect, true
		a.settingsChanged()
		if !moves() {
			t.Errorf("%s does not run in a light theme though the user asked for it", effect)
		}
		a.settings.BackdropInLight = false
		a.settingsChanged()
		if moves() {
			t.Errorf("%s goes on in a light theme after it is switched off", effect)
		}
		tt.SetDark(true)
		if !moves() {
			t.Errorf("%s does not come back with the dark theme", effect)
		}
	}
}

// backdropPictures is how many pictures of the effect show in a second while
// step runs over and over, and how far it moves in one.
func backdropPictures(a *app, tt *ui.Tester, step func()) (pictures, moved float64) {
	first, start := backdropClock.seconds, a.keyWindow.Now()
	for a.keyWindow.Now().Sub(start) < 1500*time.Millisecond {
		for _, frame := range []func(){step, func() { tt.Advance(time.Millisecond) }} {
			before := backdropClock.seconds
			frame()
			if backdropClock.seconds != before {
				pictures++
			}
		}
	}
	took := a.keyWindow.Now().Sub(start).Seconds()
	return pictures / took, (backdropClock.seconds - first) / took
}

func TestBackdropKeepsUpWithScrolling(t *testing.T) {
	t.Cleanup(func() { setBackdrop(appSettings{}); backdropScrollsUntil = time.Time{} })
	for _, effect := range []string{"snow", "aurora", "circuit", "fireworks"} {
		a, tt, _ := newScreenshotHarness(t, true)
		a.settings.BackdropEffect, a.settings.BackdropUnfocused = effect, true
		a.settingsChanged()
		redraw()
		tt.Frame()
		check := func(what string, least, most float64, step func()) {
			t.Helper()
			backdropPictures(a, tt, step)
			pictures, moved := backdropPictures(a, tt, step)
			if pictures < least || pictures > most {
				t.Errorf("%s %s: %.1f pictures a second, want %v to %v", effect, what, pictures, least, most)
			}
			// It goes at its own pace all the same.
			if moved < 0.8 || moved > 1.2 {
				t.Errorf("%s %s: moved %.2f seconds in one", effect, what, moved)
			}
		}
		rest := func() {}
		scroll := func() { tt.Scroll(ui.Point{X: 640, Y: 400}, 0, 4) }
		// The Tester's display refreshes some 60 times a second.
		check("while scrolling", 50, 70, scroll)
		check("after scrolling", 10, 63, rest)
		if now := a.keyWindow.Now(); now.Before(backdropScrollsUntil) {
			t.Errorf("%s: still scrolling at rest", effect)
		}
		tt.SetWindowActive(false)
		check("in a window left alone", 6, 11, rest)
		check("scrolling in it", 50, 70, scroll)
		tt.SetWindowActive(true)
		a.openSettings()
		redraw()
		tt.Frame()
		check("while scrolling in a dialog", 50, 70, scroll)
	}
}

// Home's panels let the effect through as far as the user set, with no picture
// chosen, or one that is switched off.
func TestHomePanelsLetTheEffectThrough(t *testing.T) {
	t.Cleanup(func() { setBackdrop(appSettings{}) })
	a, tt := newBackgroundPickerShot(t)
	a.settings.HomeBackgroundDisabled = true
	// lit is how much of the list's empty part the effect changes.
	lit := func(opacity float64, dark bool) int {
		tt.SetDark(dark)
		a.settings.HomePanelOpacity = opacity
		shot := func(effect string) *image.RGBA {
			a.settings.BackdropEffect = effect
			a.settingsChanged()
			redraw()
			for range 20 {
				tt.Advance(time.Second / 30)
			}
			return tt.Image()
		}
		plain, with := shot(""), shot("snow")
		scale := with.Bounds().Dx() / 1280
		changed := 0
		for y := 480 * scale; y < 640*scale; y++ {
			for x := 500 * scale; x < 1100*scale; x++ {
				if plain.RGBAAt(x, y) != with.RGBAAt(x, y) {
					changed++
				}
			}
		}
		return changed
	}
	if n := lit(1, true); n != 0 {
		t.Errorf("solid panels let the effect through: %d pixels", n)
	}
	for _, opacity := range []float64{0, 0.1} {
		if n := lit(opacity, true); n < 100 {
			t.Errorf("panels at %v hide the effect: %d pixels changed", opacity, n)
		}
	}
	if n := lit(0.1, false); n != 0 {
		t.Errorf("a light theme without the effect thins its panels: %d pixels", n)
	}
}
