package app

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
)

// Another speed, or another way to rise, changes what comes and not where things
// are. It is told by how far they go in the next picture, long after the start.
func TestSettingsDoNotMakeAnEffectLeap(t *testing.T) {
	sheet := ui.Rect{W: 1280, H: 800}
	const frame = 1.0 / 30
	for _, effect := range []string{"snow", "petals", "leaves", "bubbles", "fireflies", "lanterns"} {
		scene := backdropScenes[effect]
		pace := &effectPace{}
		choice := sceneChoice{scene: scene, speed: 1, amount: 1, lie: 30}
		seconds := 0.0
		next := func() []backdropSprite {
			seconds += frame
			pace.follow(1, seconds, choice.speed, 0)
			return scene.layOut(sceneMoment{choice: choice, sheet: sheet, seconds: seconds, ahead: pace.ahead, sway: pace.sway, pace: pace}, nil)
		}
		// leaps is how many are not near where one of that kind and tint was.
		leaps := func(before, after []backdropSprite) (count int) {
			for _, a := range after {
				nearest := math.Inf(1)
				for _, b := range before {
					if a.kind == b.kind && a.tint == b.tint {
						nearest = min(nearest, math.Hypot(float64(a.x-b.x), float64(a.y-b.y)))
					}
				}
				if nearest > 12 {
					count++
				}
			}
			return count
		}
		for range 300 * 30 {
			next()
		}
		for _, speed := range []float64{3, 0.25, 2, 1} {
			// Some always end their way and set out anew.
			usual := 0
			before := next()
			for range 30 {
				after := next()
				usual = max(usual, leaps(before, after), leaps(after, before))
				before = after
			}
			choice.speed = speed
			after := next()
			if n := leaps(before, after); n > usual+2 {
				t.Errorf("%s: %d of %d leap at speed %v, usually %d", effect, n, len(after), speed, usual)
			}
			if gone := leaps(after, before); gone > usual+2 {
				t.Errorf("%s: %d of %d are gone at speed %v", effect, gone, len(before), speed)
			}
			for range 60 * 30 {
				next()
			}
		}
		if effect == "lanterns" {
			before := next()
			choice.way = "up-right"
			if n := leaps(before, next()); n > 1 {
				t.Errorf("%d lanterns leap as they are to rise another way", n)
			}
		}
	}
}

func TestFireworksGoOnAtAnotherSpeed(t *testing.T) {
	pace := &effectPace{}
	at := func(seconds, speed float64) float64 {
		pace.follow(1, seconds, speed, fireworkDark)
		return sceneMoment{seconds: seconds, ahead: pace.ahead, choice: sceneChoice{speed: speed}}.fireworkTime()
	}
	if got := at(600, 1); got != 600 {
		t.Fatalf("the show is at %v", got)
	}
	for _, c := range []struct{ seconds, speed, want float64 }{{600, 3, 600}, {610, 3, 630}, {610, 0.25, 630}, {614, 0.25, 631}} {
		if got := at(c.seconds, c.speed); math.Abs(got-c.want) > 1e-6 {
			t.Errorf("at %v seconds and speed %v the show is at %v, want %v", c.seconds, c.speed, got, c.want)
		}
	}
}

func TestLanternsRiseTheChosenWay(t *testing.T) {
	at := func(way string, seconds float64) sceneMoment {
		return sceneMoment{sheet: ui.Rect{W: 1280, H: 800}, seconds: seconds, choice: sceneChoice{speed: 1, amount: 1, way: way}}
	}
	for way, sign := range map[string]float64{"": 0, "up": 0, "down": 0, "up-right": 1, "up-left": -1} {
		if lean := at(way, 100).lanternLean(100); lean*sign < 0 || (lean == 0) != (sign == 0) {
			t.Errorf("%q leans %v", way, lean)
		}
	}
	left, right := false, false
	for setsOut := range 2000 {
		lean := at("random", 100).lanternLean(float64(setsOut))
		left, right = left || lean < -0.3, right || lean > 0.3
		if next := at("random", 100).lanternLean(float64(setsOut) + 1); math.Abs(next-lean) > 0.12 {
			t.Fatalf("the wind turns from %v to %v in a second", lean, next)
		}
	}
	if !left || !right {
		t.Error("at random they rise to one side alone")
	}
	for _, way := range []string{"up-right", "up-left", "random"} {
		if n := len(layOutLanterns(at(way, 400), nil)); n < 30 {
			t.Errorf("%d lanterns rise %s", n, way)
		}
	}
}

// The sky fills with one lantern after another, at first and when there are to
// be more, and those that are too many rise to the end of their way.
func TestLanternsSetOutOneByOne(t *testing.T) {
	pace := &effectPace{}
	choice := sceneChoice{speed: 1, amount: 1}
	seconds, count := 0.0, 0
	run := func(until float64) {
		t.Helper()
		for seconds < until {
			seconds += 1.0 / 30
			pace.follow(1, seconds, choice.speed, 0)
			now := sceneMoment{choice: choice, sheet: ui.Rect{W: 2560, H: 1400}, seconds: seconds, ahead: pace.ahead, sway: pace.sway, pace: pace}
			n := len(layOutLanterns(now, nil))
			if n > count+2 || n < count-3 {
				t.Fatalf("from %d to %d lanterns at once at %.1f seconds", count, n, seconds)
			}
			count = n
		}
	}
	for _, c := range []struct {
		seconds     float64
		least, most int
	}{{3, 1, 1}, {10, 2, 3}, {20, 4, 8}, {30, 8, 14}, {60, 25, 45}, {200, 200, 260}} {
		if run(c.seconds); count < c.least || count > c.most {
			t.Errorf("%d lanterns after %v seconds, want %d to %d", count, c.seconds, c.least, c.most)
		}
	}
	full := count
	choice.amount = 2
	if run(210); count < full+5 || count > full+25 {
		t.Errorf("from %d to %d lanterns 10 seconds after there are to be more", full, count)
	}
	choice.amount = 0.5
	if run(400); count > full/2+2 {
		t.Errorf("%d lanterns are left of %d", count, full)
	}
	choice.amount = 1
	if run(600); count < full-2 {
		t.Errorf("%d lanterns came back, want %d", count, full)
	}
}
