package app

import (
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestHomeLayoutSwitchKeepsRecentRowsAndFilter(t *testing.T) {
	firstPath, secondPath := nativePath("/work/first"), nativePath("/work/second")
	firstLabel, secondLabel := "Open "+firstPath, "Open "+secondPath
	a, tt, _ := recentTester(t,
		recentRepository{Path: firstPath, Branch: "main"},
		recentRepository{Path: secondPath, Branch: "topic"},
	)
	path, pathOK := tt.Find("Folder path")
	first, firstOK := tt.Find(firstLabel)
	second, secondOK := tt.Find(secondLabel)
	if !pathOK || !firstOK || !secondOK || path.X >= first.X ||
		first.X != second.X || first.H != recentSplitRowHeight || first.Y+first.H+recentRowGap != second.Y {
		t.Fatalf("side-by-side layout must have an adjacent list with aligned rows: path=%+v first=%+v second=%+v", path, first, second)
	}

	if err := tt.Click("Search recent folders"); err != nil {
		t.Fatal(err)
	}
	tt.Type("second")
	tt.Frame()
	if err := tt.Click("Stacked layout"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	browse, browseOK := tt.Find("Browse folder")
	second, secondOK = tt.Find(secondLabel)
	if !a.pickerStacked || !browseOK || !secondOK || second.Y <= browse.Y+browse.H ||
		tt.HasText(firstPath) || second.H != recentRowHeight {
		t.Fatalf("stacked layout must put the filtered list beneath the launcher: browse=%+v second=%+v texts=%q", browse, second, tt.Texts())
	}
	if err := tt.Click("Side-by-side layout"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.pickerStacked || tt.HasText(firstPath) {
		t.Fatalf("switching back lost the layout or filter: stacked=%v filter=%q", a.pickerStacked, a.recentFilter)
	}

	tt.Resize(720, 800)
	tt.Frame()
	browse, browseOK = tt.Find("Browse folder")
	second, secondOK = tt.Find(secondLabel)
	if !browseOK || !secondOK || second.Y <= browse.Y+browse.H || a.pickerStacked {
		t.Fatalf("narrow window must stack without changing the layout preference: browse=%+v second=%+v", browse, second)
	}
	tt.Resize(1280, 800)
	tt.Frame()
	second, secondOK = tt.Find(secondLabel)
	if !secondOK || second.H != recentSplitRowHeight {
		t.Fatalf("widening must restore the preferred layout: second=%+v", second)
	}
}

func TestHomeRecentSelectionUsesThemeText(t *testing.T) {
	for _, dark := range []bool{false, true} {
		t.Run(fmt.Sprintf("dark=%t", dark), func(t *testing.T) {
			a, tt, _ := recentTester(t, recentRepository{Path: "/work/project", Name: "Sample project"})
			if !dark {
				a.settings.Theme = "System"
				a.changed()
			}
			tt.SetDark(dark)
			tt.Frame()
			if !rectHasColor(tt, "Sample project", themeForSettings(a.settings, dark).Text) {
				t.Fatal("selected project title is missing the theme's foreground color")
			}
		})
	}
}

// The list has room for three rows with fewer than that, takes no more of the
// page, and stays as it is while it is filtered.
func TestHomeRecentPanelKeepsItsHeightWithAnyResultCount(t *testing.T) {
	for _, stacked := range []bool{false, true} {
		t.Run(fmt.Sprintf("stacked=%t", stacked), func(t *testing.T) {
			a, tt, _ := recentTester(t,
				recentRepository{Path: "/work/first", EditorOnly: true},
				recentRepository{Path: "/work/second", EditorOnly: true},
			)
			a.pickerStacked = stacked
			a.changed()
			tt.Resize(1024, 940)
			tt.Frame()

			// The list's footer reports how many cards it shows.
			footer, ok := tt.Find("2 folders")
			title, titleOK := tt.Find("Recent repositories")
			if !ok || !titleOK {
				t.Fatalf("the list has no title or footer: %q", tt.Texts())
			}
			rowHeight, gap := recentSplitRowHeight, float32(20)
			if stacked {
				rowHeight, gap = recentRowHeight, 12
			}
			// From the middle of the title to that of the footer.
			want := recentSearchHeight/2 + gap + recentMinRowsHeight(rowHeight) + a.recentBoxChrome() - 1 - recentFooterHeight/2
			if got := footer.Y + footer.H/2 - title.Y - title.H/2; got < want-2 || got > want+2 {
				t.Fatalf("the list is not three rows tall: its footer is %v under its title, want %v", got, want)
			}

			for _, step := range []struct{ query, count string }{{"second", "1 folder"}, {"no matches", "0 folders"}} {
				query := step.query
				a.recentFilter = query
				a.changed()
				tt.Frame()
				filtered, ok := tt.Find(step.count)
				if !ok || filtered.Y != footer.Y {
					t.Fatalf("filtering by %q moved the list footer: before=%+v after=%+v", query, footer, filtered)
				}
			}
		})
	}
}

func TestHomeRecentScrollLeavesTableHeadersAndFooterInPlace(t *testing.T) {
	repositories := make([]recentRepository, 12)
	for i := range repositories {
		repositories[i] = recentRepository{Path: nativePath(fmt.Sprintf("/work/repository-%02d", i+1))}
	}
	firstLabel := "Open " + repositories[0].Path
	lastLabel := "Open " + repositories[len(repositories)-1].Path
	for _, stacked := range []bool{false, true} {
		t.Run(fmt.Sprintf("stacked=%t", stacked), func(t *testing.T) {
			a, tt, _ := recentTester(t, repositories...)
			a.pickerStacked = stacked
			a.changed()
			tt.Resize(1024, 940)
			tt.Frame()
			row, rowOK := tt.Find(firstLabel)
			header, headerOK := tt.Find("Folder")
			footer, footerOK := tt.Find("12 folders")
			if !rowOK || !headerOK || !footerOK || header.Y >= row.Y || row.Y >= footer.Y {
				t.Fatalf("missing table header, first row or footer: header=%+v row=%+v footer=%+v", header, row, footer)
			}
			tt.Scroll(ui.Point{X: row.X + row.W/2, Y: row.Y + row.H/2}, 0, 1000)
			tt.Advance(time.Second)
			tt.Frame()
			last, lastOK := tt.Find(lastLabel)
			headerAfter, _ := tt.Find("Folder")
			footerAfter, _ := tt.Find("12 folders")
			if !lastOK || last.Y < header.Y || last.Y >= footer.Y ||
				header.Y != headerAfter.Y || footer.Y != footerAfter.Y {
				t.Fatalf("scroll should reveal the last row inside the table: last=%+v header before/after=%+v/%+v footer before/after=%+v/%+v", last, header, headerAfter, footer, footerAfter)
			}
		})
	}
}

func TestHomeRecentArrowKeysRevealSelection(t *testing.T) {
	repositories := make([]recentRepository, 12)
	for i := range repositories {
		repositories[i].Path = nativePath(fmt.Sprintf("/work/repository-%02d", i+1))
	}
	firstLabel := "Open " + repositories[0].Path
	lastLabel := "Open " + repositories[len(repositories)-1].Path
	for _, stacked := range []bool{false, true} {
		t.Run(fmt.Sprintf("stacked=%t", stacked), func(t *testing.T) {
			a, tt, _ := recentTester(t, repositories...)
			a.pickerStacked = stacked
			a.changed()
			tt.Frame()
			if !tt.Focused("Folder path") {
				t.Fatal("the path field should still receive typing by default")
			}
			for range len(repositories) {
				tt.Key(0, ui.KeyDown)
				tt.Frame()
			}
			last, ok := tt.Find(lastLabel)
			footer, _ := tt.Find("12 folders")
			if a.selectedRecent != 11 || !ok || last.H == 0 || last.Y+last.H > footer.Y {
				t.Fatalf("Down did not reveal the last repository: selected=%d last=%+v footer=%+v", a.selectedRecent, last, footer)
			}
			for range len(repositories) {
				tt.Key(0, ui.KeyUp)
				tt.Frame()
			}
			first, ok := tt.Find(firstLabel)
			header, _ := tt.Find("Folder")
			if a.selectedRecent != 0 || !ok || first.H == 0 || first.Y < header.Y+header.H {
				t.Fatalf("Up did not reveal the first repository: selected=%d first=%+v header=%+v", a.selectedRecent, first, header)
			}
			tt.Key(0, ui.KeyDown)
			tt.Key(0, ui.KeyEnter)
			tt.Frame()
			if a.path != repositories[1].Path {
				t.Fatalf("Enter opened %q, want %q", a.path, repositories[1].Path)
			}
		})
	}
}

func TestHomeRecentArrowKeysUseFilteredEditorFolders(t *testing.T) {
	a, tt, _ := recentTester(t,
		recentRepository{Path: "/work/notes-repo"},
		recentRepository{Path: "/work/notes-1", EditorOnly: true},
		recentRepository{Path: "/work/other", EditorOnly: true},
		recentRepository{Path: "/work/notes-2", EditorOnly: true},
	)
	if err := tt.Click("Search recent folders"); err != nil {
		t.Fatal(err)
	}
	tt.Type("notes")
	tt.Frame()
	// The repository card matches too and is chosen first; two Downs pass
	// notes-1 and skip "other" on the way to notes-2.
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if a.selectedRecent != 3 || a.recentFilter != "notes" {
		t.Fatalf("Down should skip nonmatching rows: selected=%d filter=%q", a.selectedRecent, a.recentFilter)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.path != "/work/notes-2" {
		t.Fatalf("Enter from the filter opened %q, want /work/notes-2", a.path)
	}
}

func TestHomeLayoutsScreenshot(t *testing.T) {
	dir := os.Getenv("MYGO_SHOTS")
	if dir == "" {
		t.Skip("set MYGO_SHOTS to capture the home layouts")
	}
	repositories := make([]recentRepository, 12)
	for i, name := range []string{"core-platform", "lazygitApp", "lazygitgo", "lazygit",
		"design-system", "api-gateway", "desktop-client", "build-tools", "docs", "web-console", "server", "metrics"} {
		repositories[i] = recentRepository{Path: "/work/" + name, Branch: "main", LastOpened: timeNow() - int64(300*(i+1))}
	}
	repositories = append(repositories, recentRepository{Path: "/home", EditorOnly: true, LastOpened: timeNow() - 86400})
	cases := []struct {
		name    string
		stacked bool
		editor  bool
		empty   bool
	}{
		{name: "home-stacked", stacked: true},
		{name: "home-side-by-side"},
		{name: "home-editor", editor: true},
		{name: "home-empty", empty: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a, tt, _ := recentTester(t, repositories...)
			a.openWorkbenchTab = func() {}
			a.pickerStacked = tc.stacked
			if tc.editor {
				a.recentFilter = "/home"
			}
			if tc.empty {
				a.recentRepositories = nil
			}
			a.changed()
			tt.Resize(1024, 940)
			tt.SetDark(true)
			tt.Frame()
			saveScreenshot(t, dir, tc.name, tt)
		})
	}
}
