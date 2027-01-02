package app

import (
	"fmt"
	"math"
	"os"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// BEACH_PICTURES=folder go test -run TestPaintBeachLife . paints the animals from near by, step
// by step.
func TestPaintBeachLife(t *testing.T) {
	to := os.Getenv("BEACH_PICTURES")
	if to == "" {
		t.Skip("BEACH_PICTURES is not set")
	}
	for _, kind := range []beachKind{beachGull, beachCrab, beachHermit} {
		t.Run(fmt.Sprint(kind), func(t *testing.T) {
			tt := ui.NewTester(func() {
				ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
					p.Fill(r, map[bool]s.Color{true: s.Hex("#3f97e0"), false: s.Hex("#f6ead2")}[kind == beachGull], 0)
					for i := range 6 {
						view := beachView{turn: 0, horizon: 0.9, eye: 1.7, away: 5}
						one := beachBeing{kind: kind, at: beachPoint{z: 2.6}, heading: 2.4, size: 0.2, step: float64(i) * 1.05, out: 1, shown: 1}
						switch kind {
						case beachGull:
							view.horizon = 0.5
							one.at.y, one.size, one.heading, one.out = 2, 0.9, 1.2+0.5*float64(i), -0.3+0.2*float64(i)
						case beachHermit:
							one.out = min(1, float64(i)/3)
						}
						of := beachMoment{w: 300, h: 260, view: view}
						box, _ := one.box(of)
						place := box
						place.X, place.Y = place.X+float32(i%3)*300, place.Y+float32(i/3)*260
						beachLife[kind]().Draw(p, place, shader.Options{Uniforms: map[string]any{
							"View": of.values()["View"], "Sheet": []float32{300, 260}, "Corner": []float32{box.X, box.Y},
							"At":      []float32{float32(one.at.x), float32(one.at.y), float32(one.at.z), float32(one.size)},
							"Heading": float32(one.heading), "Step": float32(one.step), "Out": float32(one.out), "Shown": float32(1),
						}})
					}
				})
			}, 900, 520)
			defer tt.Close()
			tt.Frame()
			saveScreenshot(t, to, fmt.Sprintf("life-%d", kind), tt)
		})
	}
}

func beachAt(seconds, waves float64, tune backdropTune) beachMoment {
	return beachMoment{w: 1280, h: 800, seconds: seconds, waves: waves, view: tune.beachView()}
}

// From every view each of them comes by, and none is there all the time. The crab keeps out of
// the water, and none jumps from one place to another.
func TestBeachAnimalsComeAndGo(t *testing.T) {
	for name, tune := range map[string]backdropTune{
		"along": {}, "sea": {Shore: "sea"}, "above": {Shore: "above"}, "left": {Shore: "sea", Turn: new(-maxBeachAngle)},
		"right": {Shore: "sea", Turn: new(maxBeachAngle)}, "high": {Height: new(maxBeachHeight)}, "low": {Height: new(minBeachHeight)},
	} {
		t.Run(name, func(t *testing.T) {
			const step, long = 0.1, 900.0
			seen, last := [3]int{}, map[beachKind]beachBeing{}
			for seconds := 21.0; seconds < 21+long; seconds += step {
				of := beachAt(seconds, 1, tune)
				now := map[beachKind]beachBeing{}
				for _, one := range of.beings() {
					if _, shows := one.box(of); !shows {
						continue
					}
					if _, already := now[one.kind]; !already {
						seen[one.kind]++
						now[one.kind] = one
					}
				}
				for _, kind := range []beachKind{beachCrab, beachHermit} {
					one, is := now[kind]
					before, was := last[kind]
					if is && was && math.Hypot(one.at.x-before.at.x, one.at.z-before.at.z) > 0.45 {
						t.Fatalf("at %.1f s kind %d goes from %v to %v", seconds, kind, before.at, one.at)
					}
				}
				last = now
			}
			for kind, count := range seen {
				if share := float64(count) * step / long; share < 0.03 || share > 0.85 {
					t.Errorf("kind %d is there %.0f%% of the time", kind, share*100)
				}
			}
		})
	}
	for _, waves := range []float64{minWaves, 1, maxWaves} {
		for seconds := 21.0; seconds < 400; seconds += 0.1 {
			for along := -6.0; along < 7; along += 3 {
				dry, _ := beachDry(seconds, along, waves)
				if water := beachWater(seconds, along, waves); dry < water-0.05 {
					t.Fatalf("waves of %v at %.1f s: the crab is %.2f m up and the water %.2f m", waves, seconds, dry, water)
				}
			}
		}
	}
}

// The water of the picture never stands higher than the animals take it to.
func TestBeachAnimalsKnowTheWater(t *testing.T) {
	for seconds := 21.0; seconds < 50; seconds += 1.7 {
		of := beachMoment{seconds: seconds, waves: 1}
		for i, v := range beachProbe(t, "waterAt(at)", 60, -8, 8, 6, of) {
			along := -8 + 16*(float64(i)+0.5)/60
			if most := beachWater(seconds, along, 1); v > most+0.03 {
				t.Fatalf("at %.1f s and %.1f m along it stands %.2f m up, not %.2f", seconds, along, v, most)
			}
		}
	}
}

// Turned off, there are none, and the picture is another one.
func TestBeachAnimalsCanBeTurnedOff(t *testing.T) {
	settings := appSettings{BackdropTunes: map[string]backdropTune{"beach": {Bare: true}}}
	if !sceneChoiceOf(settings, "beach").bare || sceneChoiceOf(appSettings{}, "beach").bare {
		t.Error("the choice does not reach the scene")
	}
	for name, look := range map[beachKind]*shader.Shader{beachGull: beachLife[beachGull](), beachCrab: beachLife[beachCrab](), beachHermit: beachLife[beachHermit]()} {
		if err := look.Wait(); err != nil {
			t.Errorf("kind %d: %v", name, err)
		}
	}
	// Painted over a plain sheet they show, each in its box.
	of := beachAt(25, 1, backdropTune{Shore: "sea"})
	of.w, of.h = 320, 200
	tt := ui.NewTester(func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
			p.Fill(r, s.Hex("#ffffff"), 0)
			paintBeachLife(p, of)
		})
	}, 320, 200)
	defer tt.Close()
	tt.Frame()
	picture, colored := tt.Image(), 0
	for i := 0; i < len(picture.Pix); i += 4 {
		if picture.Pix[i+2] < 200 {
			colored++
		}
	}
	if colored < 20 || colored > 320*200/10 {
		t.Errorf("%d pixels show an animal", colored)
	}
}

// While one walks its legs do too: they swing as far as it goes, and one that stands keeps
// them still.
func TestBeachAnimalsWalkOnTheirLegs(t *testing.T) {
	const step = 0.02
	for name, one := range map[string]struct {
		of    func(beachMoment) (beachBeing, bool)
		least float64
	}{"crab": {beachMoment.crab, 20}, "hermit": {beachMoment.hermit, 40}} {
		walked, swung, slid, fastest := 0.0, 0.0, 0.0, 0.0
		var before beachBeing
		was := false
		for seconds := 21.0; seconds < 500; seconds += step {
			now, is := one.of(beachAt(seconds, 1, backdropTune{}))
			if is && was {
				way := math.Hypot(now.at.x-before.at.x, now.at.z-before.at.z)
				legs := math.Abs(math.Remainder(now.step-before.step, 2*math.Pi))
				walked, swung = walked+way, swung+legs
				if way/step > 0.15 && legs/step < 3 {
					slid += step
				}
				fastest = max(fastest, legs/step)
			}
			before, was = now, is
		}
		if walked < 5 || swung < one.least*walked {
			t.Errorf("the %s went %.1f m and its legs %.0f", name, walked, swung)
		}
		if slid > 0 {
			t.Errorf("the %s slides for %.2f s", name, slid)
		}
		// Faster and they would be a blur, or seem to stand.
		if fastest > 75 {
			t.Errorf("the legs of the %s go %.0f a second", name, fastest)
		}
		t.Logf("%s: %.1f m, %.0f a meter, slides %.2f s, at most %.0f a second", name, walked, swung/walked, slid, fastest)
	}
}
