package app

import (
	"math"
	"os"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// beachProbe works out a value of the sea with the code the shader itself has, for count
// places between from and to, which the value knows as at. None may be over most.
func beachProbe(t *testing.T, value string, count int, from, to, most float64, of beachMoment) []float64 {
	t.Helper()
	look := shader.MustCompile(`package main

var Seconds float
var From float
var To float
var Most float
` + beachNoise + beachSea + `
func highAt(off float) float {
	high, _, _, _ := wave(off, 0)
	return high
}

func reachAt(age float) float {
	reach, _, _, _ := runUp(age, 3, 0)
	return reach
}

func waterAt(along float) float {
	came := beat(along)
	id := floor(came)
	age := (came - id) * Period
	id += Beat.y
	r0, _, _, _ := runUp(age, id, along)
	r1, _, _, _ := runUp(age+Period, id-1, along)
	return max(r0, r1)
}

func Fragment(dst vec4, pos vec2) vec4 {
	at := mix(From, To, pos.x/rectSize().x)
	v := clamp((` + value + `)/Most, 0, 1) * 255
	return vec4(floor(v)/255, fract(v), 0, 1)
}
`)
	values := of.values()
	delete(values, "View")
	values["From"], values["To"], values["Most"] = float32(from), float32(to), float32(most)
	tt := ui.NewTester(func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, _ ui.Rect) {
			look.Draw(p, ui.Rect{W: float32(count), H: 4}, shader.Options{Uniforms: values})
		})
	}, float32(count), 4)
	defer tt.Close()
	tt.Frame()
	picture, got := tt.Image(), make([]float64, count)
	scale := picture.Rect.Dx() / count
	for i := range got {
		c := picture.RGBAAt(i*scale, 1)
		got[i] = (float64(c.R) + float64(c.G)/255) / 255 * most
	}
	return got
}

// A wave goes at the root of gravity times depth, grows as the floor rises, and is never
// higher than the water it runs in can carry.
func TestBeachWavesFollowTheDepth(t *testing.T) {
	const count, far = 1800, 26.0
	crest := func(seconds float64) (off, high float64) {
		for i, v := range beachProbe(t, "highAt(at)", count, 5, far, 1, beachMoment{seconds: seconds, waves: 1}) {
			if v > high {
				off, high = 5+(far-5)*(float64(i)+0.5)/count, v
			}
		}
		return off, high
	}
	depth := func(off float64) float64 { return 0.10 + 0.08*off }
	var speeds []float64
	before, grown := 0.0, 0.0
	// It is followed on its way in until it breaks.
	for seconds := 19.6; seconds < 23.5; seconds += 0.4 {
		off, high := crest(seconds)
		if most := 0.78 * depth(off) * 1.15; high > most {
			t.Errorf("%.2f m high in %.2f m of water", high, depth(off))
		}
		if before > 0 {
			if off >= before {
				t.Fatalf("the wave went from %.2f to %.2f m", before, off)
			}
			speed := (before - off) / 0.4
			want := math.Sqrt(9.81 * depth((before+off)/2))
			if math.Abs(speed/want-1) > 0.12 {
				t.Errorf("%.2f m/s in %.2f m of water, want %.2f", speed, depth((before+off)/2), want)
			}
			speeds = append(speeds, speed)
		}
		before, grown = off, max(grown, high)
	}
	if speeds[len(speeds)-1] > 0.85*speeds[0] {
		t.Errorf("it does not slow down: %.2f", speeds)
	}
	if _, first := crest(19.6); grown < first*1.05 {
		t.Errorf("it does not grow: %.3f m at first, %.3f m at most", first, grown)
	}
}

// The water goes up the sand fast and ever more slowly, and comes back ever faster, which
// takes it longer.
func TestBeachWaterRunsUpAndFallsBack(t *testing.T) {
	const count, long = 120, 6.0
	reach := beachProbe(t, "reachAt(at)", count, 0, long, 4, beachMoment{seconds: 21, waves: 1})
	top := 0
	for i, v := range reach {
		if v > reach[top] {
			top = i
		}
	}
	end := top
	for end < count-1 && reach[end] > 0.1 {
		end++
	}
	if reach[top] < 0.8 || reach[top] > 3.5 || end == count-1 {
		t.Fatalf("it reaches %.2f m and is back after step %d of %d", reach[top], end, count)
	}
	if end-top <= top {
		t.Errorf("up in %d steps and back in %d", top, end-top)
	}
	gone := func(from, to int) float64 { return math.Abs(reach[to] - reach[from]) }
	if third := top / 3; gone(0, third) < 1.5*gone(top-third, top) {
		t.Error("it does not slow down on its way up")
	}
	if third := (end - top) / 3; gone(top, top+third) > 0.5*gone(end-third, end) {
		t.Error("it does not gain speed on its way back")
	}
}

// The platform's own compiler takes the shaders too, and not only ours.
func TestBeachShadersCompile(t *testing.T) {
	for name, look := range map[string]*shader.Shader{"beach": beachShader(), "show": beachShow()} {
		if err := look.Wait(); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// What a file holds that no longer is, or never was, a choice is the usual one.
func TestBeachChoices(t *testing.T) {
	choice := sceneChoiceOf(appSettings{}, "beach")
	if choice.shore != beachViews[0] || choice.amount != 1 {
		t.Errorf("without a choice: %+v, waves of %v", choice.shore, choice.amount)
	}
	choice = sceneChoiceOf(appSettings{BackdropTunes: map[string]backdropTune{"beach": {Shore: "sea", Amount: 9}}}, "beach")
	if choice.shore.id != "sea" || choice.amount != maxWaves {
		t.Errorf("chosen: %+v, waves of %v", choice.shore, choice.amount)
	}
	// The user's own angle turns the view and leaves the rest of it.
	for _, c := range []struct{ turn, want float64 }{{0, 0}, {-30, -30}, {33, 33}, {-500, -maxBeachAngle}, {500, maxBeachAngle}, {math.NaN(), -24}} {
		view := backdropTune{Shore: "above", Turn: &c.turn}.beachView()
		if view.angle() != c.want || view.eye != 4 || view.away != 9 {
			t.Errorf("turned by %v: %+v looks at %v", c.turn, view, view.angle())
		}
	}
	// So does the height, which a view at its own height is not changed by.
	for _, view := range beachViews {
		if got := view.at(float64(view.eye)); got != view {
			t.Errorf("%+v became %+v", view, got)
		}
		for _, c := range []struct{ height, want float64 }{{0, minBeachHeight}, {6, 6}, {99, maxBeachHeight}} {
			got := backdropTune{Shore: view.id, Height: &c.height}.beachView()
			// The line of still water stays in the picture.
			if line := 0.9 * got.eye / got.away; float64(got.eye) != c.want || got.turn != view.turn || line > got.horizon {
				t.Errorf("at %v m: %+v, the shore %v below a horizon at %v", c.height, got, line, got.horizon)
			}
		}
	}
	for _, c := range []struct{ shells, want float64 }{{0, 0}, {0.5, 0.5}, {-1, 0}, {9, maxShells}, {math.NaN(), 1}} {
		if got := sceneChoiceOf(appSettings{BackdropTunes: map[string]backdropTune{"beach": {Shells: &c.shells}}}, "beach").shells; got != c.want {
			t.Errorf("%v shells are %v, want %v", c.shells, got, c.want)
		}
	}
	if choice.shells != 1 {
		t.Errorf("until the user chooses there are %v shells", choice.shells)
	}
	for i, want := range []float64{-49, 0, -24} {
		if got := beachViews[i].angle(); got != want {
			t.Errorf("%s looks at %v, want %v", beachViews[i].name, got, want)
		}
	}
	if view := beachViewOf("gone"); view != beachViews[0] {
		t.Errorf("an unknown view is %+v", view)
	}
	if w, h := beachSize(3840, 2160); float64(w*h) > beachPixels || math.Abs(float64(w)/float64(h)-16.0/9) > 0.01 {
		t.Errorf("a canvas of %d by %d for a large window", w, h)
	}
	if w, h := beachSize(1280, 800); w != 1280 || h != 800 {
		t.Errorf("a canvas of %d by %d for a window of 1280 by 800", w, h)
	}
}

// BEACH_PICTURES=folder go test -run TestPaintBeachPictures . paints the views as they are.
func TestPaintBeachPictures(t *testing.T) {
	to := os.Getenv("BEACH_PICTURES")
	if to == "" {
		t.Skip("BEACH_PICTURES is not set")
	}
	for _, c := range []struct {
		name    string
		view    backdropTune
		seconds float64
	}{{"along-1", backdropTune{}, 22}, {"along-2", backdropTune{}, 24}, {"along-3", backdropTune{}, 26}, {"along-4", backdropTune{}, 27.5},
		{"sea", backdropTune{Shore: "sea"}, 25}, {"above", backdropTune{Shore: "above"}, 26},
		{"left", backdropTune{Shore: "sea", Turn: new(-maxBeachAngle)}, 25}, {"half-right", backdropTune{Shore: "sea", Turn: new(40.0)}, 25},
		{"right", backdropTune{Shore: "sea", Turn: new(maxBeachAngle)}, 25}, {"above-right", backdropTune{Shore: "above", Turn: new(maxBeachAngle)}, 25},
		{"sea-low", backdropTune{Shore: "sea", Height: new(minBeachHeight)}, 25}, {"sea-high", backdropTune{Shore: "sea", Height: new(maxBeachHeight)}, 25},
		{"along-low", backdropTune{Height: new(minBeachHeight)}, 25}, {"along-high", backdropTune{Height: new(maxBeachHeight)}, 25}} {
		t.Run(c.name, func(t *testing.T) {
			of := beachMoment{seconds: c.seconds, waves: 1, shells: 1, view: c.view.beachView()}
			tt := ui.NewTester(func() {
				ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
					beachShader().Draw(p, r, shader.Options{Uniforms: of.values()})
				})
			}, 1280, 800)
			tt.Frame()
			saveScreenshot(t, to, "beach-"+c.name, tt)
			tt.Close()
		})
	}
}

// The beach shows behind the whole app, in both kinds of theme and on a computer without a
// GPU too. MYGO_SHOTS=folder keeps the pictures.
func TestBeachShowsBehindTheApp(t *testing.T) {
	skipsUnderRace(t)
	before, pixels := shadersRun, beachPixels
	if os.Getenv("MYGO_SHOTS") == "" {
		beachPixels = 160 * 100
	}
	t.Cleanup(func() { shadersRun, beachPixels = before, pixels; setBackdrop(appSettings{}) })
	a, tt, _ := newScreenshotHarness(t, true)
	a.settings.BackdropInLight = true
	for _, c := range []struct {
		name      string
		dark, gpu bool
	}{{"dark", true, true}, {"light", false, true}, {"dark-simple", true, false}} {
		shadersRun = func(*ui.Painter) bool { return c.gpu }
		tt.SetDark(c.dark)
		picture := func(effect string) int {
			a.settings.BackdropEffect = effect
			a.settingsChanged()
			redraw()
			tt.Frame()
			// It comes up out of nothing.
			backdropClock.seconds = 5
			tt.Advance(time.Second / 30)
			sum := 0
			for _, v := range tt.Image().Pix {
				sum += int(v)
			}
			return sum
		}
		if picture("") == picture("beach") {
			t.Errorf("%s: the beach does not show", c.name)
		}
		if shots := os.Getenv("MYGO_SHOTS"); shots != "" {
			saveScreenshot(t, shots, "beach-app-"+c.name, tt)
		}
	}
}

// The sliders turn and lift the view that shows, and a view chosen by name has its own again.
func TestBeachAngleIsDragged(t *testing.T) {
	kept := backdropSettings
	t.Cleanup(func() { setBackdrop(kept) })
	a := newApp(fakeOpener{})
	a.settings.BackdropEffect = "beach"
	a.settingsChanged()
	tt := ui.NewTester(func() { ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(a.appearanceSettings) }, 900, 1800)
	t.Cleanup(tt.Close)
	frame := func() { redraw(); tt.Frame() }
	frame()
	slider := func(name string) (at ui.Rect) {
		for _, one := range tt.AccessAll() {
			if one.Role == ui.RoleSlider && one.Name == name {
				at = one.Bounds
			}
		}
		return at
	}
	at := slider("View angle")
	if at.W == 0 || !tt.HasText("← 49°") {
		t.Fatal("there is no slider that says how the view looks")
	}
	place := func(share float32) ui.Point { return ui.Point{X: at.X + 10 + (at.W-20)*share, Y: at.Y + at.H/2} }
	tt.Drag(place(0.2), place(0.75))
	frame()
	tune := a.backdropTune()
	if tune.Turn == nil || math.Abs(*tune.Turn-40) > 3 || currentScene.Load().shore != tune.beachView() {
		t.Fatalf("dragged to three quarters: %+v, shown %+v", tune, currentScene.Load().shore)
	}
	if !tt.HasText(beachAngleText(*tune.Turn)) {
		t.Errorf("it does not say %v", *tune.Turn)
	}
	at = slider("View height")
	tt.Drag(place(0.1), place(0.5))
	frame()
	tune = a.backdropTune()
	if tune.Height == nil || math.Abs(*tune.Height-5.5) > 0.3 || tune.Turn == nil || currentScene.Load().shore != tune.beachView() || !tt.HasText(beachHeightText(*tune.Height)) {
		t.Fatalf("dragged to half the height: %+v, shown %+v", tune, currentScene.Load().shore)
	}
	if shots := os.Getenv("MYGO_SHOTS"); shots != "" {
		saveScreenshot(t, shots, "beach-angle", tt)
	}
	at = slider("Shells on the sand")
	tt.Drag(place(0.4), ui.Point{X: at.X - 30, Y: at.Y + at.H/2})
	frame()
	if tune := a.backdropTune(); tune.Shells == nil || *tune.Shells != 0 || currentScene.Load().shells != 0 || !tt.HasText("0%") {
		t.Errorf("dragged to none there are %v shells", currentScene.Load().shells)
	}
	if err := tt.Click("Animals on the beach"); err != nil {
		t.Fatal(err)
	}
	frame()
	if !a.backdropTune().Bare || !currentScene.Load().bare {
		t.Error("the animals are still there")
	}
	if err := tt.Click("View of the sea: Facing the sea"); err != nil {
		t.Fatal(err)
	}
	frame()
	if tune := a.backdropTune(); tune.Turn != nil || tune.Height != nil || tune.beachView() != beachViews[1] {
		t.Errorf("the named view keeps the angle: %+v", tune)
	}
}
