package app

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
)

// Nobody jumps about in the stories, whatever the speed and amount, and those who
// play in them come and go.
func TestCountryStories(t *testing.T) {
	sheet := ui.Rect{W: 1280, H: 800}
	for _, amount := range []float64{minTune, 1, maxTune} {
		var seen [figureRows]bool
		lead := map[figureRow][2]float64{}
		for step := range int(2 * countryRound * 5) {
			now := sceneMoment{sheet: sheet, seconds: 0.2 * float64(step+1), choice: sceneChoice{speed: 1, amount: amount}}
			knights := 0
			figures := now.layOutCountry(nil, false)
			if len(figures) > 600 {
				t.Fatalf("%d figures at %v", len(figures), now.seconds)
			}
			for _, f := range figures {
				if math.IsNaN(f.x) || math.IsNaN(f.y) || f.step < 0 || f.step > figureSteps || f.alpha <= 0 || f.alpha > 1 {
					t.Fatalf("at %v: %+v", now.seconds, f)
				}
				if f.row == figureGlow {
					t.Fatalf("a torch burns by day at %v", now.seconds)
				}
				seen[f.row] = true
				if f.row != figureKnight {
					continue
				}
				knights++
				if last, ok := lead[f.row]; ok && math.Hypot(f.x-last[0], f.y-last[1]) > 0.2*countryGallops*1.6 {
					t.Fatalf("the knight jumps from %v to %v, %v at %v", last, f.x, f.y, now.seconds)
				}
				lead[f.row] = [2]float64{f.x, f.y}
			}
			if knights > 1 {
				t.Fatalf("%d knights at %v", knights, now.seconds)
			}
			if knights == 0 {
				clear(lead)
			}
		}
		for row, ok := range seen {
			if !ok {
				t.Errorf("amount %v: no figure %d in either story", amount, row)
			}
		}
	}
}

// The robbers are gone, and the troop has left, before their story ends.
func TestCountryStoriesEnd(t *testing.T) {
	for _, round := range []float64{1, 2} {
		now := sceneMoment{sheet: ui.Rect{W: 1280, H: 800}, seconds: round*countryRound - 0.1, choice: sceneChoice{speed: 1, amount: 1}}
		for _, f := range now.layOutCountry(nil, true) {
			switch f.row {
			case figureKnight, figureRobber, figureRobs, figureFight, figureCart, figureDray, figureRider, figureCaptain:
				t.Errorf("figure %d is still at %.0f, %.0f as round %v ends", f.row, f.x, f.y, round)
			}
		}
	}
}
