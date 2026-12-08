package app

import (
	"context"
	"errors"
	"os"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func (a *app) toggleOverviewCommit(row overviewCommit) {
	o := a.overview
	if previous := o.detail; previous != nil {
		if previous.cancel != nil {
			previous.cancel()
		}
		o.detail = nil
		if previous.row.Repo == row.Repo && previous.row.Commit.Hash == row.Commit.Hash {
			return
		}
	}
	detail := &overviewCommitDetail{row: row}
	o.detail = detail
	if o.ctx == nil || a.opener == nil {
		return
	}
	ctx, cancel := context.WithTimeout(o.ctx, 15*time.Second)
	detail.cancel, detail.loading = cancel, true
	opener := a.opener
	go func() {
		defer a.recoverBackground()
		defer cancel()
		body, files, err := readOverviewCommitDetail(ctx, opener, row)
		a.update(func() {
			if a.overview != o || o.detail != detail {
				return
			}
			detail.loading, detail.cancel = false, nil
			detail.body, detail.files = body, files
			detail.folders, detail.foldersOthers = overviewFolderSummary(files)
			if err != nil {
				detail.err = safeError(err)
			}
		})
	}()
}

type overviewCommitDetailSession interface {
	CommitMessage(context.Context, repository.Commit) (repository.CommitMessage, error)
	CommitFilesWithoutStats(context.Context, repository.Commit) ([]repository.CommitFile, error)
}

func readOverviewCommitDetail(ctx context.Context, opener repositoryOpener, row overviewCommit) (string, []repository.CommitFile, error) {
	session, err := opener.Open(ctx, row.Repo)
	if err != nil {
		return "", nil, err
	}
	defer closeRepositorySession(session)
	reader, ok := session.(overviewCommitDetailSession)
	if !ok {
		return "", nil, nil
	}
	message, messageErr := reader.CommitMessage(ctx, row.Commit)
	files, err := reader.CommitFilesWithoutStats(ctx, row.Commit)
	if err == nil {
		err = messageErr
	}
	return message.Description, files, err
}

func (a *app) overviewCommitPreview(o *overviewState, detail *overviewCommitDetail, made time.Time) {
	// uiport: stub. Original: git show 6290ff7:internal/app/overview_details.go
}

func overviewPreviewFiles(detail *overviewCommitDetail) {
	// uiport: stub. Original: git show 6290ff7:internal/app/overview_details.go
}

func (a *app) openOverviewCommitInHistory(commit repository.Commit) {
	a.closeCommitFilter()
	if a.fileHistoryOpen {
		a.closeFileHistory()
	}
	a.closeDiffFullscreen()
	a.cancelCommitSelection()
	query := &a.historyFilter
	query.reset()
	query.applied = repository.CommitFilter{Query: commit.Hash}
	query.draft = query.applied
	query.limit = repository.SnapshotCommitLimit
	query.matches = []repository.Commit{commit}
	a.setWorkspaceTab(sectionHistory)
	a.commitList.Choose(0)
	a.commitList.ScrollTo(0, s.Start)
}

type overviewPatchSession interface {
	CommitPatch(context.Context, repository.Commit) (string, error)
}

// downloadOverviewPatch asks where to save first, so cancelling costs nothing,
// then has Git format the commit and writes it. Both steps run off the UI
// goroutine: a huge commit can take a while and must not freeze the page.
func (a *app) downloadOverviewPatch(row overviewCommit) {
	opener := a.opener
	if opener == nil {
		return
	}
	name := sanitizeOverviewFileName(row.Commit.ShortHash + "-" + row.Commit.Subject)
	opts := mygo.SaveDialogOptions{
		Parent:      a.window,
		Title:       tr("Save patch"),
		DefaultPath: name + ".patch",
		ButtonLabel: tr("Save"),
		Filters:     []mygo.FileFilter{{Name: tr("Patch files"), Extensions: []string{"patch", "diff"}}},
	}
	go func() {
		defer a.recoverBackground()
		target, err := chooseSavePath(opts)
		if err != nil {
			a.update(func() { a.notify("error", "Could not save the patch", safeError(err)) })
			return
		}
		if target == "" {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		session, err := opener.Open(ctx, row.Repo)
		var patch string
		if err == nil {
			defer closeRepositorySession(session)
			reader, ok := session.(overviewPatchSession)
			if !ok {
				err = errors.New("this repository cannot export patches")
			} else {
				patch, err = reader.CommitPatch(ctx, row.Commit)
			}
		}
		if err == nil {
			err = os.WriteFile(target, []byte(patch), 0o644)
		}
		a.update(func() {
			if err != nil {
				a.notify("error", "Could not save the patch", safeError(err))
				return
			}
			a.notifySaved("Saved the patch", target)
		})
	}()
}

// sanitizeOverviewFileName keeps a commit subject usable as a file name.
func sanitizeOverviewFileName(name string) string {
	name = strings.Map(func(r rune) rune {
		switch {
		case r == '/' || r == '\\' || r == ':' || r == '*' || r == '?' || r == '"' || r == '<' || r == '>' || r == '|' || r < 32:
			return '-'
		case r == ' ':
			return '-'
		}
		return r
	}, name)
	if runes := []rune(name); len(runes) > 60 {
		name = string(runes[:60])
	}
	return strings.Trim(name, "-.")
}

// exportOverview saves the commits loaded for the current search or filter.
// Only loaded rows are written: the export never reads more history.
func (a *app) exportOverview(o *overviewState) {
	rows := append([]overviewCommit(nil), o.visibleCommits()...)
	if len(rows) == 0 {
		return
	}
	names := make(map[string]string, len(o.followed()))
	for _, repo := range o.followed() {
		names[repo.Path] = repo.displayName()
	}
	opts := mygo.SaveDialogOptions{
		Parent:      a.window,
		Title:       tr("Export commits"),
		DefaultPath: "overview.md",
		ButtonLabel: tr("Save"),
		Filters: []mygo.FileFilter{
			{Name: "Markdown", Extensions: []string{"md"}},
			{Name: "CSV", Extensions: []string{"csv"}},
		},
	}
	go func() {
		defer a.recoverBackground()
		target, err := chooseSavePath(opts)
		if err == nil && target != "" {
			err = os.WriteFile(target, overviewExport(target, rows, names), 0o644)
		}
		a.update(func() {
			switch {
			case err != nil:
				a.notify("error", "Could not export the commits", safeError(err))
			case target != "":
				a.notifySaved(trf("Exported %d commits", len(rows)), target)
			}
		})
	}()
}
