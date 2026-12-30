package app

import (
	"errors"
	"strings"
	"testing"
)

func TestGitHubFeedbackOpensTheProjectsPages(t *testing.T) {
	for choice, page := range map[string]string{
		"Open an issue or proposal": "/issues/new/choose",
		"Start a discussion":        "/discussions/new/choose",
	} {
		t.Run(choice, func(t *testing.T) {
			h := menuTestApp(t)
			pages := reportPages(t, nil)
			if h.tester.HasText(choice) {
				t.Fatal("the choices show before the button is pressed")
			}
			h.clickAndSettle(t, "GitHub feedback")
			hostedShot(t, "github-feedback", h.tester)
			h.clickAndSettle(t, choice)
			if len(*pages) != 1 || (*pages)[0] != projectRepositoryURL+page {
				t.Errorf("opened %q, want %s", *pages, page)
			}
			if h.tester.HasText(choice) {
				t.Error("the choices stay after one is taken")
			}
		})
	}
}

func TestGitHubFeedbackCanBeHidden(t *testing.T) {
	h := menuTestApp(t)
	h.app.settings.HiddenStatusActions = setToolbarActionVisible(nil, statusToolbarActions, "github-feedback", false)
	h.app.settingsChanged()
	h.refresh()
	if _, shown := h.tester.Find("GitHub feedback"); shown {
		t.Error("the button shows though it is hidden")
	}
}

func TestGitHubFeedbackWithoutABrowserTellsTheAddress(t *testing.T) {
	h := menuTestApp(t)
	reportPages(t, errors.New("no browser"))
	h.app.openProjectPage("/issues/new/choose")
	h.refresh()
	if !strings.Contains(strings.Join(h.texts(), " "), projectRepositoryURL+"/issues/new/choose") {
		t.Errorf("the address is not told: %q", h.texts())
	}
}
