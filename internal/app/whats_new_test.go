package app

import (
	"os"
	"slices"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/app/i18n"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/ui"
)

func TestUnseenNewsLeavesOutWhatWasSeen(t *testing.T) {
	var news []featureNews
	for _, id := range []string{"e", "d", "c", "b", "a"} {
		news = append(news, featureNews{id: id})
	}
	for _, c := range []struct {
		seen []string
		want string
	}{{nil, "edc"}, {[]string{"a", "b", "c"}, "ed"}, {[]string{"d"}, "ecb"}, {[]string{"a", "b", "c", "d", "e", "gone"}, ""}} {
		got := ""
		for _, feature := range unseenNews(slices.Clone(news), c.seen) {
			got += feature.id
		}
		if got != c.want {
			t.Errorf("after %v: %q, want %q", c.seen, got, c.want)
		}
	}
}

// The list is written by hand.
func TestWhatsNewIsWellFormed(t *testing.T) {
	if len(whatsNew()) == 0 {
		t.Error("no features")
	}
	ids := map[string]bool{}
	for _, feature := range whatsNew() {
		if feature.id == "" || ids[feature.id] || feature.icon == nil {
			t.Errorf("%q needs an icon and an id of its own, not %q", feature.title, feature.id)
		}
		ids[feature.id] = true
		for _, text := range []string{feature.title, feature.text} {
			for _, choice := range i18n.Choices[1:] {
				if i18n.Translations[choice.Code][text] == "" {
					t.Errorf("%s has no translation of %q", choice.Code, text)
				}
			}
		}
	}
}

func newsPicker(t *testing.T, recents bool) (*app, *ui.Tester) {
	t.Helper()
	a := newApp(screenshotOpener{snapshot: repository.Snapshot{}})
	a.pathUserData = t.TempDir()
	a.settingsLoaded = true
	a.historyLoaded = true
	if recents {
		a.recentRepositories = []recentRepository{{Path: "/work/project", LastOpened: timeNow()}}
	}
	tt := ui.NewTester(a.view, 1280, 800)
	t.Cleanup(tt.Close)
	redraw()
	tt.Frame()
	redraw()
	tt.Frame()
	return a, tt
}

func TestHomeTellsOfNewFeaturesOnce(t *testing.T) {
	first := whatsNew()[0]
	a, tt := newsPicker(t, true)
	if !tt.HasText(first.title) {
		t.Fatalf("no news on Home: %q", tt.Texts())
	}
	// Trying one leaves the others there.
	if err := tt.Click("Try Commit types at a glance"); err != nil {
		t.Fatal(err)
	}
	if !a.settingsUI.open || a.settingsUI.page != settingsPageBehavior {
		t.Fatal("Try did not open the setting")
	}
	a.closeSettings()
	redraw()
	tt.Frame()
	if err := tt.Click("Close what's new"); err != nil {
		t.Fatal(err)
	}
	redraw()
	tt.Frame()
	if tt.HasText(first.title) {
		t.Error("the card stays after it is closed")
	}
	if kept := loadAppSettings(a.pathUserData).NewsSeen; len(kept) != len(whatsNew()) {
		t.Errorf("the settings keep %q as seen", kept)
	}
	// The way back at the foot lists every feature, over Home.
	if err := tt.Click("What's new"); err != nil {
		t.Fatal(err)
	}
	redraw()
	tt.Frame()
	if !tt.HasText(first.title) || !tt.HasText("Absorb staged changes") || !a.modalOpen() {
		t.Errorf("the dialog does not list the features: %q", tt.Texts())
	}
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "whats-new", tt)
	}
	// All of it can be reached by scrolling where it does not fit.
	last := whatsNew()[len(whatsNew())-1].title
	tt.Resize(1280, 460)
	tt.Frame()
	if testControlFullyVisible(tt, last) {
		t.Errorf("%q shows without scrolling: the window is too tall for this test", last)
	}
	tt.Scroll(ui.Point{X: 640, Y: 230}, 0, 2000)
	tt.Frame()
	tt.Frame()
	if !testControlFullyVisible(tt, last) {
		t.Errorf("%q cannot be scrolled to", last)
	}
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "whats-new-scrolled", tt)
	}
	tt.Resize(1280, 800)
	tt.Frame()
	if _, ok := tt.Find("Try Absorb staged changes"); ok {
		t.Error("offers to try what needs a repository, with none open")
	}
	tt.Key(0, ui.KeyEscape)
	if a.whatsNewOpen {
		t.Error("Escape leaves the dialog open")
	}
	// A later feature is told of alone.
	a.settings.NewsSeen = slices.DeleteFunc(slices.Clone(a.settings.NewsSeen), func(id string) bool { return id == "issues" })
	redraw()
	tt.Frame()
	if !tt.HasText("A page for issues") || tt.HasText(first.title) {
		t.Errorf("a new feature is not told of alone: %q", tt.Texts())
	}
	a.whatsNewDone()
	a.resetSettingsToDefaults()
	if a.whatsNewUnseen() {
		t.Error("resetting the settings brings the news back")
	}
}

func TestANewUserIsNotToldWhatIsNew(t *testing.T) {
	a, tt := newsPicker(t, false)
	if tt.HasText(whatsNew()[0].title) {
		t.Error("news for a first run")
	}
	a.skipNewsForNewUser()
	a.recentRepositories = []recentRepository{{Path: "/work/project", LastOpened: timeNow()}}
	if a.whatsNewUnseen() {
		t.Error("news after the first repository is opened")
	}
}
