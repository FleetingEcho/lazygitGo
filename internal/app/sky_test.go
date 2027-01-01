package app

import (
	"fmt"
	"math"
	"os"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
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
	place := skyPlaceFor("harbin")
	var kinds [weatherKinds]int
	before := weatherAt(place, start).clouds()
	const minutes = 60 * 24 * 10
	for minute := 1; minute <= minutes; minute++ {
		mix := weatherAt(place, start.Add(time.Duration(minute)*36*time.Minute))
		if mix.on > 0.5 {
			mix.from = mix.to
		}
		kinds[mix.from]++
	}
	for minute := 1; minute <= 30*24*60; minute++ {
		next := weatherAt(place, start.Add(time.Duration(minute)*time.Minute)).clouds()
		for _, leap := range []float32{next.flat - before.flat, next.wet - before.wet, next.snow - before.snow, next.fog - before.fog, next.gloom - before.gloom} {
			if abs32(leap) > 0.3 {
				t.Fatalf("from %+v to %+v in a minute", before, next)
			}
		}
		if (next.wet > 0 || next.snow > 0) && next.flat < 0.4 {
			t.Fatalf("it falls out of a clear sky: %+v", next)
		}
		before = next
	}
	for kind, count := range kinds {
		if share := float64(count) / minutes; share < 0.04 || share > 0.7 {
			t.Errorf("%s has %.0f%% of the time", skyWeathers[kind], share*100)
		}
	}
	if (weatherMix{}).clouds() != (skyClouds{}) {
		t.Error("a clear sky is not clear")
	}
	if now := weatherNow("rain", place, start); now.from != weatherRain || now.clouds().wet != 1 {
		t.Error("the rain does not stay")
	}
}

// It snows where and when it is cold, and nowhere else.
func TestSnowFollowsTheSeason(t *testing.T) {
	falls := func(place skyPlace, month time.Month) (rain, snow int) {
		first := int(time.Date(2026, month, 1, 0, 0, 0, 0, time.UTC).Unix() / int64(weatherLasts/time.Second))
		for turn := first; turn < first+30*36; turn++ {
			switch weatherTurn(place, turn) {
			case weatherRain:
				rain++
			case weatherSnow:
				snow++
			}
		}
		return rain, snow
	}
	for _, c := range []struct {
		place      skyPlace
		month      time.Month
		rain, snow bool
	}{
		{skyPlaceFor("harbin"), time.January, false, true}, {skyPlaceFor("harbin"), time.July, true, false},
		{skyPlaceFor("singapore"), time.January, true, false}, {skyPlaceFor("newyork"), time.January, true, true},
		{skyPlaceFor("sydney"), time.July, true, false}, {skyPlace{lat: 65}, time.January, false, true}, {skyPlace{lat: -55}, time.January, true, false},
	} {
		if rain, snow := falls(c.place, c.month); rain > 0 != c.rain || snow > 0 != c.snow {
			t.Errorf("%s (%v) in %v: %d rain, %d snow", c.place.id, c.place.lat, c.month, rain, snow)
		}
	}
	for _, place := range skyPlaces {
		if _, ok := skyClimate[place.id]; !ok {
			t.Errorf("%s has no climate", place.id)
		}
	}
}

// The moon goes from left to right, never leaps while it shows, and is up when one of
// its age is.
func TestMoonGoesItsWay(t *testing.T) {
	place := skyPlaceFor("shanghai")
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	x, _, up := moonOver(place, start)
	for minute := 1; minute < 60*24*60; minute++ {
		at := start.Add(time.Duration(minute) * time.Minute)
		nextX, _, nextUp := moonOver(place, at)
		if math.Abs(nextUp-up) > 0.05 || up > 0.01 && nextUp > 0.01 && (nextX < x-0.002 || nextX > x+0.01) {
			t.Fatalf("%v: from %.3f (%.2f) to %.3f (%.2f)", at, x, up, nextX, nextUp)
		}
		x, up = nextX, nextUp
		night := math.Abs(sunOver(place, at).hour) > math.Pi*0.95
		if age := moonAge(at); night && (age < 0.05 || age > 0.95) && up > 0.01 {
			t.Fatalf("%v: a new moon at midnight", at)
		} else if night && math.Abs(age-0.5) < 0.03 && up < 1 {
			t.Fatalf("%v: no full moon at midnight", at)
		}
	}
}

// The sky is drawn no more often than what moves in it needs.
func TestSkyPace(t *testing.T) {
	clock, seconds := skyNow, backdropClock.seconds
	t.Cleanup(func() {
		skyNow, backdropClock.seconds = clock, seconds
		currentPicture.Store(nil)
		setBackdrop(appSettings{})
	})
	skyNow = func() time.Time { return time.Date(2026, 3, 24, 12, 0, 0, 0, time.UTC) }
	backdropClock.seconds = sceneComesUp + 0.1
	pace := func(hour, weather string) float32 {
		setScene(appSettings{BackdropEffect: skyEffect, BackdropTunes: map[string]backdropTune{skyEffect: {Hour: hour, Weather: weather}}})
		return skyPace()
	}
	for _, c := range []struct {
		hour, weather string
		want          float32
	}{{"noon", "clear", skyDayRate}, {"noon", "overcast", skyDayRate}, {"night", "clear", skyRate}, {"night", "overcast", skyDayRate}, {"blue", "clear", skyRate}, {"blue", "overcast", skyDayRate}, {"noon", "rain", backdropRate}, {"noon", "snow", backdropRate}} {
		if got := pace(c.hour, c.weather); got != c.want {
			t.Errorf("%s, %s: %v pictures, want %v", c.hour, c.weather, got, c.want)
		}
	}
	currentPicture.Store(&windowPicture{})
	if got := pace("night", "clear"); got != skyStillRate {
		t.Errorf("a picture: %v", got)
	}
	seen := 0
	for run := 0.0; run < 3600; run += 0.1 {
		if _, bright := skyMeteor(run); bright > 0 {
			seen++
		}
	}
	if seen < 200 || seen > 800 {
		t.Errorf("shooting stars show for %d tenths of a second in an hour", seen)
	}
}

// Every hour and kind of weather shows, with and without a GPU, over a picture of the
// user's and without one, and the settings choose among them.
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
		fog, snow := shot("noon", "fog"), shot("noon", "snow")
		if noon <= night || noon == rain || snow == noon || snow == rain || gpu && fog == noon {
			t.Errorf("gpu %v: noon %d, night %d, rain %d, fog %d, snow %d", gpu, noon, night, rain, fog, snow)
		}
		if skyPace() != backdropRate {
			t.Error("the snow has too few pictures")
		}
	}
}

// The blue hour is the air and its clouds alone, and no other hour has such clouds. A gray
// sky hides them.
func TestBlueHour(t *testing.T) {
	for hour, tone := range skyTones() {
		if n := tone.numbers; (n[skyDusk] > 0) != (hour == skyBlueHour) {
			t.Errorf("%s: clouds of the blue hour %.1f", skyHourIDs[hour], n[skyDusk])
		} else if hour == skyBlueHour && (n[skyMoonOn] != 0 || n[skyStars] != 0) {
			t.Errorf("a moon of %.1f and stars of %.1f show", n[skyMoonOn], n[skyStars])
		}
	}
	tone := skyTones()[skyBlueHour]
	if clear, gray := (&skyState{tone: tone}).dusk(), (&skyState{tone: tone, clouds: skyClouds{flat: 1}}).dusk(); clear != 1 || gray != 0 {
		t.Errorf("clouds %.1f under a clear sky, %.1f under a gray one", clear, gray)
	}
}

// The platform's own compiler takes the shader too, and not only ours.
func TestSkyShaderCompiles(t *testing.T) {
	if err := skyShow().Wait(); err != nil {
		t.Error(err)
	}
}

// BLUE_PICTURES=folder draws the blue hour to look at, alone and behind the app.
func TestPaintBlueHourPictures(t *testing.T) {
	to := os.Getenv("BLUE_PICTURES")
	if to == "" {
		t.Skip("BLUE_PICTURES is not set")
	}
	before := shadersRun
	t.Cleanup(func() { shadersRun = before; setBackdrop(appSettings{}) })
	shadersRun = func(*ui.Painter) bool { return true }
	a, tt, _ := newScreenshotHarness(t, true)
	a.settings.BackdropInLight = true
	a.settingsChanged()
	tt.Frame()
	a.settings.BackdropEffect = skyEffect
	a.settings.BackdropTunes = map[string]backdropTune{skyEffect: {Hour: "blue", Weather: "clear"}}
	for _, dark := range []bool{true, false} {
		tt.SetDark(dark)
		a.settingsChanged()
		redraw()
		tt.Frame()
		tt.Advance(time.Second / 10)
		backdropClock.seconds = 40
		redraw()
		tt.Advance(time.Second / 10)
		saveScreenshot(t, to, map[bool]string{true: "blue-app-dark", false: "blue-app-light"}[dark], tt)
	}
	for _, seconds := range []float64{40, 400, 900} {
		state := skyWish{hour: "blue", weather: "clear", light: 1}.state()
		alone := ui.NewTester(func() {
			ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
				state.paint(p, r, sceneMoment{sheet: r, seconds: seconds, choice: sceneChoice{speed: 1}}, 1, state.behindText())
			})
		}, 1280, 800)
		alone.Frame()
		saveScreenshot(t, to, fmt.Sprintf("blue-%.0f", seconds), alone)
		alone.Close()
	}
}
