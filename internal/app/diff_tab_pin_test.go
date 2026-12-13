package app

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// commitTabs is the diff tab strip of a commit's details, over three files.
func commitTabs(t *testing.T) (*app, *ui.Tester, func(int)) {
	t.Helper()
	a := newApp(nil)
	a.workspaceTab = sectionHistory
	a.commitFiles = []repository.CommitFile{{Path: "a.go"}, {Path: "b.go"}, {Path: "c.go"}}
	a.selectedCommitFile = 0
	tt := ui.NewTester(a.drawDiffTabStrip, 800, 200)
	t.Cleanup(tt.Close)
	tt.Frame()
	return a, tt, func(file int) {
		a.selectedCommitFile = file
		redraw()
		tt.Frame()
	}
}

func shownTabs(a *app) []string {
	var tabs []string
	for _, tab := range a.diffTabs.tabs {
		if tab.pinned {
			tabs = append(tabs, tab.label+" pinned")
		} else {
			tabs = append(tabs, tab.label)
		}
	}
	return tabs
}

// doubleClickTab makes both presses, as the first one chooses the tab.
func doubleClickTab(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click("Diff tab " + label); err != nil {
		t.Fatal(err)
	}
	doubleClickAt(t, tt, "Diff tab "+label)
	tt.Frame()
}

func TestDiffTabDoubleClickPinsAndUnpins(t *testing.T) {
	a, tt, choose := commitTabs(t)
	want := func(tabs ...string) {
		t.Helper()
		if got := shownTabs(a); !slices.Equal(got, tabs) {
			t.Fatalf("tabs are %q, want %q", got, tabs)
		}
	}

	doubleClickTab(t, tt, "a.go")
	want("a.go pinned")
	choose(1)
	want("a.go pinned", "b.go")

	// Unpinning a tab makes it the only temporary one, which the next file
	// replaces.
	doubleClickTab(t, tt, "a.go")
	want("a.go")
	if a.selectedCommitFile != 0 {
		t.Fatalf("file %d is shown", a.selectedCommitFile)
	}
	choose(2)
	want("c.go")

	doubleClickTab(t, tt, "c.go")
	choose(1)
	want("c.go pinned", "b.go")
}

// The menu can unpin a tab while the temporary tab's file is on screen.
func TestDiffTabUnpinnedFromMenuIsNotReplacedAtOnce(t *testing.T) {
	a, tt, choose := commitTabs(t)
	a.setDiffTabPinned("a.go", true)
	choose(1)
	a.setDiffTabPinned("a.go", false)
	tt.Frame()
	if got := shownTabs(a); !slices.Equal(got, []string{"a.go"}) || a.selectedCommitFile != 0 {
		t.Fatalf("tabs are %q, showing file %d", got, a.selectedCommitFile)
	}
}
