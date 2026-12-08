package app

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

const historyChangesLabel = "Search code changes"

// TODO(mygo 1.0): ui.Handle is gone: an ui.Element lasts as long as the element; keep it with .Ref(&el)
// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
type historyChangesState struct {
	open         bool
	focusPending bool
	focus        ui.Handle
	draft        repository.HistoryChangeQuery
	applied      repository.HistoryChangeQuery
	page         repository.HistoryChangePage
	previous     []repository.HistoryChangeCursor
	started      bool
	loading      bool
	stopped      string
	err          string
	cancel       context.CancelFunc
	token        uint64
	showFilters  bool
	filterDraft  repository.HistoryChangeQuery
	scroll       ui.ScrollState
}

func historyChangesCommandState(ctx commandContext) commandState {
	state := repositoryStateAllowBusy(ctx)
	if state.Enabled && !ctx.App.historyChangesAvailable() {
		state.Enabled = false
		state.DisabledReason = "Code change search requires the History view"
	}
	return state
}

func parseHistoryChangesPalette(text string) (repository.HistoryChangeQuery, bool) {
	words := splitSearchWords(text)
	if len(words) == 0 || !strings.HasPrefix(strings.ToLower(words[0]), "changed:") {
		return repository.HistoryChangeQuery{}, false
	}
	query := repository.HistoryChangeQuery{}
	var textWords []string
	if word := words[0][len("changed:"):]; word != "" {
		textWords = append(textWords, word)
	}
	for _, word := range words[1:] {
		switch lower := strings.ToLower(word); {
		case strings.HasPrefix(lower, "branch:"):
			query.Ref = word[len("branch:"):]
		case strings.HasPrefix(lower, "path:"):
			query.Path = word[len("path:"):]
		default:
			textWords = append(textWords, word)
		}
	}
	query.Text = strings.Join(textWords, " ")
	return query, true
}

func (a *app) historyChangesAvailable() bool {
	_, ok := a.session.(repository.HistoryChangeSession)
	return ok && a.sectionVisible(sectionHistory)
}

func (a *app) openHistoryChanges(query *repository.HistoryChangeQuery) {
	if !a.historyChangesAvailable() {
		return
	}
	a.closeCommitFilter()
	if query != nil && !a.historyChangesHolds(*query) {
		a.resetHistoryChanges()
		a.historyChanges.draft = *query
	}
	a.historyChanges.open = true
	a.historyChanges.focusPending = true
}

// historyChangesHolds reports whether the search already has results for this
// query, so reopening it brings them back instead of searching again.
func (a *app) historyChangesHolds(query repository.HistoryChangeQuery) bool {
	search := &a.historyChanges
	return search.started && search.applied == query
}

func (a *app) closeHistoryChanges() {
	a.historyChanges.open = false
	a.historyChanges.showFilters = false
	if a.historyChanges.cancel != nil {
		a.historyChanges.cancel()
	}
}

func (a *app) resetHistoryChanges() {
	a.closeHistoryChanges()
	a.historyChanges = historyChangesState{token: a.historyChanges.token + 1}
}

// clearHistoryChanges empties the text and the results and leaves the dialog
// open, with the scope (path, branch, dates) as it was.
func (a *app) clearHistoryChanges() {
	search := &a.historyChanges
	if search.cancel != nil {
		search.cancel()
		search.cancel = nil
	}
	search.token++
	search.draft.Text = ""
	search.applied = repository.HistoryChangeQuery{}
	search.page = repository.HistoryChangePage{}
	search.previous = nil
	search.started, search.loading = false, false
	search.err, search.stopped = "", ""
	search.focusPending = true
}

func (a *app) startHistoryChanges() {
	search := &a.historyChanges
	if search.loading || search.draft.Text == "" {
		return
	}
	search.applied = search.draft
	if a.recordHistorySearch != nil {
		a.recordHistorySearch(search.applied)
	}
	search.showFilters = false
	search.previous = nil
	a.readHistoryChanges(repository.HistoryChangeCursor{})
}

func (a *app) readHistoryChanges(cursor repository.HistoryChangeCursor) {
	session, ok := a.session.(repository.HistoryChangeSession)
	if !ok {
		return
	}
	search := &a.historyChanges
	search.token++
	token := search.token
	query := search.applied
	query.Ref = strings.TrimSpace(query.Ref)
	if !query.Until.IsZero() {
		query.Until = query.Until.Truncate(time.Minute).Add(time.Minute - time.Second)
	}
	search.page = repository.HistoryChangePage{}
	search.started, search.loading = true, true
	search.err, search.stopped = "", ""
	search.scroll.Y = 0
	ctx, cancel := context.WithTimeout(a.repositoryWork.Context(), 15*time.Second)
	search.cancel = cancel

	publish := func(page repository.HistoryChangePage, finished bool, err error) {
		a.updateChanged(func() bool {
			if search.token != token {
				return false
			}
			search.page = page
			if finished {
				search.loading = false
				search.cancel = nil
				switch {
				case errors.Is(err, context.Canceled):
					search.stopped = "Search stopped. Results are partial."
				case errors.Is(err, context.DeadlineExceeded):
					search.stopped = "Search timed out. Results are partial."
				case err != nil:
					search.err = safeError(err)
				}
			}
			return search.open
		})
	}
	go func() {
		defer a.recoverBackground()
		defer cancel()
		page, err := session.SearchHistoryChanges(ctx, query, cursor, func(progress repository.HistoryChangePage) {
			publish(progress, false, nil)
		})
		publish(page, true, err)
	}()
}

func (a *app) historyChangesModal() {
	c := ui.Current()
	search := &a.historyChanges
	if !search.open {
		return
	}
	if search.focusPending {
		search.focus.Focus()
		search.focusPending = false
	}
	theme := c.Theme()
	ui.Overlay(func() {
		back := ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.Align(s.Center), s.Justify(s.Center), s.Background(s.RGBA(0, 0, 0, 0.35))).Modal()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		if !search.showFilters {
			back.OnShortcut(ui.Ctrl, ui.KeyEnter, a.startHistoryChanges)
			back.OnShortcut(ui.Cmd, ui.KeyEnter, a.startHistoryChanges)
		}
		back.Children(func() {
			panel := ui.Column().Style(s.Width(720), s.MaxWidth(s.Percent(94)), s.Height(460), s.MaxHeight(s.Percent(94)), s.Padding(18), s.Gap(10), s.Background(s.Palette.
				Background), s.BorderWidth(1), s.BorderColor(s.Palette.
				Border), s.Radius(theme.Radius+4)).Role(ui.RoleDialog).Label(tr(historyChangesLabel))
			panel.Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					if a.showCommandPalette != nil {
						iconButton("Back to Command Palette", "Back to Command Palette", backIcon, false, func() {
							// Closing keeps the search, so the palette offers to resume it.
							a.closeHistoryChanges()
							a.showCommandPalette()
						})
					}
					ui.Text(tr(historyChangesLabel)).Style(s.Grow(1), s.FontSize(19), s.FontWeight(s.Bold))
					iconButton("Close", "Escape", closeIcon, false, a.closeHistoryChanges)
				})
				a.historyChangesInput()
				a.historyChangesScope()
				ui.Divider()
				ui.ScrollView().Style(s.Grow(1)).TrackScroll(&search.scroll).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
						a.historyChangesResults()
					})
				})
				a.historyChangesFooter()
			})
			// TODO(mygo 1.0): PressedOutside() is gone: run the code in .OnPressOutside(func() { … })
			if !search.showFilters && (panel.PressedOutside() || back.OverlayShortcut(0, ui.KeyEscape)) {
				a.closeHistoryChanges()
			}
		})
	})
	if search.showFilters {
		a.historyChangesFilterModal()
	}
}

func (a *app) historyChangesInput() {
	search := &a.historyChanges
	draft := &search.draft
	const textLabel = "Text to find in changes"
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(8)).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if strings.Contains(draft.Text, "\n") {
			// TODO(mygo 1.0): ui.TextArea takes a signal in 1.0, not a pointer: keep draft.Text in a *ui.Signal and pass it
			// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
			ui.TextArea(&draft.Text).Bind(&search.focus).Style(s.Grow(1), s.MinWidth(0), s.Height(62)).Label(tr(textLabel))
		} else {
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep draft.Text in a *ui.Signal and pass it
			field := recordedField(ui.TextInput(&draft.Text)).Bind(&search.focus).Style(s.Grow(1), s.MinWidth(0), s.Height(36)).
				Label(tr(textLabel)).Placeholder(tr(textLabel))
			field.OnSubmit(func() {
				a.startHistoryChanges()
			})
		}
		label, icon, action := "Search", searchIcon, a.startHistoryChanges
		if search.loading {
			label, icon, action = "Stop search", closeIcon, search.cancel
		}
		navPrimaryButton("").Style(s.Width(40), s.Height(36), s.Padding(0), s.Align(s.Center), s.Justify(s.Center)).
			Label(tr(label)).Tooltip(tr(label)).Disabled(!search.loading && draft.Text == "").
			OnClick(action).Children(func() { ui.Icon(icon).Style(s.FontSize(17)) })
	})
}

func (a *app) historyChangesScope() {
	c := ui.Current()
	search := &a.historyChanges
	draft := &search.draft
	theme := c.Theme()
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6), s.Wrap(true)).Children(func() {
		mode := 0
		if draft.Occurrences {
			mode = 1
		}
		// TODO(mygo 1.0): ui.Tabs takes a signal in 1.0, not a pointer: keep mode in a *ui.Signal and pass it
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if recordedInput(ui.Tabs(&mode, tr("Changed lines"), tr("Occurrence count"))).Label(tr("Search mode")).
			Tooltip(tr("Find commits where the text became more or less frequent in a file.")).Changed() {
			draft.Occurrences = mode == 1
			// The tab picks what the results mean, so a search that already ran
			// is repeated in the new mode instead of leaving the old results up.
			if search.started && !search.loading && draft.Text != "" {
				a.startHistoryChanges()
			}
		}
		ui.Spacer().Style(s.Grow(1))
		if draft.Text != "" || search.started {
			iconButton("Clear search", "Clear the text and the results", closeIcon, false, a.clearHistoryChanges)
		}
		if search.started {
			iconButton("Search again", "Run the search again, for commits made since", refreshIcon, search.loading, a.startHistoryChanges)
		}
		active := draft.AllBranches || draft.Path != "" || draft.Regex ||
			(draft.Ref != "" && draft.Ref != "HEAD") || !draft.Since.IsZero() || !draft.Until.IsZero()
		button := compactIconButton(navButtonBase()).Label(tr("Search filters")).Tooltip(tr("Search filters")).
			Style(s.Radius(theme.Radius)).Checked(search.showFilters).Disabled(search.loading)
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if active {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			button.Background(s.Palette.Accent.Alpha(0.18))
		} else if button.Hovered() {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			button.Background(s.Palette.SurfaceHover)
		} else {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			button.Background(s.Palette.Surface)
		}
		button.OnClick(func() {
			search.filterDraft = search.draft
			search.showFilters = true
		}).Children(func() { ui.Icon(filterIcon).Style(s.FontSize(16)) })
	})
}

func (a *app) historyChangesFilterModal() {
	c := ui.Current()
	search := &a.historyChanges
	draft := &search.filterDraft
	theme := c.Theme()
	closeFilters := func() { search.showFilters = false }
	applyFilters := func() {
		search.draft = *draft
		closeFilters()
		if search.started && search.draft != search.applied {
			a.startHistoryChanges()
		}
	}
	ui.Overlay(func() {
		back := ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.Align(s.Center), s.Justify(s.Center), s.Background(s.RGBA(0, 0, 0, 0.48))).Modal()
		modalEnter(back)
		back.Children(func() {
			panel := ui.Column().Style(s.Width(470), s.MaxWidth(s.Percent(94)), s.MaxHeight(s.Percent(94)), s.Padding(18), s.Gap(12), s.Background(s.Palette.
				Background), s.BorderWidth(1), s.BorderColor(s.Palette.
				Border), s.Radius(theme.Radius+4)).Role(ui.RoleDialog).Label(tr("Search filters"))
			panel.Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text(tr("Search filters")).Style(s.Grow(1), s.FontSize(19), s.FontWeight(s.Bold))
					iconButton("Close", "Escape", closeIcon, false, closeFilters)
				})
				ui.ScrollView().Style(s.MaxHeight(330)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
						ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
							ui.Text(tr("File or folder")).Style(s.FontWeight(s.Bold))
							// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep draft.Path in a *ui.Signal and pass it
							recordedField(ui.TextInput(&draft.Path)).Style(s.Width(s.Fill)).AutoFocus().
								Label(tr("File or folder")).Placeholder(tr("Whole repository"))
						})
						ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
							ui.Text(tr("Branch, tag or range")).Style(s.FontWeight(s.Bold))
							// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep draft.Ref in a *ui.Signal and pass it
							recordedField(ui.TextInput(&draft.Ref)).Style(s.Width(s.Fill)).Disabled(draft.AllBranches).
								Label(tr("Branch, tag or range")).Placeholder(tr("HEAD or v1.0..v2.0"))
						})
						ui.Row().Style(s.Gap(14), s.Align(s.Center), s.Wrap(true)).Children(func() {
							settingsSwitchControl("All branches", "", &draft.AllBranches)
							settingsSwitchControl("Regular expression", "", &draft.Regex)
						})
						ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
							commitFilterTimeBound(tr("From"), &draft.Since)
							commitFilterTimeBound(tr("To"), &draft.Until)
						})
					})
				})
				ui.Divider()
				ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
					dialogSecondaryButton(tr("Cancel")).OnClick(closeFilters)
					navPrimaryButton(tr("Apply filters")).OnClick(applyFilters)
				})
			})
			// TODO(mygo 1.0): PressedOutside() is gone: run the code in .OnPressOutside(func() { … })
			if back.OverlayShortcut(0, ui.KeyEscape) || panel.PressedOutside() {
				closeFilters()
			}
		})
	})
}

func (a *app) historyChangesResults() {
	c := ui.Current()
	search := &a.historyChanges
	if !search.started {
		return
	}
	theme := c.Theme()
	ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Padding(0, 0, 3, 0)).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if search.loading {
			ui.Spinner().Label(tr("Searching Git…"))
			ui.Text(tr("Searching Git…")).Style(s.FontWeight(s.Bold), s.Grow(1))
		} else {
			label := "Search results"
			if search.draft != search.applied {
				label = "Previous results"
			}
			ui.Text(tr(label)).Style(s.FontWeight(s.Bold), s.Grow(1))
		}
		ui.Text(trf("%d checked · %d found", search.page.Scanned, len(search.page.Hits))).Style(s.TextColor(s.Palette.TextMuted))
	})
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if search.stopped != "" {
		ui.Text(tr(search.stopped)).Style(s.TextColor(s.Palette.TextMuted))
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if search.err != "" {
		ui.Text(search.err).Style(s.TextColor(s.Palette.Danger))
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if !search.loading && search.stopped == "" && search.err == "" && len(search.page.Hits) == 0 {
		ui.Text(tr("No matches in this batch.")).Style(s.TextColor(s.Palette.TextMuted))
	}
	// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	for _, hit := range search.page.Hits {
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		c.Key(hit.Commit.Hash)
		row := navButtonBase().Style(s.Width(s.Fill), s.Padding(8, 10), s.Gap(10), s.Radius(theme.Radius), s.Align(s.Center)).
			Label(hit.Commit.ShortHash + " " + hit.Commit.Subject + " " + hit.Path).
			OnClick(func() { a.openHistoryChangeHit(hit) })
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if row.Hovered() {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			row.Background(s.Palette.SurfaceHover)
		} else {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			row.Background(s.Palette.Surface)
		}
		row.Children(func() {
			ui.Icon(fileCodeIcon).Style(s.FontSize(16), s.TextColor(s.Palette.TextMuted))
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Text(hit.Commit.Subject).Style(s.FontWeight(s.Bold), s.SingleLine(true)).Tooltip(hit.Commit.Subject)
				location := hit.Path
				if extra := len(hit.Files) - 1; extra > 0 {
					location = trf("%s and %d more files", hit.Path, extra)
				}
				ui.Row().Style(s.Gap(5), s.Align(s.Center), s.MinWidth(0)).Children(func() {
					ui.Icon(fileIcon).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					locationText := ui.Text(location).Style(s.SingleLine(true), s.TextColor(s.Palette.TextMuted))
					files := hit.Files
					tip := richTip{Title: trf("%d files", len(files)), Mono: files, Font: a.settings.BufferFont}
					if len(files) > 12 {
						tip.Mono = files[:12]
						tip.Body = trf("and %d more", len(files)-12)
					}
					richTooltip(locationText, tip)
				})
				if hit.Commit.AuthorName != "" || len(hit.Commit.Tags) > 0 {
					ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
						if hit.Commit.AuthorName != "" {
							ui.Icon(personIcon).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
							ui.Text(hit.Commit.AuthorName).Style(s.SingleLine(true), s.TextColor(s.Palette.
								TextMuted), s.FontSize(theme.FontSize-1)).Tooltip(hit.Commit.AuthorEmail)

						}
						for _, tag := range hit.Commit.Tags {
							ui.Icon(tagsIcon).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
							ui.Badge(tag).Tooltip(tr("Tag"))
						}
					})
				}
			})
			ui.Column().Style(s.Align(s.End), s.Gap(2)).Children(func() {
				ui.Text(hit.Commit.ShortHash).Style(s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
				if when := relTime(hit.Commit.UnixTimestamp); when != "" {
					ui.Text(when).Style(s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
				}
			})
			ui.Icon(chevronRightIcon).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
		})
	}
}

func (a *app) historyChangesFooter() {
	search := &a.historyChanges
	if search.loading || !search.started || search.draft != search.applied ||
		(len(search.previous) == 0 && (!search.page.More || search.err != "")) {
		return
	}
	ui.Row().Style(s.Wrap(true), s.Justify(s.End), s.Align(s.Center), s.Gap(8)).Children(func() {
		if count := len(search.previous); count > 0 {
			dialogSecondaryButton(tr("Previous batch")).OnClick(func() {
				cursor := search.previous[count-1]
				search.previous = search.previous[:count-1]
				a.readHistoryChanges(cursor)
			})
		}
		if search.page.More && search.err == "" {
			label := "Continue into older history"
			if search.stopped != "" {
				label = "Resume search"
			}
			navPrimaryButton(tr(label)).OnClick(func() {
				if search.page.Scanned > 0 {
					search.previous = append(search.previous, search.page.Start)
				}
				a.readHistoryChanges(search.page.Next)
			})
		}
	})
}

func (a *app) openHistoryChangeHit(hit repository.HistoryChangeHit) {
	query := a.historyChanges.applied
	// Leaving for the commit keeps the results, and a search still running
	// keeps filling them, so reopening the search shows them again.
	a.historyChanges.open = false
	a.historyChanges.showFilters = false
	a.showCommitInHistory(hit.Commit.Hash)
	a.resetCommitDetails()
	a.historyDiffTarget = &historyDiffTarget{hash: hit.Commit.Hash, path: hit.Path, change: &query}
}

// A multiline literal can span changed and context lines. Use its first
// changed line when available and still reveal the file for binary matches.
func scrollToHistoryChange(state *editor.DiffState, query repository.HistoryChangeQuery) {
	match := func(line string) bool {
		return strings.Contains(line, query.Text)
	}
	if query.Regex {
		pattern, err := regexp.CompilePOSIX(query.Text)
		if err != nil {
			return
		}
		match = pattern.MatchString
	} else if parts := strings.Split(query.Text, "\n"); len(parts) > 1 {
		match = func(line string) bool {
			for _, part := range parts {
				if part != "" && strings.Contains(line, part) {
					return true
				}
			}
			return false
		}
	}
	for _, hunk := range state.Hunks() {
		for line := hunk.OldStart; line < hunk.OldEnd; line++ {
			if match(state.Old.Line(line)) {
				state.SetScrollY(state.LineTop(editor.DiffOld, line))
				return
			}
		}
		for line := hunk.NewStart; line < hunk.NewEnd; line++ {
			if match(state.New.Line(line)) {
				state.SetScrollY(state.LineTop(editor.DiffNew, line))
				return
			}
		}
	}
}
