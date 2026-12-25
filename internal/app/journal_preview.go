package app

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// journalView is the Safety Journal's list and the preview of the chosen
// entry beside it.
type journalView struct {
	list listState
	row  int
	rows []journalRow
	// built is what rows was made from.
	built journalStamp

	id   string
	side repository.OperationSide
	// asked is what the preview on screen, or the one on its way, was read for.
	asked  journalAsk
	cancel context.CancelFunc
	// preview stays on screen while the next one is read, so moving through
	// the list does not blink.
	preview   *repository.OperationPreview
	previewOf journalMoment
	loading   bool
	failure   string

	ticked map[string]bool
	file   string
	diff   journalDiff
}

// journalMoment is one side of one entry.
type journalMoment struct {
	id   string
	side repository.OperationSide
}

// journalStamp tells one reading of the repository from another. A reading
// makes its lists anew, so the first element's address is enough.
type journalStamp struct {
	operation *repository.OperationRecord
	file      *repository.File
	count     int
	head, day string
}

type journalAsk struct {
	moment journalMoment
	stamp  journalStamp
}

type journalDiff struct {
	file    repository.PreviewFile
	of      journalMoment
	state   *editor.DiffState
	note    string
	loading bool
	token   uint64
}

// journalRow is a day's heading or one entry of the list.
type journalRow struct {
	day    string
	record repository.OperationRecord
	status string
	moved  bool
}

// journalRowKey is what a row shows, so a row is drawn again when that changes.
type journalRowKey struct {
	day, id, status string
	moved           bool
}

func (r journalRow) key() journalRowKey {
	return journalRowKey{day: r.day, id: r.record.ID, status: r.status, moved: r.moved}
}

// journalReadDelay is how long the arrow keys may move through the list before
// a preview is read: each step would start a read that the next one drops.
const journalReadDelay = 60 * time.Millisecond

func (a *app) journalStampNow() journalStamp {
	stamp := journalStamp{count: len(a.snapshot.Operations), head: a.snapshot.HeadHash, day: time.Now().Format(time.DateOnly)}
	if len(a.snapshot.Operations) > 0 {
		stamp.operation = &a.snapshot.Operations[0]
	}
	if len(a.snapshot.Files) > 0 {
		stamp.file = &a.snapshot.Files[0]
	}
	return stamp
}

// journalMoved says HEAD has moved since the entry, so it can no longer be
// undone as a whole although what it kept is still there.
func (a *app) journalMoved(record repository.OperationRecord) bool {
	return record.CanUndo() && record.Snapshot != nil && record.HeadAfter != "" &&
		a.snapshot.HeadHash != "" && record.HeadAfter != a.snapshot.HeadHash
}

// journalRows are the entries under the days they ran on.
func (a *app) journalRows() []journalRow {
	v := &a.journal
	stamp := a.journalStampNow()
	if v.rows != nil && v.built == stamp {
		return v.rows
	}
	rows := make([]journalRow, 0, len(a.snapshot.Operations)+8)
	now, last := time.Now(), ""
	for _, record := range a.snapshot.Operations {
		if day := overviewDayLabel(time.Unix(record.CreatedAt, 0), now); day != last {
			rows = append(rows, journalRow{day: day})
			last = day
		}
		rows = append(rows, journalRow{record: record, status: operationStatusLabel(record), moved: a.journalMoved(record)})
	}
	v.rows, v.built = rows, stamp
	return rows
}

func (a *app) journalRecord() (repository.OperationRecord, bool) {
	for _, record := range a.snapshot.Operations {
		if record.ID == a.journal.id {
			return record, true
		}
	}
	return repository.OperationRecord{}, false
}

// chooseJournalRow follows the list's choice. A heading cannot be chosen: the
// choice passes over it, the way it was going.
func (a *app) chooseJournalRow(row int) {
	v, rows := &a.journal, a.journalRows()
	if row < 0 || row >= len(rows) {
		return
	}
	if rows[row].record.ID == "" {
		before := slices.IndexFunc(rows, func(r journalRow) bool { return r.record.ID != "" && r.record.ID == v.id })
		if before > row && row > 0 {
			row--
		} else {
			row++
		}
		v.row = row
	}
	if id := rows[min(row, len(rows)-1)].record.ID; id != v.id {
		v.id, v.side, v.file = id, repository.OperationBefore, ""
	}
	a.syncJournal()
}

// syncJournal keeps an entry chosen and its preview up to date with the
// repository. It runs after every change, and does nothing when none matters.
func (a *app) syncJournal() {
	v := &a.journal
	rows := a.journalRows()
	at := slices.IndexFunc(rows, func(r journalRow) bool { return v.id != "" && r.record.ID == v.id })
	if at < 0 {
		if at = slices.IndexFunc(rows, func(r journalRow) bool { return r.record.ID != "" }); at < 0 {
			v.id, v.row, v.preview, v.asked = "", -1, nil, journalAsk{}
			return
		}
		v.id, v.side, v.file = rows[at].record.ID, repository.OperationBefore, ""
	}
	v.row = at
	a.requestJournalPreview()
}

func (a *app) setJournalSide(side repository.OperationSide) {
	if a.journal.side != side {
		a.journal.side = side
		a.syncJournal()
	}
}

// requestJournalPreview reads the chosen moment unless it was read for the
// state the repository is in.
func (a *app) requestJournalPreview() {
	v := &a.journal
	ask := journalAsk{moment: journalMoment{v.id, v.side}, stamp: a.journalStampNow()}
	if v.asked == ask || a.actionBusy {
		return
	}
	session, ok := a.session.(repository.OperationPreviewSession)
	if !ok {
		v.asked, v.preview = ask, nil
		return
	}
	if v.cancel != nil {
		v.cancel()
	}
	same := v.asked.moment == ask.moment
	ctx, cancel := context.WithCancel(a.repositoryWork.Context())
	v.asked, v.cancel, v.failure = ask, cancel, ""
	v.loading = !same || v.preview == nil
	changed := make([]string, 0, min(len(a.snapshot.Files), repository.MaxPreviewFiles))
	for _, file := range a.snapshot.Files[:cap(changed)] {
		changed = append(changed, file.Path)
	}
	generation := a.generation
	go func() {
		defer a.recoverBackground()
		defer cancel()
		select {
		case <-ctx.Done():
			return
		case <-time.After(journalReadDelay):
		}
		preview, err := session.OperationPreview(ctx, ask.moment.id, ask.moment.side, changed)
		if ctx.Err() != nil {
			return
		}
		a.updateChanged(func() bool {
			if a.generation != generation || v.asked != ask {
				return false
			}
			v.loading = false
			if err != nil {
				v.failure, v.preview = safeError(err), nil
				return true
			}
			a.showJournalPreview(ask.moment, preview)
			return true
		})
	}()
}

// showJournalPreview puts a preview on screen. One of the moment already there
// keeps the files ticked and the one open.
func (a *app) showJournalPreview(moment journalMoment, preview repository.OperationPreview) {
	v := &a.journal
	old, newer := v.ticked, map[string]bool{}
	if v.preview != nil && v.previewOf == moment {
		for _, file := range v.preview.Files {
			newer[file.Path] = file.State == repository.PreviewNewer
		}
	}
	v.preview, v.previewOf, v.ticked = &preview, moment, map[string]bool{}
	open := -1
	for i, file := range preview.Files {
		if file.State != repository.PreviewSame {
			// A file written again since is left for the user to tick.
			on := file.State == repository.PreviewDiffers
			if before, known := newer[file.Path]; known && before == !on {
				on = old[file.Path]
			}
			v.ticked[file.Path] = on
		}
		if file.Path == v.file {
			open = i
		}
	}
	if open < 0 {
		// The first file that would change says the most.
		open = max(0, slices.IndexFunc(preview.Files, func(file repository.PreviewFile) bool {
			return file.State != repository.PreviewSame
		}))
	}
	if len(preview.Files) == 0 {
		v.file, v.diff = "", journalDiff{token: v.diff.token + 1}
		return
	}
	a.openJournalFile(preview.Files[open])
}

func (a *app) openJournalFile(file repository.PreviewFile) {
	v := &a.journal
	v.file = file.Path
	if v.diff.file == file && v.diff.of == v.previewOf && (v.diff.state != nil || v.diff.note != "" && file.State == repository.PreviewSame) {
		return
	}
	session, ok := a.session.(repository.OperationPreviewSession)
	if !ok {
		return
	}
	token := v.diff.token + 1
	v.diff = journalDiff{file: file, of: v.previewOf, token: token, loading: true}
	if file.State == repository.PreviewSame {
		v.diff.loading, v.diff.note = false, "This file is the same now."
		return
	}
	moment, ctx := v.previewOf, a.repositoryWork.Context()
	wrap := a.diffWrap
	go func() {
		defer a.recoverBackground()
		text, err := session.OperationFileText(ctx, moment.id, moment.side, file)
		var state *editor.DiffState
		note := ""
		switch {
		case err != nil:
			note = safeError(err)
		case text.TooLarge:
			note = "This file is too large to show here. It can still be taken back."
		case text.Binary:
			note = "This is a binary file. It can still be taken back."
		case text.Now == text.Then:
			note = "Only the file's mode differs."
		default:
			state, err = buildDiffState(editor.DiffUnified, wrap, repository.File{Path: file.Path},
				repository.Diff{OldText: text.Now, NewText: text.Then}, repository.DiffOptions{})
			if err != nil {
				state, note = nil, safeError(err)
			}
		}
		a.updateChanged(func() bool {
			if v.diff.token != token {
				return false
			}
			v.diff.loading, v.diff.state, v.diff.note = false, state, note
			return true
		})
	}()
}

func (a *app) journalTicked() []string {
	v := &a.journal
	if v.preview == nil {
		return nil
	}
	var paths []string
	for _, file := range v.preview.Files {
		if v.ticked[file.Path] {
			paths = append(paths, file.Path)
		}
	}
	return paths
}

// confirmTakeBack asks before the ticked files are written over.
func (a *app) confirmTakeBack() {
	v := &a.journal
	paths := a.journalTicked()
	session, ok := a.session.(repository.OperationPreviewSession)
	if a.actionBusy || !ok || len(paths) == 0 || v.preview == nil {
		return
	}
	moment := v.previewOf
	newer := 0
	for _, file := range v.preview.Files {
		if v.ticked[file.Path] && file.State == repository.PreviewNewer {
			newer++
		}
	}
	detail := tr("The files become what they were then. Your branch and what is staged do not change.")
	if v.preview.Scope == repository.PreviewIndex {
		detail = tr("Only what is staged changes. Your files on disk do not.")
	}
	if newer > 0 && len(paths) == 1 {
		detail += "\n" + tr("It was changed after this operation.")
	} else if newer > 0 {
		detail += "\n" + oneOr(newer, tr("1 of them was changed after this operation."), trf("%d of them were changed after this operation.", newer))
	}
	if a.safetyJournalLevel() == repository.SafetyOff {
		detail += "\n" + tr("The safety journal is off, so what they hold now is lost.")
	} else {
		detail += "\n" + tr("What they hold now is saved first, so this can be undone.")
	}
	a.askConfirm(confirmRequest{
		title:        "Take back files",
		message:      oneOr(len(paths), trf("Take back %s?", paths[0]), trf("Take back %d files?", len(paths))),
		detail:       detail,
		confirmLabel: "Take back",
		run: func() {
			a.beginRepositoryActionMessage(oneOr(len(paths), trf("Took back %s", paths[0]), trf("Took back %d files", len(paths))), "",
				func(ctx context.Context, _ repository.Session) error {
					return session.TakeBackOperationFiles(ctx, moment.id, moment.side, paths)
				}, nil)
		},
	})
}

// safetyJournalBody is the list of recorded operations and, beside it, what
// the chosen one kept.
func (a *app) safetyJournalBody() {
	ui.DynamicOn(live(func() string { return a.journalNotice }), func(notice string) {
		if notice != "" {
			ui.Text(notice).Selectable().Style(s.TextColor(s.Palette.Warning))
		}
	})
	if a.journalReveal != "" {
		a.journal.id, a.journal.side, a.journal.file = a.journalReveal, repository.OperationBefore, ""
	}
	a.syncJournal()
	ui.Watch(uiRevision().Get, func(_, _ int) {
		if reveal := a.journalReveal; reveal != "" {
			a.journalReveal = ""
			a.journal.id = reveal
			a.syncJournal()
			a.journal.list.ScrollIntoView(a.journal.row)
			redraw()
			return
		}
		a.syncJournal()
	})
	window := ui.Current()
	ui.Show(live(func() bool { return len(a.snapshot.Operations) == 0 }), func() {
		ui.DynamicOn(live(a.safetyJournalLevel), func(level repository.SafetyLevel) {
			hint := "Discards, resets, rebases, branch deletions, dropped stashes and patch applications appear here. Safe recovery is revalidated before every Undo."
			switch level {
			case repository.SafetyEssential:
				hint = "Staging, discarded lines, hard reset, Continue, Skip and Abort appear here."
			case repository.SafetyOff:
				hint = "Nothing is recorded while the safety journal is off."
			}
			ui.Column().Style(s.Grow(1), s.MinHeight(0)).Children(func() { emptyJournalState("Nothing recorded yet", hint) })
		})
	}, func() {
		// A small window gives the list less room, puts the files above their
		// changes and lets the whole preview scroll.
		ui.DynamicOn(func() bool {
			size := window.Size().Get()
			return size.Width < 1050 || size.Height < 700
		}, func(narrow bool) {
			width := float32(310)
			if narrow {
				width = 230
			}
			ui.Row().Role(ui.RoleRegion).Label(tr("Recovery & checkpoints")).
				Style(s.Width(s.Fill), s.Grow(1), s.Shrink(1), s.MinHeight(0), s.Gap(14), s.Align(s.Stretch)).Children(func() {
				ui.Column().Style(s.Width(width), s.NoShrink(true), s.MinHeight(0), s.Gap(6)).Children(func() {
					a.journalList()
					ui.Text(live(func() string {
						return oneOr(len(a.snapshot.Operations), tr("1 journal entry"), trf("%d journal entries", len(a.snapshot.Operations)))
					})).
						Style(s.TextColor(s.Palette.TextMuted), smallText(2), s.Padding(0, 10))
				})
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Overflow(s.Clip),
					themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 2)) })).Children(func() {
					a.journalPreviewPane(narrow)
				})
			})
		})
	})
}

func (a *app) journalList() {
	v := &a.journal
	v.list.Selected, v.list.KeepOffset = &v.row, true
	v.list.Chosen = a.chooseJournalRow
	v.list.Label = func(row int) string {
		if rows := a.journalRows(); row >= 0 && row < len(rows) {
			return rows[row].day + rows[row].record.Summary
		}
		return ""
	}
	appList(&v.list, a.journalRows, journalRow.key, func(item journalRow, r ui.ListRow) {
		if item.record.ID == "" {
			ui.Text(item.day).Style(s.TextColor(s.Palette.TextMuted), smallText(2), s.Padding(8, 10, 4, 10))
			return
		}
		a.journalListRow(item, r)
	}).Label(tr("Safety Journal")).Style(s.Grow(1), s.MinHeight(0))
}

func (a *app) journalListRow(item journalRow, r ui.ListRow) {
	record := item.record
	window := ui.Current()
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Padding(7, 10)).Children(func() {
		ui.Box().Style(s.Width(8), s.Height(8), s.NoShrink(true), cornerRadius(4), themed(func(t *ui.Theme) s.Attr {
			if item.moved {
				return s.Background(t.Warning)
			}
			return s.Background(journalStatusColor(ui.Untrack(window.Theme), record))
		}))
		ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Text(record.Summary).Style(s.SingleLine(true), s.Ellipsis("…")).Tooltip(record.Summary)
			detail := time.Unix(record.CreatedAt, 0).Format("15:04")
			if scope := a.journalScopeDetail(record); scope != "" {
				detail += " · " + scope
			}
			ui.Text(detail).Style(rowMuted(r), smallText(2), s.SingleLine(true), s.Ellipsis("…"))
		})
		status := item.status
		if item.moved {
			status = tr("Files only")
		}
		pillBadge(status).Style(s.NoShrink(true))
	})
}

// journalPreviewPane is the chosen entry: what it was, what coming back would
// change, its files, and the ways to bring them back.
func (a *app) journalPreviewPane(narrow bool) {
	type shown struct {
		id      string
		side    repository.OperationSide
		preview *repository.OperationPreview
		failure string
		busy    bool
		status  string
	}
	ui.DynamicOn(live(func() shown {
		v := &a.journal
		record, _ := a.journalRecord()
		now := shown{id: v.id, side: v.side, preview: v.preview, failure: v.failure, status: record.Status + operationStatusLabel(record)}
		// The preview before stays while the next is read, until that proves
		// slow; it never stands under another entry's name.
		now.busy = a.loadingVisible("journal-preview", v.loading)
		return now
	}), func(now shown) {
		record, ok := a.journalRecord()
		if !ok {
			return
		}
		a.journalPreviewHead(record)
		stale := now.preview != nil && a.journal.previewOf != journalMoment{now.id, now.side}
		switch {
		case now.busy:
			loadingPaneNow("Reading the recovery point", "Reading the recovery point…")
		case stale || now.preview == nil && a.journal.loading:
			ui.Column().Style(s.Grow(1))
		case now.preview == nil:
			ui.Column().Style(s.Grow(1), s.Padding(4, 16)).Children(func() {
				if now.failure != "" {
					ui.Text(now.failure).Selectable().Style(s.TextColor(s.Palette.Danger))
				}
			})
			a.journalActions(record, nil)
		default:
			a.journalPreviewBody(record, now.preview, narrow)
		}
	})
}

func (a *app) journalPreviewHead(record repository.OperationRecord) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Padding(14, 16, 10, 16), s.NoShrink(true)).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(record.Summary).Selectable().Style(s.FontSize(17), s.FontWeight(s.Bold), s.SingleLine(true), s.Ellipsis("…")).Tooltip(record.Summary)
			detail := time.Unix(record.CreatedAt, 0).Format("2006-01-02 15:04")
			if scope := a.journalScopeDetail(record); scope != "" {
				detail += " · " + scope
			}
			if heads := operationHeadDetail(record); heads != "" {
				detail += " · " + heads
			}
			ui.Text(detail).Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.SingleLine(true), s.Ellipsis("…")).Tooltip(detail)
			if record.Error != "" {
				ui.Text(record.Error).Selectable().Style(s.TextColor(s.Palette.Danger), smallText(1))
			}
		})
		if record.AfterSnapshot != nil || record.IndexAfter != "" {
			a.journalSideChoice()
		}
		iconButton(tr("Delete")+" "+record.ID, "Delete this safety journal entry", trashIcon,
			func() bool { return a.actionBusy || !record.CanDelete() }, func() { a.confirmDeleteOperation(record) })
	})
}

// journalSideChoice switches between the moments before and after.
func (a *app) journalSideChoice() {
	ui.Row().Role(ui.RoleRadioGroup).Label(tr("Moment shown")).Style(s.Padding(3), s.Gap(2), s.NoShrink(true),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(s.Palette.Surface.Alpha(0.6)),
		themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 3)) })).Children(func() {
		for side, name := range []string{"Before", "After"} {
			side := repository.OperationSide(side)
			on := func() bool { trackUI(); return a.journal.side == side }
			segment := navButtonBase().Role(ui.RoleRadio).Checked(liveBool(on)).Label(tr(name))
			segment.Style(s.Padding(4, 12), s.Align(s.Center), restyled(func(t *ui.Theme) s.Attr {
				radius := s.Radius(chromeRadius(t.Radius + 1))
				if !on() {
					return s.Of(radius, s.TextColor(t.TextMuted), s.Hover(s.Background(t.SurfaceHover)))
				}
				return s.Of(radius, s.Background(t.Accent), s.TextColor(t.AccentText), s.FontWeight(s.Bold))
			}))
			segment.OnClick(handler(func() { a.setJournalSide(side) }))
			segment.Children(func() { ui.Text(tr(name)).Style(s.SingleLine(true)) })
		}
	})
}

func (a *app) journalPreviewBody(record repository.OperationRecord, preview *repository.OperationPreview, narrow bool) {
	if narrow {
		ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Column().Style(s.Width(s.Fill)).Children(func() { a.journalPreviewContent(record, preview, true) })
		})
	} else {
		a.journalPreviewContent(record, preview, false)
	}
	ui.Divider()
	a.journalActions(record, preview)
}

func (a *app) journalPreviewContent(record repository.OperationRecord, preview *repository.OperationPreview, narrow bool) {
	ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(10), s.Padding(0, 16, 12, 16)).Children(func() {
		a.journalNoteBox(record, preview)
		a.journalFacts(preview)
	})
	ui.Divider()
	if len(preview.Files) == 0 {
		text := "This moment had no changes to files."
		switch {
		case preview.Missing:
			text = "What this moment held is no longer kept."
		case preview.Scope == repository.PreviewRefs:
			text = "This entry kept no files, only where the branch was."
		}
		ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Align(s.Center), s.Justify(s.Center), s.Padding(16)).Children(func() {
			ui.Text(tr(text)).Style(s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center))
		})
	} else {
		pane := ui.Row().Style(s.Grow(1), s.MinHeight(0))
		if narrow {
			pane = ui.Column().Style(s.Height(480), s.NoShrink(true))
		}
		pane.Style(s.Width(s.Fill), s.Align(s.Stretch)).Children(func() {
			files := ui.Column().Style(s.NoShrink(true), s.MinHeight(0), s.Padding(6))
			if narrow {
				files.Style(s.Width(s.Fill), s.Height(170))
			} else {
				files.Style(s.Width(300))
			}
			files.Children(func() { a.journalFiles(preview) })
			ui.Divider()
			a.journalFileDiff()
		})
	}
}

// journalNoteBox says what the entry cannot do, where there is such a thing.
func (a *app) journalNoteBox(record repository.OperationRecord, preview *repository.OperationPreview) {
	color, text := s.Palette.Accent, ""
	switch {
	case record.CanUndo() && preview.UndoBlocked != "":
		color = s.Palette.Warning
		switch preview.UndoBlocked {
		case repository.UndoBlockedMoved:
			text = tr("There are newer commits, or another branch is checked out, so it cannot all be undone.")
		case repository.UndoBlockedNewer:
			text = tr("Files were changed after this operation, and undoing it all would overwrite them.")
		default:
			text = tr(preview.UndoBlocked)
		}
		if len(preview.Files) > 0 {
			text += " " + tr("You can still take back files.")
		}
	case preview.Scope == repository.PreviewIndex:
		text = tr("Only what was staged is kept here, not the files on disk.")
	}
	if text == "" {
		return
	}
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(9), s.Padding(8, 12), s.Background(color.Alpha(0.12)),
		themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })).Children(func() {
		ui.Icon(infoIcon).Style(s.FontSize(15), s.TextColor(color), s.NoShrink(true))
		ui.Text(text).Style(smallText(1), s.Grow(1), s.MinWidth(0))
	})
}

// journalFacts are the three things a moment is made of, each with what it is
// now.
func (a *app) journalFacts(preview *repository.OperationPreview) {
	differ, stagedThen := 0, 0
	for _, file := range preview.Files {
		if file.State != repository.PreviewSame {
			differ++
		}
		if file.Group == repository.PreviewStaged {
			stagedThen++
		}
	}
	stagedNow := 0
	for _, file := range a.snapshot.Files {
		if file.Staged {
			stagedNow++
		}
	}
	files := func(n int) string { return oneOr(n, tr("1 file"), trf("%d files", n)) }

	branch := tr("Detached HEAD")
	if preview.Branch != "" {
		branch = trf("Branch %s", preview.Branch)
	}
	head, note := tr("No commit yet"), tr("Same as now")
	if preview.Point != "" {
		head = shortHash(preview.Point)
		if preview.HeadNow != "" && preview.HeadNow != preview.Point {
			head = shortHash(preview.HeadNow) + " → " + head
		}
	} else if preview.Head != "" {
		head, note = shortHash(preview.Head), tr("This commit is gone")
	}
	var parts []string
	if n := preview.Regained; n > 0 {
		parts = append(parts, oneOr(n, tr("1 commit to regain"), trf("%d commits to regain", n)))
	}
	if n := preview.Beyond; n > 0 {
		parts = append(parts, oneOr(n, tr("1 newer commit now"), trf("%d newer commits now", n)))
	}
	if len(parts) > 0 {
		note = strings.Join(parts, " · ")
	}
	more := ""
	if preview.MoreFiles > 0 {
		more = "+"
	}
	staging, stagingNote := files(stagedThen), trf("Now: %s", files(stagedNow))
	tree, treeNote := files(len(preview.Files))+more, trf("%s differ from now", files(differ))
	if differ == 0 {
		treeNote = tr("Same as now")
	}
	switch {
	case preview.Missing || preview.Scope == repository.PreviewRefs:
		staging, stagingNote, tree, treeNote = tr("Not kept"), "", tr("Not kept"), ""
	case preview.Scope == repository.PreviewIndex:
		tree, treeNote = tr("Not kept"), tr("Your files on disk will not change")
	case preview.Scope == repository.PreviewSingleFile:
		staging, stagingNote = tr("Not kept"), tr("What is staged will not change")
	}

	ui.Row().Style(s.Width(s.Fill), s.Background(s.Palette.Surface),
		themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })).Children(func() {
		fact := func(name, value, note, tooltip string, mono bool) {
			cell := ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(2), s.Padding(9, 14))
			if tooltip != "" {
				cell.Tooltip(tooltip)
			}
			cell.Children(func() {
				muted := s.Of(s.TextColor(s.Palette.TextMuted), smallText(2), s.SingleLine(true), s.Ellipsis("…"))
				ui.Text(name).Style(muted)
				text := ui.Text(value).Style(s.FontWeight(s.Bold), s.SingleLine(true), s.Ellipsis("…"))
				if mono {
					text.Style(s.Font(a.settings.BufferFont))
				}
				ui.Text(note).Style(muted)
			})
		}
		fact(branch, head, note, strings.Join(preview.Commits, "\n"), true)
		ui.Divider()
		fact(tr("Staging area"), staging, stagingNote, "", false)
		ui.Divider()
		fact(tr("Working tree"), tree, treeNote, "", false)
	})
}

type journalFileRow struct {
	heading string
	count   int
	file    repository.PreviewFile
}

var journalGroupNames = map[repository.PreviewGroup]string{
	repository.PreviewConflicted:   "Conflicts",
	repository.PreviewStaged:       "Staged",
	repository.PreviewChanged:      "Not staged",
	repository.PreviewUntracked:    "Untracked",
	repository.PreviewUnstagedThen: "Not staged then",
}

func (a *app) journalFiles(preview *repository.OperationPreview) {
	var rows []journalFileRow
	heading := -1
	for i, file := range preview.Files {
		if i == 0 || file.Group != preview.Files[i-1].Group {
			heading = len(rows)
			rows = append(rows, journalFileRow{heading: journalGroupNames[file.Group]})
		}
		rows[heading].count++
		rows = append(rows, journalFileRow{file: file})
	}
	ui.List(func() []journalFileRow { return rows }, func(row journalFileRow) string { return row.heading + "\x00" + row.file.Path },
		func(row journalFileRow, _ ui.ListRow) {
			if row.heading != "" {
				ui.Row().Style(s.Align(s.Center), s.Gap(7), s.Padding(7, 8, 4, 8)).Children(func() {
					ui.Text(tr(row.heading)).Style(s.FontWeight(s.Bold), smallText(1))
					pillBadge(fmt.Sprint(row.count))
				})
				return
			}
			a.journalFileRow(row.file)
		}).Label(tr("Files")).Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill))
	if preview.MoreFiles > 0 {
		ui.Text(trf("%d more files are not shown", preview.MoreFiles)).Style(s.TextColor(s.Palette.TextMuted), smallText(2), s.Padding(4, 8))
	}
}

func (a *app) journalFileRow(file repository.PreviewFile) {
	v := &a.journal
	chosen := liveBool(func() bool { return v.file == file.Path })
	row := ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(2, 8), restyled(func(t *ui.Theme) s.Attr {
		radius := s.Radius(chromeRadius(t.Radius))
		if chosen() {
			return s.Of(radius, s.Background(t.Accent.Alpha(0.16)))
		}
		return s.Of(radius, s.Hover(s.Background(t.SurfaceHover)))
	}))
	row.Children(func() {
		checked := bindFunc(func() bool { return v.ticked[file.Path] }, func(on bool) { v.ticked[file.Path] = on })
		recordedInput(ui.Checkbox(checked, "")).Label(trf("Take back %s", file.Path)).
			Disabled(live(func() bool { return a.actionBusy || file.State == repository.PreviewSame }))
		folder, name := "", file.Path
		if at := strings.LastIndexByte(name, '/'); at >= 0 {
			folder, name = name[:at], name[at+1:]
		}
		open := navButtonBase().Label(file.Path).Checked(chosen).Tooltip(file.Path)
		open.Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(6), s.Padding(4, 0))
		open.OnClick(handler(func() { a.openJournalFile(file) }))
		open.Children(func() {
			ui.Text(name).Style(s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(40))
			ui.Text(folder).Style(s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.Shrink(3), s.MinWidth(0), s.TextColor(s.Palette.TextMuted), smallText(2))
		})
		switch file.State {
		case repository.PreviewNewer:
			pillBadge(tr("Changed since")).Style(s.NoShrink(true), s.Background(s.Palette.Warning.Alpha(0.16)), s.TextColor(s.Palette.Warning))
		case repository.PreviewSame:
			ui.Text(tr("Same")).Style(s.NoShrink(true), s.TextColor(s.Palette.TextMuted), smallText(2))
		}
		color := s.Palette.Warning
		switch file.Status {
		case 'A':
			color = s.Palette.Success
		case 'D':
			color = s.Palette.Danger
		}
		statusSlot(string(file.Status), s.TextColor(color))
	})
}

func (a *app) journalFileDiff() {
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0)).Children(func() {
		type shown struct {
			path, note string
			state      *editor.DiffState
			busy       bool
		}
		ui.DynamicOn(live(func() shown {
			diff := a.journal.diff
			return shown{a.journal.file, diff.note, diff.state, a.loadingVisible("journal-diff", diff.loading)}
		}), func(now shown) {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Padding(8, 14), s.NoShrink(true)).Children(func() {
				ui.Text(now.path).Selectable().Style(s.FontWeight(s.Bold), s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
				ui.Text(tr("Now → taken back")).Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.NoShrink(true))
			})
			ui.Divider()
			switch {
			case now.busy:
				loadingPaneNow("Loading changes", "Loading changes…")
			case now.state != nil:
				a.keyboardDiffViewer(now.state)
			default:
				ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Padding(16)).Children(func() {
					if now.note != "" {
						ui.Text(tr(now.note)).Style(s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center))
					}
				})
			}
		})
	})
}

// journalActions are the ways back, the safest one for the entry filled in.
func (a *app) journalActions(record repository.OperationRecord, preview *repository.OperationPreview) {
	whole := record.CanUndo() && (preview == nil || preview.UndoBlocked == "")
	files := preview != nil && len(preview.Files) > 0
	branch := preview != nil && preview.Point != "" && preview.Point != preview.HeadNow
	if !record.CanUndo() && !files && !branch {
		return
	}
	busy := func() bool { return a.actionBusy }
	button := func(label string, primary bool) ui.Element {
		if primary {
			return navPrimaryButton(label)
		}
		return navButton(label)
	}
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.End), s.Gap(9), s.Wrap(true), s.Padding(11, 14), s.NoShrink(true)).Children(func() {
		note := ""
		switch {
		case whole:
			note = "The repository is checked again before anything is undone"
		case files && a.safetyJournalLevel() != repository.SafetyOff:
			note = "What the files hold now is saved first"
		}
		ui.Text(tr(note)).Style(s.Grow(1), s.MinWidth(0), s.TextColor(s.Palette.TextMuted), smallText(1), s.SingleLine(true), s.Ellipsis("…"))
		if branch {
			navButton(tr("New branch here…")).Tooltip(trf("Start a branch at %s. Your files do not change.", shortHash(preview.Point))).
				Disabled(liveBool(busy)).OnClick(handler(func() { a.openCreateBranchHereForm(preview.Point) }))
		}
		if files {
			name := "Take back files (%d)"
			if preview.Scope == repository.PreviewIndex {
				name = "Stage again (%d)"
			}
			label := live(func() string { return trf(name, len(a.journalTicked())) })
			ui.DynamicOn(label, func(label string) {
				button(label, !whole).Disabled(liveBool(func() bool { return a.actionBusy || len(a.journalTicked()) == 0 })).
					OnClick(handler(a.confirmTakeBack))
			})
		}
		if record.CanUndo() {
			button(tr("Undo it all"), whole).Label(tr("Undo") + " " + record.ID).
				Disabled(liveBool(func() bool { return a.actionBusy || !whole })).
				OnClick(handler(func() { a.confirmUndoOperation(record) }))
		}
	})
}
