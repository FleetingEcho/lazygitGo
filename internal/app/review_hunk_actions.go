package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// The Changes page's diff offers its changes one at a time, as a review does:
// pointing at a change shows what to do with it. Keep stages it, so it stops
// being a change and the lines around it fold away; Revert discards it after
// asking. On the staged side one button takes it back out of the index. They
// act through the same hunk actions as the toolbar's, so the same limits hold:
// no whole-file view, no conflicts, nothing while the diff loads.

// reviewHunkActionsAvailable says the viewer of state shows Keep and Revert.
func (a *app) reviewHunkActionsAvailable(state *editor.DiffState) bool {
	if state == nil || a.workspaceTab != sectionChanges ||
		!a.canMutateGitWorkspace() || a.actionBusy || a.session == nil {
		return false
	}
	if state != a.diffState {
		// The editor's own viewer, once it has been made again from the file:
		// its changes are the unstaged ones.
		_, editing := a.diffEditing()
		return editing && state == a.diffEdit.diff && a.diffKind != "Staged"
	}
	return a.currentHunkActionStatus().reason == ""
}

// reviewHunkActions builds the buttons of one change, as the viewer asks for
// them when the pointer is over it.
func (a *app) reviewHunkActions(bar ui.Element, act *editor.DiffHunkActions) {
	index := act.Index
	bar.Style(s.Direction(s.Horizontal), s.Gap(4), s.Align(s.Center))
	// Which change this is, on the change itself: the toolbar's count says
	// which one the caret is in, and this one is under the pointer.
	if state := a.reviewState(); state != nil {
		if count := len(state.Hunks()); count > 1 {
			// A solid accent pill: the bar lies over the code, where bare text
			// is lost in it in some themes, and it must not pass for a button.
			ui.Row().Style(s.Height(22), s.Padding(0, 8), s.Align(s.Center), s.NoShrink(true), themed(func(t *ui.Theme) s.Attr {
				return s.Of(s.Background(onColor(t)), s.Radius(chromeRadius(11)))
			})).Children(func() {
				ui.Text(trf("Hunk %d/%d", index+1, count)).Style(s.TextColor(s.Palette.AccentText), s.FontSize(11), s.SingleLine(true))
			})
		}
	}
	button := func(label, tip string, run func()) {
		ui.Button(tr(label)).Label(tr(tip)).Tooltip(tr(tip)).
			Style(s.Padding(0, 8), s.Height(22), s.MinHeight(22), s.FontSize(11)).
			OnClick(handler(func() {
				// The hunk actions work on the change the caret is in.
				if state := a.reviewState(); state != nil {
					state.GoToHunk(index)
				}
				run()
			}))
	}
	if a.diffKind == "Staged" {
		button("Unstage", "Take this change out of the index; it stays in the file", a.beginCurrentHunkAction)
		return
	}
	keep, revert := hunkButtonLabels(a.settings.HunkButtonWording)
	button(revert, "Discard this change from the file", a.revertChange)
	button(keep, "Stage this change and move on to the next", a.keepChange)
}

// reviewState is the viewer whose changes Keep and Revert act on: the editor's
// while a file is being edited, otherwise the diff.
func (a *app) reviewState() *editor.DiffState {
	if _, editing := a.diffEditing(); editing && a.diffEdit.diff != nil {
		return a.diffEdit.diff
	}
	return a.diffState
}

const (
	hunkWordingReview = "review"
	hunkWordingGit    = "git"
)

// normalizeHunkButtonWording keeps "review" and turns everything else into the
// default, the Git words, which is stored as nothing.
func normalizeHunkButtonWording(wording string) string {
	if wording == hunkWordingReview {
		return hunkWordingReview
	}
	return ""
}

// hunkButtonLabels are the words on a change's two buttons: Git's Stage and
// Discard, or the review's Keep and Revert.
func hunkButtonLabels(wording string) (keep, revert string) {
	if normalizeHunkButtonWording(wording) == hunkWordingReview {
		return "Keep", "Revert"
	}
	return "Stage", "Discard"
}

func hunkWordingChoice(wording string) int {
	if normalizeHunkButtonWording(wording) == hunkWordingReview {
		return 1
	}
	return 0
}

func hunkWordingForChoice(choice int) string {
	if choice == 1 {
		return hunkWordingReview
	}
	return ""
}
