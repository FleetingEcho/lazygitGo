package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

type guidedStageExplanation struct {
	title, short, full string
}

func guidedConflictStageExplanation(tab int) guidedStageExplanation {
	switch tab {
	case 0:
		return guidedStageExplanation{
			title: "Base: common ancestor",
			short: "Read-only original code from Git stage 1.",
			full:  "Compare the common ancestor with both sides before choosing a resolution.",
		}
	case 1:
		return guidedStageExplanation{
			title: "Current: your branch",
			short: "Read-only current-branch content from Git stage 2.",
			full:  "Read what your branch changed relative to the common ancestor.",
		}
	case 2:
		return guidedStageExplanation{
			title: "Incoming: other branch",
			short: "Read-only incoming content from Git stage 3.",
			full:  "Read what the incoming branch changed relative to the common ancestor.",
		}
	default:
		return guidedStageExplanation{
			title: "Result: editable resolution",
			short: "Choose a side or edit the working-tree resolution.",
			full:  "Review the Result, then use Mark resolved to stage the file exactly as it is.",
		}
	}
}

// guidedConflictStageGuide is scoped to the section the reader actually sees.
// Its own measured pane, not the window, selects page-length or concise help.
func (a *app) guidedConflictStageGuide() {
	c := ui.Current()
	theme := c.Theme()
	// TODO(mygo 1.0): .Background(s.Palette.Accent.Alpha(0.06)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(s.Palette.Accent.Alpha(0.22)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	card := ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.MaxWidth(s.Percent(100)), s.Gap(4), s.Padding(7, 9), s.Background(s.Palette.
		Accent.Alpha(0.06)), s.BorderWidth(1), s.BorderColor(s.Palette.
		Accent.Alpha(0.22)), s.Radius(theme.Radius)).
		Label(tr("Conflict guidance"))
	// Zero is the first, uncommitted measurement. Concise is the safe initial
	// layout; measuredPaneWidth schedules the settled frame immediately.
	paneWidth := a.measuredPaneWidth(card)
	compact := paneWidth <= 0 || paneWidth < 480
	explanation := guidedConflictStageExplanation(a.conflictStageTab)
	card.Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(7), s.Align(s.Center), s.Wrap(true)).Children(func() {
			ui.Icon(historyIcon).Style(s.FontSize(14), s.TextColor(s.Palette.Accent))
			ui.Text(tr(explanation.title)).Style(s.FontWeight(s.Bold), s.Grow(1), s.MinWidth(0))
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if a.conflictState != nil && len(a.conflictState.regions) > 0 {
				ui.Badge(trf("Hunk %d of %d", a.conflictState.selected+1, len(a.conflictState.regions)))
			}
		})
		body := explanation.full
		if compact {
			body = explanation.short
		}
		ui.Text(tr(body)).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1), s.MinWidth(0), s.MaxWidth(s.Percent(
			100)))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if !compact && a.conflictStageTab != 3 {
			ui.Text(tr("This stage is read-only; Result remains editable in its own view.")).
				Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-2), s.MinWidth(0), s.MaxWidth(s.Percent(100)))
		}
	})
}

// guidedOperationStep is a position in the resolution workflow, not saved
// progress. The current position is derived from the live operation, selected
// file and Result on every frame.
type guidedOperationStep int

const (
	guidedReadConflict guidedOperationStep = iota
	guidedChooseResult
	guidedMarkResolved
	guidedReviewStaged
	guidedContinue
)

func (a *app) guidedOperationSelection() (repository.File, bool) {
	if change, ok := a.selectedChange(); ok {
		return change.file, true
	}
	if a.conflictState != nil {
		return repository.File{Path: a.conflictState.path, HasMergeConflicts: true}, true
	}
	if a.conflictSides != nil {
		return a.conflictSides.file, true
	}
	return repository.File{}, false
}

func (a *app) guidedOperationCurrentStep() guidedOperationStep {
	if conflictedFileCount(a.snapshot.Files) > 0 {
		file, selected := a.guidedOperationSelection()
		if !selected || !file.HasMergeConflicts || a.conflictStageTab != 3 {
			return guidedReadConflict
		}
		if a.conflictState != nil && a.conflictState.path == file.Path && len(a.conflictState.regions) == 0 {
			return guidedMarkResolved
		}
		return guidedChooseResult
	}
	if hasStagedFiles(a.snapshot.Files) {
		return guidedReviewStaged
	}
	return guidedContinue
}

func guidedOperationStepStatus(step, current guidedOperationStep, continueAvailable bool) string {
	if step == current {
		return tr("Current")
	}
	if step < current {
		return tr("Earlier")
	}
	if step == guidedContinue && continueAvailable {
		return tr("Available")
	}
	return tr("Next")
}

// guidedOperationGuide teaches the existing workflow from real repository
// state. Earlier/Current/Next describe position without claiming that a step
// completed; in particular, an unmerged file never gets a false resolved tick.
func (a *app) guidedOperationGuide() {
	c := ui.Current()
	theme := c.Theme()
	if a.guidedOperationGuideHidden {
		// TODO(mygo 1.0): this handler changes a.guidedOperationGuideHidden, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		compactTextButton(navButton(tr("Show guide"))).Label(tr("Show guided conflict instructions")).OnClick(func() {
			a.guidedOperationGuideHidden = false
			// TODO(mygo 1.0): c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)
			c.Invalidate()
		})
		return
	}

	panel := ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(8), s.Padding(10), s.Background(s.Palette.
		Surface), s.BorderWidth(1), s.BorderColor(s.Palette.
		Border), s.Radius(theme.Radius)).
		Label(tr("Guided conflict resolution"))
	panel.Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
			ui.Icon(conflictIcon).Style(s.FontSize(15), s.TextColor(s.Palette.Accent))
			ui.Text(tr("Guided conflict resolution")).Style(s.FontWeight(s.Bold), s.Grow(1), s.MinWidth(0))
			compactTextButton(navButton(tr("Hide guide"))).Label(tr("Hide guided conflict instructions")).OnClick(func() {
				a.guidedOperationGuideHidden = true
				c.Invalidate()
			})
		})

		ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(6), s.Wrap(true)).Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if a.snapshot.OperationState != nil {
				if progress := operationProgress(*a.snapshot.OperationState); progress != "" {
					ui.Badge(progress)
				}
			}
			conflicts := conflictedFileCount(a.snapshot.Files)
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if conflicts > 0 {
				ui.Textf(tr("%d file%s with conflicts"), conflicts, plural(conflicts)).
					Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.Danger), s.FontSize(theme.FontSize-1))
			} else {
				ui.Text(tr("No conflicts left to resolve")).
					Style(s.TextColor(s.Palette.Success), s.FontSize(theme.FontSize-1))
			}
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if file, selected := a.guidedOperationSelection(); selected && file.Path != "" {
			ui.Textf(tr("File: %s"), file.Path).Style(s.MinWidth(0), s.MaxWidth(s.Percent(100)))
			if a.conflictState != nil && a.conflictState.path == file.Path && len(a.conflictState.regions) > 0 {
				ui.Textf(tr("Hunk %d of %d"), a.conflictState.selected+1, len(a.conflictState.regions)).
					Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
			}
		}

		current := a.guidedOperationCurrentStep()
		continueAvailable := conflictedFileCount(a.snapshot.Files) == 0 && a.operationCan(repository.OperationActionContinue)
		ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(4)).Label(tr("Conflict resolution checklist")).Children(func() {
			for step, label := range []string{"Read conflict", "Choose or edit Result", "Mark resolved", "Review staged", "Continue"} {
				step := guidedOperationStep(step)
				status := guidedOperationStepStatus(step, current, continueAvailable)
				statusColor := s.Palette.TextMuted
				if step == current {
					statusColor = s.Palette.Accent
				} else if step == guidedContinue && continueAvailable {
					statusColor = s.Palette.Success
				}
				ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center), s.Gap(7)).
					Label(tr(label) + ": " + status).Children(func() {
					ui.Text(tr(label)).Style(s.Grow(1), s.MinWidth(0))
					ui.Badge(status).Style(s.FontSize(theme.FontSize-2), s.TextColor(statusColor))
				})
			}
		})

		ui.Text(tr("Made a mistake here? Restore unresolved returns the saved unresolved file and Git stages.")).
			Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1), s.MinWidth(0), s.MaxWidth(s.Percent(100)))
		path := ""
		if file, selected := a.guidedOperationSelection(); selected {
			path = file.Path
		}
		record, available := a.latestFileRecovery(path, true)
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if !available {
			ui.Text(tr("No recovery is available for the selected file.")).
				Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1), s.MinWidth(0), s.MaxWidth(s.Percent(100)))
			if a.hasRestorableFileRecovery() {
				// TODO(mygo 1.0): this handler changes a.savedWorkPanel, a.showRecoveryModal, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				compactTextButton(navButton(tr("Show recovery and checkpoints"))).Label(tr("Show recovery and checkpoints")).OnClick(func() {
					a.savedWorkPanel = 0
					a.showRecoveryModal = true
				})
			}
			return
		}

		status, statusTip := fileRecoveryStatus(record)
		statusColor := s.Palette.Accent
		if record.Status == repository.FileRecoveryInterrupted {
			statusColor = s.Palette.Danger
		}
		ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(7), s.Align(s.Center), s.Wrap(true)).Children(func() {
			// TODO(mygo 1.0): .Background(statusColor.Alpha(0.14)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Badge(status).Style(s.Background(statusColor.Alpha(0.14)), s.TextColor(statusColor)).Tooltip(tr(statusTip))
			actionLabel := tr("Restore unresolved")
			if record.Status == repository.FileRecoveryInterrupted {
				actionLabel = tr("Retry")
			}
			button := compactTextButton(navButton(actionLabel)).Label(actionLabel).
				Tooltip(tr("Restore this saved state; newer changes to the same file stop the compare-and-swap")).
				Disabled(a.actionBusy)
			button.OnClick(func() {
				a.confirmRestoreFileRecovery(record)
			})
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if record.Status == repository.FileRecoveryInterrupted && record.Error != "" {
			ui.Text(record.Error).Style(s.TextColor(s.Palette.Danger), s.FontSize(theme.FontSize-2), s.MinWidth(0), s.MaxWidth(s.Percent(
				100)))
		}
	})
}
