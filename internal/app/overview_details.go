package app

import (
	"context"
	"errors"
	"os"
	"path"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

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
	c := ui.Current()
	theme := c.Theme()
	row := detail.row
	byline := made.Format("2006-01-02 15:04")
	if author := authorLabel(row.Commit.AuthorName, row.Commit.AuthorEmail); author != "" {
		byline += " · " + author
	}
	ui.Column().Style(s.Width(s.Fill), s.Padding(12, 16), s.Gap(6), s.Background(s.Palette.
		Surface), s.BorderWidth(1), s.BorderColor(s.Palette.
		Border), s.Radius(theme.Radius)).Children(func() {
		ui.Text(row.Commit.Subject).Style(s.FontWeight(s.Bold))
		// TODO(mygo 1.0): c.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
		services, hash, author := c.Services(), row.Commit.Hash, row.Commit.AuthorName
		ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
			ui.Text(byline).Style(s.FontSize(theme.FontSize-1), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
			if author != "" {
				flatIconButton("Show this author's commits", trf("Show only commits by %s", author), filterIcon, 13, 3, false, func() {
					o.query = overviewSetAuthor(o.query, author)
					a.overviewSearchChanged(o)
				})
			}
		})
		ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
			ui.Text(hash).Style(s.FontSize(theme.FontSize-1), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
			flatIconButton("Copy commit hash", "Copy the full commit hash", copyIcon, 13, 3, false,
				func() { a.notifyCopied(services, "commit hash", hash) })
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if detail.loading {
			ui.Text(tr("Loading commit details…")).Style(s.TextColor(s.Palette.TextMuted))
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if detail.err != "" {
			ui.Text(detail.err).Style(s.TextColor(s.Palette.Danger))
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if detail.body != "" {
			// The whole description is readable; a long one scrolls in its own
			// bounded box instead of stretching the row.
			ui.ScrollView().Key("overview-detail-body").Style(s.Width(s.Fill), s.MaxHeight(160)).
				Label(tr("Commit description")).Children(func() {
				ui.Text(detail.body).Style(s.Width(s.Fill), s.MinWidth(0), s.Padding(0, scrollbarGutter(theme)+4, 0, 0))
			})
		}
		if len(detail.files) > 0 {
			overviewPreviewFiles(detail)
		}
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Padding(2, 0, 0).Children(func() {
			quickAction := func(label, tooltip string, run func()) {
				navButtonBase().Style(s.Padding(4, 8), s.Radius(theme.Radius), s.Background(s.Palette.
					Background), s.BorderWidth(1), s.BorderColor(s.Palette.
					Border)).Label(label).Tooltip(tooltip).
					OnClick(run).
					Children(func() { ui.Text(label).Style(s.FontSize(theme.FontSize - 1)) })
			}
			if row.MR != "" {
				quickAction(tr("Same MR"), trf("Search every followed repository for %s", row.MR), func() {
					o.query = row.MR
					a.overviewSearchChanged(o)
				})
			}
			flatIconButton("Download patch", "Save this commit as a .patch file", downloadIcon, 16, 5, false,
				func() { a.downloadOverviewPatch(row) })
			if row.Issue != "" {
				quickAction(tr("Same issue"), trf("Search every followed repository for %s", row.Issue), func() {
					o.query = row.Issue
					a.overviewSearchChanged(o)
				})
			}
			ui.Box().Style(s.Grow(1))
			if a.openOverviewCommitTab != nil {
				flatIconButton("Open commit details", "Open this commit's full details in a tab", externalLinkIcon, 16, 5, false,
					func() { a.openOverviewCommitTab(row.Repo, row.Commit) })
			}
		})
	})
}

func overviewPreviewFiles(detail *overviewCommitDetail) {
	c := ui.Current()
	theme := c.Theme()
	files := detail.files
	const rowHeight = 28
	const visibleRows = 5
	ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(tr("Changed files")).Style(s.FontWeight(s.Bold), s.FontSize(theme.FontSize-1))
			ui.Text(strconvCount(len(files))).Style(s.FontSize(theme.FontSize-2), s.TextColor(s.Palette.TextMuted))
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(detail.folders) > 0 {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(6)).Children(func() {
				for _, folder := range detail.folders {
					// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
					c.Key("overview-folder:" + folder.Dir)
					ui.Row().Style(s.Padding(1, 6), s.Radius(theme.Radius), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).
						Tooltip(folder.Dir).Children(func() {
						ui.Text(overviewCount(path.Base(folder.Dir), folder.Files)).Style(s.FontSize(theme.FontSize-2), s.TextColor(s.Palette.
							TextMuted), s.SingleLine(true), s.MaxWidth(220))
					})
				}
				if detail.foldersOthers > 0 {
					ui.Text(trf("+%d more files", detail.foldersOthers)).Style(s.FontSize(theme.FontSize-2), s.TextColor(s.Palette.TextMuted))
				}
			})
		}
		// TODO(mygo 1.0): .Height(float32(min(len(files), visibleRows)*rowHeight + 2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.ScrollView().Style(s.Width(s.Fill), s.Height(float32(min(len(files), visibleRows)*rowHeight+2)), s.Background(s.Palette.
			Background), s.BorderWidth(1), s.BorderColor(s.Palette.
			Border), s.Radius(theme.Radius)).
			KeepScrollbars(true).Label(tr("Changed files")).Children(func() {
			ui.Column().Style(s.Width(s.Fill)).Children(func() {
				// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				for i, file := range files {
					directory, name := path.Split(file.Path)
					tip := file.Path
					if file.PreviousPath != "" {
						tip = file.PreviousPath + " → " + file.Path
					}
					row := ui.Row().Style(s.Width(s.Fill), s.Height(rowHeight), s.NoShrink(true), s.Align(s.Center), s.Padding(0, 8+scrollbarGutter(theme), 0, 8), s.Gap(8)).Tooltip(tip)
					if i%2 != 0 {
						// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
						row.Background(s.Palette.Surface)
					}
					row.Children(func() {
						tone := statusColor(theme, repository.File{
							Added: file.Status == "A", Deleted: file.Status == "D",
						})
						// TODO(mygo 1.0): .Background(tone.Alpha(0.13)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(s.Width(22), s.Height(18), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Radius(theme.Radius), s.Background(tone.Alpha(0.13))).Children(func() {
							// TODO(mygo 1.0): .TextColor(tone) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(file.Status).Style(s.TextColor(tone), s.FontSize(theme.FontSize-2), s.SingleLine(true))
						})
						fileTypeMark(file.Path, 14, false)
						ui.Text(name).Style(s.FontSize(theme.FontSize-1), s.SingleLine(true), s.MinWidth(0))
						ui.Text(directory).Style(s.FontSize(theme.FontSize-2), s.SingleLine(true), s.TextColor(s.Palette.
							TextMuted), s.Grow(1), s.MinWidth(0))
					})
				}
			})
		})
	})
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
