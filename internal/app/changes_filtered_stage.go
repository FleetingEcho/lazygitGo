package app

import (
	"context"
	"strings"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// shownSectionFiles are the files of the staged or the changes section that
// the list is showing, and whether a search or a filter leaves some out. The
// header actions and the "a" key act on these: Stage All with "file2" in the
// search box must not stage the files the box hides.
func (a *app) shownSectionFiles(staged bool) (files []repository.File, narrowed bool) {
	query := strings.TrimSpace(a.fileSearch)
	if query == "" && !a.changesFileFiltersActive() {
		return nil, false
	}
	return a.sectionFiles(staged), true
}

// sectionFiles are the files the staged or the changes section lists. A file
// staged in part is in both.
func (a *app) sectionFiles(staged bool) (files []repository.File) {
	query := strings.TrimSpace(a.fileSearch)
	for _, file := range a.visibleReviewFiles(a.snapshot.Files) {
		if file.HasMergeConflicts || file.JJConflict {
			continue
		}
		if !pathMatches(query, file.Path) && !pathMatches(query, file.PreviousPath) {
			continue
		}
		if staged {
			if !file.Staged {
				continue
			}
		} else if !file.Unstaged || (a.ignoreUntracked && !file.Tracked) {
			continue
		}
		files = append(files, file)
	}
	return files
}

// stageAllShown stages every change, or only the files the list shows while a
// search or a filter narrows it.
func (a *app) stageAllShown() {
	files, narrowed := a.shownSectionFiles(false)
	taken := files
	if !narrowed {
		taken = a.snapshot.Files
	}
	a.beforeStaging(taken, func() { a.stageShown(files, narrowed) })
}

func (a *app) stageShown(files []repository.File, narrowed bool) {
	if !narrowed {
		a.beginRepositoryAction("", func(ctx context.Context, s repository.Session) error {
			return requireChangesSession(s).StageAll(ctx)
		}, func() { a.notifyUndoable(tr("Staged all changes")) })
		return
	}
	if len(files) == 0 {
		return
	}
	count := len(files)
	a.beginRepositoryAction("", func(ctx context.Context, s repository.Session) error {
		return requireChangesSession(s).StageFiles(ctx, files)
	}, func() { a.notifyUndoable(trf("Staged %d matching file%s", count, pluralS(count))) })
}

// unstageAllShown is stageAllShown for the staged section.
func (a *app) unstageAllShown() {
	files, narrowed := a.shownSectionFiles(true)
	if !narrowed {
		a.beginRepositoryAction("", func(ctx context.Context, s repository.Session) error {
			return requireChangesSession(s).UnstageAll(ctx)
		}, func() { a.notifyUndoable(tr("Unstaged all changes")) })
		return
	}
	if len(files) == 0 {
		return
	}
	count := len(files)
	a.beginRepositoryAction("", func(ctx context.Context, s repository.Session) error {
		return requireChangesSession(s).UnstageFiles(ctx, files)
	}, func() { a.notifyUndoable(trf("Unstaged %d matching file%s", count, pluralS(count))) })
}

// toggleStageAllShown is the "a" key: it unstages what is staged, and stages
// everything when nothing is. With a search or a filter it looks only at the
// files the list shows, so pressing it never reaches the ones that are hidden.
func (a *app) toggleStageAllShown() {
	if shown, narrowed := a.shownSectionFiles(true); narrowed {
		if len(shown) > 0 {
			a.unstageAllShown()
			return
		}
		a.stageAllShown()
		return
	}
	if hasStagedFiles(a.snapshot.Files) {
		a.unstageAllShown()
		return
	}
	a.stageAllShown()
}
