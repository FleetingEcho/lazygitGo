package app

import (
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
	// uiport: stub. Original: git show a64f6cf:internal/app/guided_conflict.go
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
	// uiport: stub. Original: git show a64f6cf:internal/app/guided_conflict.go
}
