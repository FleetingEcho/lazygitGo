package app

import (
	"context"
	"errors"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

const lineHistoryLabel = "History of these lines"

// The commit list grows with what it holds up to this many rows, then scrolls.
const (
	lineHistoryListRows  = 4
	lineHistoryRowHeight = 32
)

type lineHistoryState struct {
	open        bool
	path        string
	first, last int
	loading     bool
	err         string
	changes     []repository.LineChange
	selected    int
	// diff is the chosen commit's change to the lines, in the shared viewer.
	diff       *editor.DiffState
	diffHash   string
	diffFault  string
	token      uint64
	generation uint64
	cancel     context.CancelFunc
}

// codeSelectedLines is the lines of document the selection touches, counted
// from 1: the caret's line when nothing is selected. A selection that ends at
// the start of a line does not take that line.
func codeSelectedLines(document *codeDocument) (first, last int) {
	selection := document.state.Selection()
	buffer := document.state.Buffer
	start, end := buffer.Pos(selection.Start()), buffer.Pos(selection.End())
	first, last = start.Line+1, end.Line+1
	if !selection.Empty() && end.Col == 0 && last > first {
		last--
	}
	return first, last
}

func (a *app) lineHistoryAvailable(document *codeDocument) bool {
	if _, ok := a.session.(repository.LineHistorySession); !ok {
		return false
	}
	return document != nil && !document.readOnly && document.state != nil && document.state.Buffer != nil
}

// openLineHistory shows the commits that changed the selected lines.
func (a *app) openLineHistory(document *codeDocument) {
	if !a.lineHistoryAvailable(document) {
		return
	}
	if document.state.Buffer.Modified() {
		// Git reads the file on disk, whose line numbers may differ.
		a.notify("warning", "Save the file first", tr("Line history reads the saved file."))
		return
	}
	reader := a.session.(repository.LineHistorySession)
	first, last := codeSelectedLines(document)
	a.closeLineHistory()
	ctx, cancel := context.WithCancel(a.repositoryWork.Context())
	state := &a.lineHistory
	*state = lineHistoryState{open: true, path: document.path, first: first, last: last, loading: true,
		token: state.token + 1, generation: a.generation, cancel: cancel}
	token, path := state.token, document.path
	current := func() bool { return state.token == token && state.generation == a.generation }
	show := func(changes []repository.LineChange) {
		state.changes = changes
		if state.diffHash == "" && len(changes) > 0 {
			a.selectLineChange(0)
		}
	}
	go func() {
		defer a.recoverBackground()
		// Git walks the whole history for lines that rarely changed, so what it
		// has found is shown while it looks for more.
		changes, err := reader.LineHistory(ctx, path, first, last, func(found []repository.LineChange) {
			a.update(func() {
				if current() {
					show(found)
				}
			})
		})
		a.update(func() {
			if !current() {
				return
			}
			state.loading = false
			switch {
			case errors.Is(err, repository.ErrLinesNotCommitted):
				state.err = tr("These lines are not committed yet.")
			case err != nil:
				state.err = safeError(err)
			default:
				show(changes)
			}
		})
	}()
}

// selectLineChange shows the diff of the commit at index.
func (a *app) selectLineChange(index int) {
	state := &a.lineHistory
	if index < 0 || index >= len(state.changes) {
		return
	}
	change := state.changes[index]
	state.selected = index
	if state.diffHash == change.Commit.Hash {
		return
	}
	state.diffHash, state.diff, state.diffFault = change.Commit.Hash, nil, ""
	built, err := buildDiffState(a.diffLayout(), a.diffWrap, repository.File{Path: state.path},
		repository.Diff{Patch: change.Patch + "\n", Kind: "Commit"}, repository.DiffOptions{ContextLines: 3})
	switch {
	case err != nil:
		state.diffFault = safeError(err)
	case built == nil:
		state.diffFault = tr("No text diff here (binary, renamed or empty).")
	default:
		built.Font = selectedBufferFont(a.settings.DiffFont, a.settings.DiffFontSize, a.settings.DiffFontWeight)
		built.LineHeight = float32(a.settings.DiffLineHeight)
		state.diff = built
	}
}

func (a *app) closeLineHistory() {
	if a.lineHistory.cancel != nil {
		a.lineHistory.cancel()
		a.lineHistory.cancel = nil
	}
	a.lineHistory.open = false
}

func (a *app) lineHistoryModal() {
	state := &a.lineHistory
	shown := func() bool { return state.open && state.generation == a.generation }
	a.actionDialog(shown, 1120, lineHistoryLabel, a.closeLineHistory, func(panel, _ ui.Element) {
		// The diff takes what height is left, so the dialog has one of its own.
		panel.Style(s.Height(s.Percent(88)))
		a.dialogHeader(historyIcon, tr(lineHistoryLabel), func() string {
			return trf("%s, lines %d–%d", state.path, state.first, state.last)
		}, "Close", a.closeLineHistory)
		ui.Divider()
		muted := s.TextColor(s.Palette.TextMuted)
		ui.Show(liveBool(func() bool { return state.loading }), func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Spinner().Label(tr("Searching Git…"))
				ui.Text(tr("Searching Git…")).Style(muted)
			})
		})
		ui.Show(liveBool(func() bool { return state.err != "" }), func() {
			ui.Text(live(func() string { return state.err })).Style(s.TextColor(s.Palette.Danger)).Selectable()
		})
		ui.Show(liveBool(func() bool { return !state.loading && state.err == "" && len(state.changes) == 0 }), func() {
			ui.Text(tr("No commit changed these lines.")).Style(muted)
		})
		type list struct {
			count, selected int
			token           uint64
		}
		ui.DynamicOn(live(func() list { return list{len(state.changes), state.selected, state.token} }), func(now list) {
			if now.count == 0 {
				return
			}
			height := float32(min(now.count, lineHistoryListRows) * (lineHistoryRowHeight + 4))
			ui.ScrollView().Style(s.Height(height), s.Width(s.Fill), s.NoShrink(true)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
					for i, change := range state.changes {
						a.lineHistoryRow(i, change, i == now.selected)
					}
				})
			})
		})
		type chosen struct {
			hash  string
			token uint64
		}
		ui.DynamicOn(live(func() chosen { return chosen{state.diffHash, state.token} }), func(now chosen) {
			if now.hash == "" || state.selected >= len(state.changes) {
				return
			}
			a.lineHistoryChange(state.changes[state.selected])
		})
	})
}

// lineHistoryChange is the chosen commit: its name, the diff toggles and its
// change to the lines.
func (a *app) lineHistoryChange(change repository.LineChange) {
	ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.Text(change.Commit.Subject).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.FontWeight(s.Bold))
		a.diffLayoutButton()
		a.diffWrapButton()
		dialogSecondaryButton(tr("Show in History")).OnClick(handler(func() {
			a.closeLineHistory()
			a.showCommitInHistory(change.Commit.Hash)
		}))
	})
	if diff := a.lineHistory.diff; diff != nil {
		a.keyboardDiffViewerWithID(diff, "line-history-diff")
	} else {
		ui.Text(a.lineHistory.diffFault).Style(s.TextColor(s.Palette.TextMuted))
	}
}

func (a *app) lineHistoryRow(index int, change repository.LineChange, chosen bool) {
	muted := s.TextColor(s.Palette.TextMuted)
	row := navButtonBase().Label(change.Commit.ShortHash + " " + change.Commit.Subject)
	row.Style(s.Direction(s.Horizontal), s.Width(s.Fill), s.Height(lineHistoryRowHeight), s.Padding(0, 10), s.Gap(10),
		s.Align(s.Center), s.NoShrink(true),
		themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }), s.Hover(s.Background(s.Palette.SurfaceHover)))
	if chosen {
		row.Style(s.Background(s.Palette.Accent.Alpha(0.18)))
	} else {
		row.Style(s.Background(s.Palette.Surface))
	}
	row.OnClick(handler(func() { a.selectLineChange(index) }))
	row.Children(func() {
		ui.Text(change.Commit.ShortHash).Style(muted, s.SingleLine(true))
		ui.Text(change.Commit.Subject).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true))
		ui.Text(change.Commit.AuthorName).Style(muted, s.SingleLine(true), s.MaxWidth(180)).Tooltip(change.Commit.AuthorEmail)
		ui.Text(relTime(change.Commit.UnixTimestamp)).Style(muted, s.SingleLine(true))
	})
}
