package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestFireworksFollowOneAnother(t *testing.T) {
	sheet := ui.Rect{W: 1280, H: 800}
	scene := backdropScenes["fireworks"]
	const rate = 10
	var kinds [fireworkThousand + 1]bool
	flowers, dark, longest, most := 0, 0, 0, 0
	var sparks []fireworkSpark
	for step := range 600 * rate {
		now := sceneMoment{sheet: sheet, seconds: float64(step) / rate, choice: sceneChoice{scene: scene, speed: 1, amount: 1}}
		sparks = now.layOutFireworks(sparks[:0], scene.night)
		most = max(most, len(sparks))
		open := false
		for _, m := range sparks {
			if m.tail < 0 || m.head < 0 || m.head > 1 || m.width <= 0 {
				t.Fatalf("at %v: %+v", now.seconds, m)
			}
			if m.glow {
				open = true
			} else if m.bx < -sheet.W*0.2 || m.bx > sheet.W*1.2 || m.by > sheet.H+1 {
				t.Fatalf("at %v a spark is far outside the window: %+v", now.seconds, m)
			}
		}
		if step == 0 && !open {
			t.Error("the sky is dark where the effect stands still")
		}
		if open {
			flowers++
			dark = 0
		} else if dark++; dark > longest {
			longest = dark
		}
	}
	for series := range fireworkSeries {
		for turn := range 40 {
			now := sceneMoment{sheet: sheet}
			kinds[now.fireworkShell(series, turn, scene.night).kind] = true
		}
	}
	for kind, seen := range kinds {
		if !seen {
			t.Errorf("no firework of kind %d", kind)
		}
	}
	t.Logf("a flower is open %d%% of the time, the longest dark lasts %.1fs, at most %d sparks", flowers*100/(600*rate), float64(longest)/rate, most)
	if longest > 15*rate {
		t.Errorf("nothing for %v seconds", longest/rate)
	}
	if most > 4000 {
		t.Errorf("%d sparks at once", most)
	}
}

func BenchmarkLayOutFireworks(b *testing.B) {
	scene := backdropScenes["fireworks"]
	var sparks []fireworkSpark
	b.ReportAllocs()
	for i := range b.N {
		now := sceneMoment{sheet: ui.Rect{W: 1280, H: 800}, seconds: float64(i%6000) / 10, choice: sceneChoice{scene: scene, speed: 1, amount: 1}}
		sparks = now.layOutFireworks(sparks[:0], scene.night)
	}
}
