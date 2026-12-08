//go:build uiport

// Tests of commits_test.go that wait for views not ported yet.

package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// Browsing the checked-out branch offers the same History actions on its
// commits; the earlier branch-only menu hid almost all of them for no reason.
func TestCurrentBranchCommitRowMenuOffersHistoryActions(t *testing.T) {
	h, _ := branchCommitHarness(t, false)
	h.rightClick(t, "Second commit")
	h.requireMenuLabels(t, safeCommitMenuItems...)
	h.requireMenuLabels(t, historyOnlyCommitMenuItems...)
}

// Reading another branch never checks it out, so history-rewriting actions do
// not appear there. The actions that work on the chosen commit itself remain.
func TestOtherBranchCommitRowMenuOffersSafeCommitActions(t *testing.T) {
	h, _ := branchCommitHarness(t, true)
	h.rightClick(t, "Initial commit")
	h.requireMenuLabels(t, safeCommitMenuItems...)
	for _, label := range historyOnlyCommitMenuItems {
		if h.menuOffers(label) {
			t.Errorf("a non-current branch offers current-branch history edit %q", label)
		}
	}
}

// Every direct Branches menu action asks first, then invokes the repository
// with the clicked commit. Current-branch edits use Second commit; safe
// actions on another branch use Initial commit without checking that branch out.
func TestBranchCommitRowMenuActionsAskAndUseTheClickedCommit(t *testing.T) {
	tests := []struct {
		other    bool
		menu     string
		confirm  string
		wantCall string
	}{
		{menu: "Amend with staged changes", confirm: "Amend commit", wantCall: "amend-to:c2c2c2c2"},
		{menu: "Create fixup commit from staged changes", confirm: "Create fixup", wantCall: "fixup-for:c2c2c2c2"},
		{menu: "Apply fixups from this commit through HEAD", confirm: "Apply fixups", wantCall: "apply-fixups:c2c2c2c2"},
		{menu: "Squash into older commit", confirm: "Squash commit", wantCall: "combine:0:c2c2c2c2"},
		{menu: "Fixup into older commit", confirm: "Fixup commit", wantCall: "combine:1:c2c2c2c2"},
		{menu: "Move commit toward HEAD", confirm: "Move commit", wantCall: "move:-1:c2c2c2c2"},
		{menu: "Move commit toward older history", confirm: "Move commit", wantCall: "move:1:c2c2c2c2"},
		{menu: "Drop commit", confirm: "Drop commit", wantCall: "drop:c2c2c2c2"},
		{menu: "Soft reset to this commit", confirm: "Soft reset", wantCall: "reset-soft:c2c2c2c2"},
		{menu: "Mixed reset to this commit", confirm: "Mixed reset", wantCall: "reset-mixed:c2c2c2c2"},
		{menu: "Hard reset to this commit", confirm: "Hard reset", wantCall: "reset-hard:c2c2c2c2"},
		{other: true, menu: "Checkout to this commit (detached)", confirm: "Checkout commit", wantCall: "checkout-commit:c1c1c1c1"},
		{other: true, menu: "Cherry-pick onto current branch", confirm: "Cherry-pick", wantCall: "cherry-pick:c1c1c1c1"},
		{other: true, menu: "Revert commit", confirm: "Revert", wantCall: "revert:c1c1c1c1"},
	}
	for _, test := range tests {
		t.Run(test.menu, func(t *testing.T) {
			h, calls := branchCommitHarness(t, test.other)
			subject := "Second commit"
			if test.other {
				subject = "Initial commit"
			}
			if test.confirm == "Checkout commit" {
				// A dirty tree stops a checkout at its own warning; that is
				// covered separately, so this case starts from a clean one.
				h.app.snapshot.Files = nil
			}
			h.rightClick(t, subject)
			h.chooseMenuItem(t, test.menu)
			if h.app.confirm == nil {
				t.Fatal("the action asked for no confirmation")
			}
			if calls.has(test.wantCall) {
				t.Fatal("the action ran before confirmation")
			}
			if err := h.tester.Click(test.confirm); err != nil {
				t.Fatal(err)
			}
			h.waitFor(t, "the confirmed repository action", func() bool {
				return calls.has(test.wantCall)
			})
		})
	}
}

func TestCurrentBranchCommitRowMenuRewordsTheSelectedCommit(t *testing.T) {
	h, calls := branchCommitHarness(t, false)
	h.rightClick(t, "Second commit")
	h.chooseMenuItem(t, "Reword commit")
	h.waitFor(t, "the full commit message", func() bool {
		return !h.app.commitRewordLoading && h.app.commitRewordBody == "Existing body"
	})
	if h.app.commitRewordCommit.Hash != "c2c2c2c2" {
		t.Fatalf("the reword targets %s, want the clicked commit", h.app.commitRewordCommit.Hash)
	}
	h.app.commitRewordSummary = "Second commit, clarified"
	h.app.commitRewordBody = "A longer explanation"
	h.tester.Frame()
	if err := h.tester.Click("Reword commit"); err != nil {
		t.Fatal(err)
	}
	h.tester.Frame()
	if h.app.confirm != nil {
		t.Fatal("rewording asked for a second confirmation after the form")
	}
	want := "reword:c2c2c2c2:Second commit, clarified:A longer explanation"
	h.waitFor(t, "the commit to be reworded", func() bool { return calls.has(want) })
}

func TestOtherBranchCommitRowMenuCopiesTheSelectedHash(t *testing.T) {
	h, _ := branchCommitHarness(t, true)
	h.rightClick(t, "Initial commit")
	h.chooseMenuItem(t, "Copy commit hash")
	if got := h.tester.Clipboard(); got != "c1c1c1c1" {
		t.Fatalf("the clipboard holds %q, want the clicked commit hash", got)
	}
	if !containsText(h.texts(), "Copied commit hash") {
		t.Fatalf("copying gave no notification: %q", h.texts())
	}
}

func TestOtherBranchCommitRowMenuCreatesATagAtTheSelectedCommit(t *testing.T) {
	h, calls := branchCommitHarness(t, true)
	h.rightClick(t, "Initial commit")
	h.chooseMenuItem(t, "Create a tag here")
	if !h.app.showCommitTagForm || h.app.commitTagCommit.Hash != "c1c1c1c1" {
		t.Fatalf("the tag form targets %q, want c1c1c1c1", h.app.commitTagCommit.Hash)
	}
	h.app.commitTagName = "v9.0.0"
	h.tester.Frame()
	if err := h.tester.Click("Create tag"); err != nil {
		t.Fatal(err)
	}
	h.tester.Frame()
	if h.app.confirm != nil {
		t.Fatal("tag creation asked for a second confirmation after its form")
	}
	h.waitFor(t, "the tag to be created", func() bool {
		return calls.has("tag:v9.0.0:c1c1c1c1")
	})
}

func TestOtherBranchCommitRowMenuCreatesABranchAtTheSelectedCommit(t *testing.T) {
	h, calls := branchCommitHarness(t, true)
	h.rightClick(t, "Initial commit")
	h.chooseMenuItem(t, "Create a branch here")
	if !h.app.showCommitBranchForm || h.app.commitBranchCommit.Hash != "c1c1c1c1" {
		t.Fatalf("the branch form targets %q, want c1c1c1c1", h.app.commitBranchCommit.Hash)
	}
	h.app.commitBranchName = "from-here"
	h.tester.Frame()
	if err := h.tester.Click("Create and checkout"); err != nil {
		t.Fatal(err)
	}
	h.tester.Frame()
	if h.app.confirm == nil || calls.has("branch:from-here:c1c1c1c1") {
		t.Fatal("branch creation did not wait for confirmation")
	}
	if err := h.tester.Click("Create branch"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "the branch to be created", func() bool {
		return calls.has("branch:from-here:c1c1c1c1")
	})
	h.waitFor(t, "the branch to be checked out", func() bool {
		return calls.has("checkout:from-here")
	})
}

// The detail icons obey the same non-current-branch restriction as the menu:
// in particular, browsing another branch cannot reset the checked-out branch.
func TestOtherBranchCommitDetailOmitsHistoryEditIcons(t *testing.T) {
	h, _ := branchCommitHarness(t, true)
	h.tester.Frame()
	for _, label := range []string{
		"Reword this commit", "Soft reset to this commit",
		"Mixed reset to this commit", "Hard reset to this commit",
	} {
		if containsText(h.texts(), label) {
			t.Errorf("the other branch's detail pane offers %q", label)
		}
	}
	for _, label := range []string{
		"Copy commit hash", "Checkout this commit", "Create a tag here",
		"Create a branch here", "Cherry-pick this commit",
	} {
		if !containsText(h.texts(), label) {
			t.Errorf("the other branch's detail pane misses %q", label)
		}
	}
}

// Creating a tag from a commit's menu names that commit, not HEAD.
func TestCommitRowMenuRewordsTheSelectedCommit(t *testing.T) {
	h, calls := historyHarness(t)
	h.rightClick(t, "Second commit")
	h.chooseMenuItem(t, "Reword commit")
	h.waitFor(t, "the full commit message", func() bool {
		return !h.app.commitRewordLoading && h.app.commitRewordBody == "Existing body"
	})
	if h.app.commitRewordCommit.Hash != "c2c2c2c2" || h.app.commitRewordSummary != "Second commit" {
		t.Fatalf("the reword form targets the wrong commit: %#v", h.app.commitRewordCommit)
	}

	h.app.commitRewordSummary = "Second commit, clarified"
	h.app.commitRewordBody = "A longer explanation"
	h.tester.Frame()
	if err := h.tester.Click("Reword commit"); err != nil {
		t.Fatal(err)
	}
	h.tester.Frame()
	// The form is the confirmation: its button runs the reword at once.
	if h.app.confirm != nil {
		t.Fatal("rewording asked a second confirmation after the form")
	}
	h.waitFor(t, "the commit to be reworded", func() bool {
		return calls.has("reword:c2c2c2c2:Second commit, clarified:A longer explanation")
	})
	h.waitFor(t, "the reword form to close", func() bool { return !h.app.showCommitRewordForm })
}

func TestCommitRowMenuCreatesATagAtTheCommit(t *testing.T) {
	h, calls := historyHarness(t)
	h.rightClick(t, "Second commit")
	h.chooseMenuItem(t, "Create a tag here")
	h.tester.Frame()
	if !h.app.showCommitTagForm {
		t.Fatal("the tag action opened no form")
	}
	if h.app.commitTagCommit.Hash != "c2c2c2c2" {
		t.Fatalf("the form is for %s, want the chosen commit", h.app.commitTagCommit.Hash)
	}

	h.app.commitTagName = "v9.0.0"
	h.tester.Frame()
	if err := h.tester.Click("Create tag"); err != nil {
		t.Fatal(err)
	}
	h.tester.Frame()
	if h.app.confirm != nil {
		t.Fatal("creating a tag asked for a second confirmation after its form")
	}
	h.waitFor(t, "the tag to be created", func() bool {
		return calls.has("tag:v9.0.0:c2c2c2c2")
	})
}

// Creating a branch from a commit starts it there and checks it out.
func TestCommitRowMenuCreatesABranchAtTheCommit(t *testing.T) {
	h, calls := historyHarness(t)
	h.rightClick(t, "Initial commit")
	h.chooseMenuItem(t, "Create a branch here")
	h.tester.Frame()
	if !h.app.showCommitBranchForm {
		t.Fatal("the branch action opened no form")
	}
	if h.app.commitBranchCommit.Hash != "c1c1c1c1" {
		t.Fatalf("the form is for %s, want the chosen commit", h.app.commitBranchCommit.Hash)
	}

	h.app.commitBranchName = "from-here"
	h.tester.Frame()
	if err := h.tester.Click("Create and checkout"); err != nil {
		t.Fatal(err)
	}
	h.tester.Frame()
	if h.app.confirm == nil {
		t.Fatal("creating a branch asked no confirmation")
	}
	if err := h.tester.Click("Create branch"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "the branch to be created", func() bool {
		return calls.has("branch:from-here:c1c1c1c1")
	})
	h.waitFor(t, "the branch to be checked out", func() bool {
		return calls.has("checkout:from-here")
	})
}

// The expand icon opens the active diff over the whole window, and Escape
// closes it.
func TestDiffExpandsToTheWholeWindow(t *testing.T) {
	h := menuTestApp(t)
	h.waitFor(t, "the diff", func() bool { return h.app.diffState != nil })
	h.app.openDiffFullscreen()
	h.tester.Frame()
	if !h.app.diffFullscreen {
		t.Fatal("the expand icon did not open the full-window diff")
	}
	if !containsText(h.texts(), "Restore diff view") {
		t.Fatalf("the full-window diff has no close control: %q", h.texts())
	}

	h.press(t, ui.KeyEscape)
	if h.app.diffFullscreen {
		t.Fatal("Escape left the full-window diff open")
	}
}

// A list holds its choice by the file's path, so switching commits leaves it
// with no choice when the new commit lacks that path. The pane chooses its
// first file again rather than showing the files with none open and no diff.
func TestTheCommitPaneChoosesAFileAgainWhenItsChoiceIsGone(t *testing.T) {
	h, _ := historyHarness(t)
	h.waitFor(t, "the commit files", func() bool { return len(h.app.commitFiles) > 0 })
	h.waitFor(t, "the first file's diff", func() bool {
		return h.app.commitDiffState != nil && !h.app.commitDiffLoading
	})
	// What the list does to a choice its rows no longer hold.
	h.app.selectedCommitFile = -1
	h.app.commitDiffState = nil
	h.app.commitDiffHash = ""
	h.app.commitDiffPath = ""
	h.tester.Frame()

	if h.app.selectedCommitFile != 0 {
		t.Fatalf("the pane left file %d chosen, want the first", h.app.selectedCommitFile)
	}
	h.waitFor(t, "the first file's diff again", func() bool {
		return h.app.commitDiffState != nil && !h.app.commitDiffLoading
	})
}

// A checkout with changes in the working tree stops at its own warning, which
// offers the way to those changes and never reaches the repository.
func TestCheckoutCommitWithUncommittedChangesWarnsFirst(t *testing.T) {
	h, calls := branchCommitHarness(t, true)
	if len(h.app.snapshot.Files) == 0 {
		t.Fatal("the fixture must have changed files")
	}
	h.rightClick(t, "Initial commit")
	h.chooseMenuItem(t, "Checkout to this commit (detached)")
	if h.app.confirm == nil || h.app.confirm.title != "Uncommitted Changes" {
		t.Fatalf("confirmation = %#v, want the uncommitted-changes warning", h.app.confirm)
	}
	h.app.acceptConfirm()
	h.tester.Frame()
	if h.app.workspaceTab != sectionChanges {
		t.Fatalf("Show changes opened tab %v, want Changes", h.app.workspaceTab)
	}
	if calls.has("checkout-commit:c1c1c1c1") {
		t.Fatal("the checkout ran despite uncommitted changes")
	}
}

// Window-relative overlays leave the title bar and its divider alone on macOS,
// where AppKit draws the traffic lights above them. Other platforms keep the
// overlays at the window's top edge, as before.
func TestShellOverlaysRespectNativeWindowControls(t *testing.T) {
	was := systemWindowControls
	defer func() { systemWindowControls = was }()

	for _, test := range []struct {
		name   string
		native bool
	}{
		{name: "macOS", native: true},
		{name: "Linux and Windows", native: false},
	} {
		t.Run(test.name, func(t *testing.T) {
			systemWindowControls = test.native
			s, tt, _ := newShellTester(t, repository.Snapshot{Root: nativePath("/work/project")})
			tab := readyShellTab(s, nativePath("/work/project"))
			s.activate(s.indexOf(tab))
			a := tab.app
			tt.SetTitleBar(ui.TitleBar{Height: 52, Left: 72})
			const chromeBottom = float32(53)

			assertClear := func(label string) {
				t.Helper()
				control, found := tt.Find(label)
				if !found {
					t.Fatalf("the overlay has no %q control", label)
				}
				if test.native && control.Y < chromeBottom {
					t.Errorf("%q starts at y=%v, inside the native title bar ending at %v", label, control.Y, chromeBottom)
				}
				if !test.native && control.Y >= chromeBottom {
					t.Errorf("%q starts at y=%v, retaining the macOS-only top inset", label, control.Y)
				}
			}

			a.fileHistoryOpen = true
			a.fileHistoryPath = "one.txt"
			redraw()
			tt.Frame()
			assertClear("Close file history")

			a.closeFileHistory()
			a.diffFullscreen = true
			redraw()
			tt.Frame()
			// The maximized diff leads with the repository toolbar; its
			// first control must clear the same native title bar.
			assertClear("Settings")
		})
	}
}
