package app

import (
	"math"
	"os"
	"slices"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// countryCompany is who a figure is, whatever they do at the moment.
func countryCompany(row figureRow) int {
	switch row {
	case figureSpear, figureFight, figureHurt, figureLantern:
		return 1
	case figureRobber, figureRobs, figureCaptive, figureThief, figureSack, figurePeasant, figureChases, figureVillager, figureTalks, figureAnswers, figureWife, figureWifeTalks, figureDrinks:
		// Who seems a thief may be the owner of the house.
		return 2
	case figureHoes, figureSows, figureGleans, figureFlees, figureAtones:
		return 3
	case figureShepherd, figureDrives:
		return 4
	case figureSheep, figureTrots:
		return 5
	case figureSmoke, figureCrow, figureGlow:
		return -1
	}
	return 10 + int(row)
}

// Nobody leaps, or is gone at once, in any of the tales and from one to the next,
// whatever the amount.
func TestCountryStories(t *testing.T) {
	sheet := ui.Rect{W: 1280, H: 800}
	const frame, rounds = 0.25, 8
	var seen [figureRows]bool
	ends := map[countryKind]map[countryEnd]bool{taleSilver: {}, taleHunt: {}, taleWar: {}, taleTrade: {}}
	thieves := map[countryThief]bool{}
	for seed := range 12 {
		night := seed%3 == 2
		amount := []float64{1, maxTune, 1, minTune}[seed%4]
		var before []countryFigure
		faults := 0
		for step := range int(rounds * countryRound / frame) {
			now := sceneMoment{sheet: sheet, seconds: frame * float64(step+1), choice: sceneChoice{speed: 1, amount: amount, seed: seed}}
			_, tale := countryTales(seed, int(now.seconds/countryRound), night)
			ends[tale.kind][tale.end], thieves[tale.thief] = true, true
			figures := now.layOutCountry(nil, night)
			if len(figures) > 800 {
				t.Fatalf("%d figures at %v", len(figures), now.seconds)
			}
			for _, f := range figures {
				if math.IsNaN(f.x) || math.IsNaN(f.y) || f.step < 0 || f.step > figureSteps || f.alpha <= 0 || f.alpha > 1 {
					t.Fatalf("at %v: %+v", now.seconds, f)
				}
				if f.row == figureGlow {
					if !night {
						t.Fatalf("a torch burns by day at %v", now.seconds)
					}
					continue
				}
				seen[f.row] = true
			}
			lost := func(from, to []countryFigure, what string) {
				for _, a := range from {
					who := countryCompany(a.row)
					// At the gate they come out of the dark.
					if gate := math.Abs(a.x-countryPeak[0]) < 40 && a.y < 285; gate {
						continue
					}
					if who < 0 || a.alpha < 0.45 || a.x < 20 || a.x > countryW-20 || a.y < 20 || a.y > countryH-20 {
						continue
					}
					nearest := math.Inf(1)
					for _, b := range to {
						if countryCompany(b.row) == who {
							nearest = min(nearest, math.Hypot(a.x-b.x, a.y-b.y))
						}
					}
					if nearest > 1.7*countryGallops*frame && faults < 5 {
						faults++
						t.Errorf("seed %d, %+v, %.1f into it: figure %d at %.0f, %.0f %s", seed, tale, math.Mod(now.seconds, countryRound), a.row, a.x, a.y, what)
					}
				}
			}
			if before != nil {
				lost(before, figures, "is gone")
				lost(figures, before, "is there at once")
			}
			before = figures
		}
	}
	for row, ok := range seen {
		if !ok {
			t.Errorf("no figure %d in any tale", row)
		}
	}
	if len(ends[taleSilver]) != 4 || len(ends[taleHunt]) != 2 || len(ends[taleWar]) == 0 || len(ends[taleTrade]) != 2 || len(thieves) != 4 {
		t.Errorf("not every end was told: %v, %v", ends, thieves)
	}
}

// Whoever does something does it to someone who is there: those who fight have someone
// in reach whom they face, the shepherd shakes his staff only at a wolf or at sheep on
// their way, who speaks has a listener who looks at him, the watch asks one who stands
// before it, and they drink about the fire. At night no sheep graze.
func TestCountryDeedsAreToSomeone(t *testing.T) {
	fights, waves, talks, answers, drinks, faults := 0, 0, 0, 0, 0, 0
	for seed := range 60 {
		amount := []float64{1, maxTune, 1, minTune, 0.5}[seed%5]
		for step := range int(4 * countryRound / 0.3) {
			seconds := 0.3 * float64(step+1)
			figures := sceneMoment{sheet: ui.Rect{W: 1280, H: 800}, seconds: seconds, choice: sceneChoice{speed: 1, amount: amount, seed: seed}}.layOutCountry(nil, seed%3 != 0)
			// before reports whether one of rows is so near f, and they face each other.
			before := func(f countryFigure, near float64, rows ...figureRow) bool {
				return slices.ContainsFunc(figures, func(other countryFigure) bool {
					return slices.Contains(rows, other.row) && other != f && math.Hypot(other.x-f.x, other.y-f.y) < near && (other.x < f.x) == f.left && other.left != f.left
				})
			}
			night := seed%3 != 0
			for _, f := range figures {
				ok := true
				switch f.row {
				case figureGlow, figureSmoke, figureCrow, figureSack:
				default:
					// All come out of a house or the gate and go into one, or over the edge of
					// the country, and fade nowhere else, least of all in a wood.
					gate := math.Abs(f.x-countryPeak[0]) <= 30 && f.y < 285
					ok = f.alpha > 0.99 || gate || slices.ContainsFunc(countryHouses, func(h countryHouse) bool { return math.Hypot(h.x-f.x, h.y+12-f.y) < 48 })
				}
				switch f.row {
				case figureFight, figureRobs:
					fights++
					ok = false
					for _, foe := range figures {
						if foe.row == figureFight+figureRobs-f.row && math.Abs(foe.x-f.x) <= countryReachX && math.Abs(foe.y-f.y) <= countryReachY && (foe.x < f.x) == f.left {
							ok = true
						}
					}
				case figureTalks, figureWifeTalks:
					talks++
					ok = before(f, 50, figureVillager, figureWife)
					if night {
						ok = before(f, 60, figureDrinks) && f.y < countryGreen[1]
					}
				case figureAnswers:
					answers++
					ok = night && before(f, 45, figureLantern)
				case figureDrinks:
					drinks++
					ok = night && math.Hypot(f.x-countryGreen[0], f.y-countryGreen[1]) < 60 && f.left == (f.x > countryGreen[0])
				case figureSheep, figureTrots, figureHoes, figureSows, figureGleans, figureWife:
					ok = ok && !night
				case figureShepherd:
					// At night he is out for a wolf alone.
					ok = !night || math.Hypot(f.x-1032, f.y-750) < 24
				case figureDrives:
					waves++
					ok = false
					for _, other := range figures {
						far := math.Hypot(other.x-f.x, other.y-f.y)
						if other.row == figureWolf && far < 210 || (other.row == figureTrots || other.row == figureSheep) && math.Abs(other.y-f.y) < 240 && other.y < 640 {
							ok = true
						}
					}
				}
				if _, tale := countryTales(seed, int(seconds/countryRound), seed%3 != 0); !ok && faults < 8 {
					faults++
					t.Errorf("seed %d, amount %v, %+v, %.1f into it: figure %d at %.0f, %.0f is alone", seed, amount, tale, math.Mod(seconds, countryRound), f.row, f.x, f.y)
				}
			}
		}
	}
	if fights < 1000 || waves < 100 || talks < 1000 || answers < 100 || drinks < 1000 {
		t.Errorf("only %d fight, %d shake their staff, %d talk, %d answer and %d drink", fights, waves, talks, answers, drinks)
	}
}

// In a light theme the effect shows as strongly as the user chose, which is a little
// more than half until then, and on a panel no more than that.
func TestBackdropStrengthInLight(t *testing.T) {
	var shown []float32
	scene := *backdropScenes["country"]
	scene.paint = func(_ *ui.Painter, _ ui.Rect, _ sceneMoment, _ [4]s.Color, strength float32) {
		shown = append(shown, strength)
	}
	sheet, before, clock, paused, kept := ui.Rect{W: 800, H: 600}, backdropSheet, backdropClock, backdropPaused, backdropSettings
	t.Cleanup(func() {
		backdropSheet, backdropClock, backdropPaused = before, clock, paused
		setBackdrop(kept)
	})
	least, some, most, far := 0.2, 0.7, 1.0, 9.0
	for _, c := range []struct {
		chosen      *float64
		page, panel float32
	}{{nil, 0.55, 0.4}, {&least, 0.2, 0.2}, {&some, 0.7, 0.4}, {&most, 1, 0.4}, {&far, 1, 0.4}} {
		setBackdrop(appSettings{BackdropEffect: "country", BackdropInLight: true, BackdropTunes: map[string]backdropTune{"country": {Day: c.chosen}}})
		shown = nil
		tt := ui.NewTester(func() {
			ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, _ ui.Rect) {
				choice := &sceneChoice{name: "country", scene: &scene, speed: 1, amount: 1}
				// It has long come up.
				backdropClock.turn, backdropClock.seconds = backdropTurn.Load(), 60
				backdropSheet, backdropPaused = sheet, true
				drawScene(p, false, sheet, choice, backdropDay())
				drawScene(p, false, ui.Rect{X: 100, Y: 100, W: 300, H: 200}, choice, 0.3)
				drawScene(p, true, sheet, choice, 1)
			})
		}, 800, 600)
		tt.Frame()
		tt.Close()
		if len(shown) < 3 || shown[0] != c.page || shown[1] != c.panel || shown[2] != 1 {
			t.Errorf("behind the page, on a panel and at night it shows with %v, not %v", shown, c)
		}
	}
	for effect, want := range map[string]float64{"stars": 0.55, "rain": 0.8, "country": 0.55, "fireworks": 0.55, "snow": 0.85} {
		if got := (backdropTune{}).day(effect); got != want {
			t.Errorf("%s shows with %v until the user chooses", effect, got)
		}
	}
}

// The user sets it below the switch for light themes, for each effect on its own.
func TestBackdropStrengthSetting(t *testing.T) {
	kept := backdropSettings
	t.Cleanup(func() { setBackdrop(kept) })
	a := newApp(fakeOpener{})
	a.settings.BackdropEffect = "country"
	a.settingsChanged()
	tt := ui.NewTester(func() { ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(a.appearanceSettings) }, 900, 1800)
	t.Cleanup(tt.Close)
	tt.Frame()
	if tt.HasText("Strength in light themes") {
		t.Error("it can be set while the effect is hidden")
	}
	a.settings.BackdropInLight = true
	a.settingsChanged()
	redraw()
	tt.Frame()
	// The slider is right of what it says.
	says, ok := tt.Find("55%")
	if !ok {
		t.Fatal("no strength shows")
	}
	tt.ClickAt(ui.Point{X: says.X + 42 + 8 + 179, Y: says.Y + says.H/2})
	tt.Frame()
	if got := a.settings.BackdropTunes["country"].day("country"); got != 1 || backdropDay() != 1 {
		t.Errorf("the slider's end sets %v", got)
	}
	if got := a.settings.BackdropTunes["stars"].day("stars"); got != 0.55 {
		t.Errorf("the stars change too, to %v", got)
	}
}

// All of a tale are gone before the next begins.
func TestCountryStoriesEnd(t *testing.T) {
	for seed := range 80 {
		night := seed%2 == 1
		for round := range 6 {
			for _, amount := range []float64{1, maxTune} {
				now := sceneMoment{sheet: ui.Rect{W: 1280, H: 800}, seconds: float64(round+1)*countryRound - 0.1, choice: sceneChoice{speed: 1, amount: amount, seed: seed}}
				_, tale := countryTales(seed, round, night)
				for _, f := range now.layOutCountry(nil, night) {
					switch f.row {
					case figureKnight, figureRobber, figureRobs, figureFight, figureCart, figureDray, figureRider, figureCaptain, figureCaptive, figureHurt, figureFlees, figureThief, figureSack, figureChases, figureWolf, figureTrots, figureDrives, figureWares, figureTrader:
						t.Fatalf("figure %d is still at %.0f, %.0f as %+v ends, amount %v", f.row, f.x, f.y, tale, amount)
					}
				}
			}
		}
	}
}

// One tale leads to the next, and the first is any of those told in peace.
func TestCountryTalesFollow(t *testing.T) {
	told, atoned, firsts := map[countryEnd]int{}, false, map[countryKind]int{}
	for seed := range 300 {
		night := seed%2 == 1
		_, first := countryTales(seed, 0, night)
		if firsts[first.kind]++; first.uneasy || first.kind == taleHunt {
			t.Fatalf("seed %d begins with %+v", seed, first)
		}
		for round := 1; round < 30; round++ {
			before, tale := countryTales(seed, round, night)
			told[tale.end]++
			if tale.number != round || tale.uneasy != before.after {
				t.Fatalf("%+v follows %+v", tale, before)
			}
			if robbed := before.kind == taleSilver && before.end == endRobbed; robbed && (!tale.uneasy || tale.kind != taleHunt) {
				t.Fatalf("%+v follows the robbery", tale)
			}
			if tale.kind == taleHunt && !tale.uneasy || tale.kind == taleWar && (tale.uneasy || before.kind == taleWar) {
				t.Fatalf("%+v follows %+v", tale, before)
			}
			if tale.kind == taleTrade && (tale.uneasy || before.kind == taleTrade) {
				t.Fatalf("%+v follows %+v", tale, before)
			}
			// One who gets away is with the robbers until they are caught, and one
			// who is caught pays for it before the next comes.
			if before.thief == thiefAway && !tale.joined || before.end == endWon && tale.joined || before.thief == thiefCaught && tale.caught != round {
				t.Fatalf("%+v follows %+v", tale, before)
			}
			if tale.pays(round) {
				atoned = true
				if tale.thief != thiefNone {
					t.Fatalf("another thief comes: %+v", tale)
				}
			}
			if tale.kind == taleHunt && tale.after != (tale.end == endLost) {
				t.Fatalf("%+v", tale)
			}
		}
	}
	for _, kind := range []countryKind{taleSilver, taleWar, taleTrade} {
		if firsts[kind] < 60 {
			t.Errorf("of 300 runs %d begin with %d", firsts[kind], kind)
		}
	}
	if len(told) != 8 || !atoned {
		t.Errorf("told %v", told)
	}
}

// Another speed changes how fast the country goes on, and not where all are.
func TestCountryDoesNotLeap(t *testing.T) {
	// The wagon is on its way in this one.
	seed := 0
	for firstTale(seed, false).kind != taleSilver {
		seed++
	}
	pace, seconds := &effectPace{}, 0.0
	moment := func(speed float64) sceneMoment {
		seconds += 1.0 / 30
		pace.follow(1, seconds, speed, 0)
		return sceneMoment{sheet: ui.Rect{W: 1280, H: 800}, seconds: seconds, ahead: pace.ahead, sway: pace.sway, pace: pace, choice: sceneChoice{speed: speed, amount: 1, seed: seed}}
	}
	layOut := func(now sceneMoment) (at [][2]float64) {
		for _, f := range now.layOutCountry(nil, false) {
			if f.row == figureCart || f.row == figureKnight {
				at = append(at, [2]float64{f.x, f.y})
			}
		}
		return at
	}
	for range 60 * 30 {
		moment(1)
	}
	before := layOut(moment(1))
	for _, speed := range []float64{3, 0.25, 2} {
		after := layOut(moment(speed))
		if len(after) == 0 || len(after) != len(before) {
			t.Fatalf("%d figures after %d at speed %v", len(after), len(before), speed)
		}
		for i := range after {
			if off := math.Hypot(after[i][0]-before[i][0], after[i][1]-before[i][1]); off > 12 {
				t.Errorf("a figure leaps %.0f at speed %v", off, speed)
			}
		}
		before = after
	}
}

// What the GPU draws can be drawn by the Tester too.
func TestCountryShaders(t *testing.T) {
	skipsUnderRace(t)
	t.Cleanup(func() { setBackdrop(appSettings{}) })
	before := shadersRun
	shadersRun = func(*ui.Painter) bool { return true }
	t.Cleanup(func() { shadersRun = before })
	shots, frames := os.Getenv("MYGO_SHOTS"), 30
	if shots != "" {
		frames = 5 * 30
	}
	for _, effect := range []string{"country"} {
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
