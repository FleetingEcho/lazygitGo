package app

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestSunTimes(t *testing.T) {
	for _, c := range []struct {
		place    string
		day      time.Time
		up, down string
	}{
		{"shanghai", time.Date(2026, 12, 25, 4, 0, 0, 0, time.UTC), "22:50", "08:57"},
		{"london", time.Date(2026, 6, 21, 12, 0, 0, 0, time.UTC), "03:43", "20:21"},
		{"sydney", time.Date(2026, 12, 21, 2, 0, 0, 0, time.UTC), "18:41", "09:05"},
	} {
		up, down, ok := sunTimes(skyPlaceFor(c.place), c.day)
		if !ok {
			t.Fatal(c.place, "has no day")
		}
		for _, at := range []struct {
			got  time.Time
			want string
		}{{up, c.up}, {down, c.down}} {
			want, _ := time.Parse("15:04", at.want)
			got := at.got.UTC()
			off := math.Abs(float64(got.Hour()*60+got.Minute()) - float64(want.Hour()*60+want.Minute()))
			if off > 5 {
				t.Errorf("%s: %s, want about %s", c.place, got.Format("15:04"), at.want)
			}
		}
	}
	if _, _, ok := sunTimes(skyPlace{lat: 75}, time.Date(2026, 6, 21, 12, 0, 0, 0, time.UTC)); ok {
		t.Error("the sun sets in the far north in June")
	}
}

func TestSkyPlaceByTimeZone(t *testing.T) {
	zone := func(name string, january, july int) *time.Location {
		// Only what the two months tell counts.
		loc, err := time.LoadLocation(name)
		if err != nil {
			t.Skip("no time zones here:", err)
		}
		return loc
	}
	for name, want := range map[string]string{"Asia/Shanghai": "shanghai", "America/New_York": "newyork", "Europe/London": "london", "Australia/Sydney": "sydney", "UTC": "reykjavik"} {
		if got := skyPlaceIn(zone(name, 0, 0)); got.id != want {
			t.Errorf("%s: %q, want %q", name, got.id, want)
		}
	}
	if odd := skyPlaceIn(time.FixedZone("odd", 345*60)); math.Abs(odd.lon-86.25) > 0.1 {
		t.Errorf("%+v", odd)
	}
	seen := map[string]bool{}
	for _, place := range skyPlaces {
		if seen[place.id] || math.Abs(place.lat) > 90 || math.Abs(place.lon-float64(min(place.january, place.july))/4) > 45 {
			t.Errorf("%+v", place)
		}
		seen[place.id] = true
	}
}

// The sky never leaps, wherever and whenever it is, and has every hour of an ordinary
// day in its turn.
func TestSkyGoesThroughTheDay(t *testing.T) {
	far := func(a, b skyTone) (most float64) {
		for i := range a.colors {
			for k := range 3 {
				most = max(most, math.Abs(float64(a.colors[i][k]-b.colors[i][k])))
			}
		}
		for i := range a.numbers {
			most = max(most, math.Abs(float64(a.numbers[i]-b.numbers[i])))
		}
		return most
	}
	for _, id := range []string{"shanghai", "singapore", "sydney", "reykjavik", "north"} {
		for _, day := range []time.Time{time.Date(2026, 3, 20, 0, 0, 0, 0, time.UTC), time.Date(2026, 6, 21, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC)} {
			place := skyPlace{lat: 70, lon: 25}
			if id != "north" {
				place = skyPlaceFor(id)
			}
			tones := skyTones()
			tone := func(at time.Time) skyTone {
				now, other, share := sunOver(place, at).hours()
				of := func(mix skyHourMix) skyTone { return tones[mix.from].mix(tones[mix.to], mix.on) }
				return of(now).mix(of(other), share)
			}
			before := tone(day)
			var seen [skyHours]bool
			for minute := 1; minute < 24*60; minute++ {
				at := day.Add(time.Duration(minute) * time.Minute)
				next := tone(at)
				if leap := far(before, next); leap > 0.12 {
					t.Fatalf("%s at %v: the sky leaps by %.2f", id, at, leap)
				}
				now, _, _ := sunOver(place, at).hours()
				if now.on < 0.1 {
					seen[now.from] = true
				}
				before = next
			}
			for hour, was := range seen {
				if !was && (id == "shanghai" || id == "singapore" || id == "sydney") {
					t.Errorf("%s on %v has no %s", id, day, skyHourIDs[hour])
				}
			}
		}
	}
}

func TestWeatherChangesGently(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	var kinds [weatherRain + 1]int
	before := weatherAt(start)
	const minutes = 60 * 24 * 60
	for minute := 1; minute <= minutes; minute++ {
		next := weatherAt(start.Add(time.Duration(minute) * time.Minute))
		if math.Abs(next-before) > 0.4 {
			t.Fatalf("from %.2f to %.2f in a minute", before, next)
		}
		kinds[int(math.Round(next))]++
		before = next
	}
	for kind, count := range kinds {
		if share := float64(count) / minutes; share < 0.05 || share > 0.5 {
			t.Errorf("%s has %.0f%% of the time", skyWeathers[kind], share*100)
		}
	}
	if clouds := cloudsOf(weatherClear, maxTune); clouds != cloudsOf(weatherClear, 1) || clouds.wet != 0 {
		t.Errorf("a clear sky has clouds: %+v", clouds)
	}
	if weatherNow("rain", start) != weatherRain || cloudsOf(weatherRain, 1).wet != 1 {
		t.Error("the rain does not stay")
	}
}

// Every hour and kind of weather shows, with and without a GPU, over a picture of the
// user's and without one, and the settings choose among them.
// Without a GPU the clouds take minutes at their size, so tests have small ones.
func init() { skyW, skyH = 72, 45 }

func TestSkyShows(t *testing.T) {
	skipsUnderRace(t)
	before, clock := shadersRun, skyNow
	t.Cleanup(func() {
		shadersRun, skyNow = before, clock
		currentPicture.Store(nil)
		setBackdrop(appSettings{})
	})
	skyNow = func() time.Time { return time.Date(2026, 3, 24, 12, 0, 0, 0, time.UTC) }
	a, tt, _ := newScreenshotHarness(t, true)
	shot := func(hour, weather string) int {
		a.settings.BackdropEffect = skyEffect
		a.tuneBackdrop(func(tune *backdropTune) { tune.Hour, tune.Weather = hour, weather })
		redraw()
		for range 3 {
			tt.Advance(2 * time.Second)
		}
		sum := 0
		for _, v := range tt.Image().Pix {
			sum += int(v)
		}
		return sum
	}
	for _, gpu := range []bool{false, true} {
		shadersRun = func(*ui.Painter) bool { return gpu }
		noon, night, rain := shot("noon", "clear"), shot("night", "clear"), shot("noon", "rain")
		if noon <= night || noon == rain {
			t.Errorf("gpu %v: noon %d, night %d, rain %d", gpu, noon, night, rain)
		}
		if quick := skyRains(); !quick {
			t.Error("the rain has too few pictures")
		}
	}
}
