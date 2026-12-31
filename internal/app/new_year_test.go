package app

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/app/i18n"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/ui"
)

func TestNewYearHasItsDays(t *testing.T) {
	for day, want := range map[string]bool{"2026-12-30 23:59": false, "2026-12-31 00:00": true, "2027-01-07 23:59": true, "2027-01-08 00:00": false, "2027-12-31 12:00": false} {
		at, err := time.ParseInLocation("2006-01-02 15:04", day, time.Local)
		if err != nil {
			t.Fatal(err)
		}
		if newYearDays(at) != want {
			t.Errorf("%s: %v", day, !want)
		}
	}
}

func TestNewYearShowsOnceAndChangesNothing(t *testing.T) {
	s, tt, _ := newShellTester(t, repository.Snapshot{})
	t.Cleanup(s.shutdown)
	a := s.activeApp()
	a.settings.BackdropEffect = "snow"
	s.openNewYear(a)
	tt.Frame()
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		s.newYear.began = s.newYear.began.Add(-6200 * time.Millisecond)
		saveScreenshot(t, dir, "new-year-window", tt)
	}
	if !tt.HasText("Skip (10)") || !tt.HasText("Keep the fireworks") {
		t.Fatalf("no show: %q", tt.Texts())
	}
	if kept := loadAppSettings(s.pathUserData); kept.NewYearSeen != newYear || kept.BackdropEffect != "snow" {
		t.Errorf("kept %d, %q", kept.NewYearSeen, kept.BackdropEffect)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if s.newYear.open || tt.HasText("Skip (10)") {
		t.Fatal("Escape did not close it")
	}
	if s.openNewYear(a); s.newYear.open {
		t.Fatal("it came a second time")
	}
	// It can be played again from What's new.
	a.settings.NewsSeen = []string{"issues"}
	for _, feature := range whatsNew() {
		if feature.id == newYearNews {
			feature.try(a)
		}
	}
	tt.Frame()
	if kept := loadAppSettings(s.pathUserData).NewsSeen; !slices.Equal(kept, []string{"issues", newYearNews}) {
		t.Errorf("it is still told of, or others are not: %q", kept)
	}
	if !s.newYear.open || a.whatsNewOpen || !tt.HasText("Skip (10)") {
		t.Fatal("it did not play again")
	}
}

// Where the system asks for less motion, the wish alone stands for a while.
func TestNewYearKeepsStillWhenAsked(t *testing.T) {
	s, tt, _ := newShellTester(t, repository.Snapshot{})
	t.Cleanup(s.shutdown)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	s.openNewYear(s.activeApp())
	tt.Frame()
	tt.Frame()
	if !s.newYear.open || !s.newYear.began.IsZero() || s.newYear.left != newYearStill {
		t.Fatalf("%+v", s.newYear)
	}
}

func TestNewYearFireworksCanStay(t *testing.T) {
	t.Cleanup(func() { setBackdrop(appSettings{}) })
	s, tt, _ := newShellTester(t, repository.Snapshot{})
	t.Cleanup(s.shutdown)
	a := s.activeApp()
	s.openNewYear(a)
	tt.Frame()
	if err := tt.Click("Keep the fireworks"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if s.newYear.open || a.settings.BackdropEffect != "fireworks" {
		t.Fatalf("open %v, effect %q", s.newYear.open, a.settings.BackdropEffect)
	}
}

func TestNewYearSparksStayFew(t *testing.T) {
	sheet, most := ui.Rect{W: 1280, H: 800}, 0
	for i := range 100 {
		sparks := newYearSparks(nil, sheet, float64(i)/10)
		most = max(most, len(sparks))
		for _, m := range sparks {
			if m.tail < 0 || m.head < 0 || m.head > 1 || m.width <= 0 {
				t.Fatalf("at %d: %+v", i, m)
			}
		}
	}
	t.Logf("at most %d sparks", most)
	if most > 5000 {
		t.Errorf("%d sparks at once", most)
	}
}

func BenchmarkNewYearSparks(b *testing.B) {
	var sparks []fireworkSpark
	for i := range b.N {
		sparks = newYearSparks(sparks[:0], ui.Rect{W: 1600, H: 1000}, float64(i%100)/10)
	}
}

// TestNewYearWishPictures paints the wish in each language when told where to.
func TestNewYearWishPictures(t *testing.T) {
	to, language := os.Getenv("MYGO_NEW_YEAR_WISH"), currentLanguage
	if to == "" {
		t.Skip("paints the pictures only when told where to")
	}
	before := shadersRun
	shadersRun = func(*ui.Painter) bool { return true }
	t.Cleanup(func() { shadersRun, currentLanguage = before, language })
	for _, choice := range i18n.Choices {
		currentLanguage = choice.Code
		// The smallest window there is.
		picture := ui.RenderDraw(720, 480, 1, func(p *ui.Painter, r ui.Rect) { paintNewYearAt(p, r, 8.7, nil) })
		f, err := os.Create(filepath.Join(to, "wish-"+choice.Code+".png"))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, picture); err != nil {
			t.Fatal(err)
		}
		f.Close()
	}
}

// TestNewYearPictures paints the show when told where to: MYGO_NEW_YEAR is the
// folder, and MYGO_NEW_YEAR_PART one of six parts of it.
func TestNewYearPictures(t *testing.T) {
	to := os.Getenv("MYGO_NEW_YEAR")
	if to == "" {
		t.Skip("paints the pictures only when told where to")
	}
	before, language := shadersRun, currentLanguage
	shadersRun, currentLanguage = func(*ui.Painter) bool { return true }, os.Getenv("MYGO_NEW_YEAR_LANGUAGE")
	t.Cleanup(func() { shadersRun, currentLanguage = before, language })
	part, rate, parts := 0, 30, 6
	fmt.Sscan(os.Getenv("MYGO_NEW_YEAR_PART"), &part)
	fmt.Sscan(os.Getenv("MYGO_NEW_YEAR_RATE"), &rate)
	for i := part; i < rate*newYearLength; i += parts {
		picture := ui.RenderDraw(1280, 800, 1, func(p *ui.Painter, r ui.Rect) { paintNewYearAt(p, r, float64(i)/float64(rate), nil) })
		f, err := os.Create(filepath.Join(to, fmt.Sprintf("%04d.png", i)))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, picture); err != nil {
			t.Fatal(err)
		}
		f.Close()
	}
}
