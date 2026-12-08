package app

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// The conflict resolver is the merge tool's view of a conflicted file: the
// version chosen with Base / Current / Incoming on the left, the working-tree
// Result with its markers on the right, joined by connector bands, and a
// Keep / Take / Both button on every <<<<<<< line. Every resolution is an edit
// of the Result's own buffer, so typing, the buttons and the toolbar share one
// undo history (Ctrl/Cmd+Z), and the file is written by the same
// syncConflictEdits that saves typed text.
//
// It is a view only: settings.ConflictResolverOff, or the toggle beside the
// review button, returns to the plain markers editor.

// conflictResolverActive reports whether the open conflict shows as the
// resolver. Whole-file conflicts (no markers) and the two-sided review keep
// their own panes.
func (a *app) conflictResolverActive() bool {
	return !a.settings.ConflictResolverOff && !a.conflictReview && a.conflictSides == nil &&
		a.conflictState != nil && a.conflictView != nil && a.conflictView.Buffer != nil
}

// toggleConflictResolver switches between the resolver and the markers editor
// and keeps the choice for the next conflict.
func (a *app) toggleConflictResolver() {
	a.settings.ConflictResolverOff = !a.settings.ConflictResolverOff
	a.saveSettings()
}

// conflictResolverButton is the header toggle: filled while the resolver shows.
func (a *app) conflictResolverButton() {
	label, tooltip := "Resolver view", "Resolve conflicts beside the stage you choose, with buttons on every conflict"
	if a.conflictResolverActive() {
		label, tooltip = "Markers editor", "Show the plain file with its conflict markers"
	}
	// Filled with the accent while the resolver shows, as the layout toggle is.
	renderActionControl(actionControl{
		label: label, tooltip: tooltip, icon: diffSplitIcon, primary: a.conflictResolverActive(),
		disabled: a.conflictState == nil || a.conflictView == nil, run: a.toggleConflictResolver,
	}, false)
}

// conflictResolverRegions finds the conflicts in the Result buffer as it is
// now, reading the buffer rather than conflictState, which catches up with a
// typed edit only on the next sync.
func conflictResolverRegions(buffer *editor.Buffer, markerSize int) []conflictRegion {
	return findConflictRegions(splitConflictLines(buffer.String()), markerSize)
}

// resolveRegionInBuffer replaces conflict index of the Result with the kept
// side as one edit, which Ctrl/Cmd+Z puts back. It reports whether anything
// changed.
func (a *app) resolveRegionInBuffer(index int, side conflictSide) bool {
	if !a.conflictResolverActive() || a.actionBusy {
		return false
	}
	buffer := a.conflictView.Buffer
	regions := conflictResolverRegions(buffer, a.conflictState.markerSize)
	if index < 0 || index >= len(regions) {
		return false
	}
	region := regions[index]
	if side == conflictBase && !region.hasBase() {
		return false
	}
	lineStart := func(line int) int {
		if line >= buffer.LineCount() {
			return buffer.Len()
		}
		return buffer.Offset(editor.Pos{Line: line})
	}
	currentEnd := region.split
	if region.hasBase() {
		currentEnd = region.base
	}
	current := buffer.Slice(lineStart(region.start+1), lineStart(currentEnd))
	incoming := buffer.Slice(lineStart(region.split+1), lineStart(region.end))
	var kept string
	switch side {
	case conflictCurrent:
		kept = current
	case conflictBase:
		kept = buffer.Slice(lineStart(region.base+1), lineStart(region.split))
	case conflictIncoming:
		kept = incoming
	case conflictBoth:
		kept = current + incoming
	}
	buffer.Edit(editor.Edit{Start: lineStart(region.start), End: lineStart(region.end + 1), Text: kept})
	a.conflictState.selected = min(index, max(len(regions)-2, 0))
	if len(regions) > 1 {
		// The next conflict takes the place of the one resolved.
		a.conflictScrollTo = region.start
	}
	return true
}

// resolveSelectedInBuffer is the toolbar's and the keyboard's pick, made on
// the conflict the toolbar has selected.
func (a *app) resolveSelectedInBuffer(side conflictSide) {
	a.resolveRegionInBuffer(a.conflictState.selected, side)
}

// conflictResolverCanUndo and undoConflictInBuffer expose the Result buffer's
// undo history to the toolbar's Undo resolution button and the shortcut.
func (a *app) conflictResolverCanUndo() bool {
	return a.conflictResolverActive() && a.conflictView.Buffer.CanUndo()
}

func (a *app) undoConflictInBuffer() {
	if a.conflictResolverActive() {
		a.conflictView.Buffer.Undo()
	}
}

// conflictResolverOldText is the version the left side shows. The Result tab
// has no version of its own, so it shows the current branch's, as HEAD.
func (a *app) conflictResolverOldText() (title, text string) {
	switch a.conflictStageTab {
	case 0:
		return "Base (common ancestor)", a.conflictStages.Base.Content
	case 2:
		return "Incoming", a.conflictStages.Incoming.Content
	}
	return "HEAD", a.conflictStages.Current.Content
}

// conflictResolverPane draws the resolver for the open conflict.
func (a *app) conflictResolverPane(theme *ui.Theme) {
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.conflictSaveError != "" {
		// TODO(mygo 1.0): .TextColor(theme.Danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .FontSize(theme.FontSize - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(trf("Could not save the file: %s", a.conflictSaveError)).
			Style(s.TextColor(theme.Danger), s.FontSize(theme.FontSize-1))
	}
	state := a.conflictResolver
	if state == nil {
		state = &editor.DiffState{Inline: editor.DiffInlineWordAlt, Indicators: editor.DiffNoIndicators}
		a.conflictResolver = state
	}
	title, text := a.conflictResolverOldText()
	path := a.conflictState.path
	if state.Old == nil || a.conflictResolverOldTitle != title || a.conflictResolverOldValue != text || a.conflictResolverPath != path {
		state.Old = editor.NewBuffer(text)
		state.Old.SetLanguage(editor.LanguageFor(path))
		a.conflictResolverOldTitle, a.conflictResolverOldValue, a.conflictResolverPath = title, text, path
	}
	// The Result is the conflict editor's own buffer, which a reload replaces.
	state.New = a.conflictView.Buffer
	state.Layout = editor.DiffSplit
	state.Editable = true
	state.Connectors = diffConnectors.Load()
	state.ExpandUnchanged = true
	state.Wrap = a.diffWrap
	state.ScrollPastEnd = true
	// Only the right side draws a scroll bar; keeping it in view shows where the
	// shared scroll is while the pointer works on the left.
	state.KeepScrollbars = true
	state.Font = selectedBufferFont(a.settings.BufferFont, a.settings.BufferFontSize)
	state.LineHeight = float32(a.settings.BufferLineHeight)

	regions := conflictResolverRegions(state.New, a.conflictState.markerSize)
	state.LineActions = state.LineActions[:0]
	for i, region := range regions {
		state.LineActions = append(state.LineActions, editor.DiffLineAction{Side: editor.DiffNew, Line: region.start, Key: i})
	}
	state.RenderLineActions = func(bar ui.Element, action editor.DiffLineAction) {
		a.conflictResolverActions(theme, bar, action.Key.(int), regions)
	}
	if a.conflictScrollTo >= 0 && state.ViewportHeight() > 0 {
		state.SetScrollY(state.LineTop(editor.DiffNew, a.conflictScrollTo))
		a.conflictScrollTo = -1
	}

	ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
		// TODO(mygo 1.0): .Padding(theme.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Gap(8), s.Padding(0, theme.Space(1))).Children(func() {
			// TODO(mygo 1.0): .TextColor(theme.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .FontSize(theme.FontSize - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(tr(title)).Style(s.FontWeight(s.Bold), s.TextColor(theme.TextMuted), s.FontSize(theme.FontSize-1), s.SingleLine(true))
			ui.Spacer().Style(s.Grow(1))
			// TODO(mygo 1.0): .TextColor(theme.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .FontSize(theme.FontSize - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(tr("Result (Working Tree)")).Style(s.FontWeight(s.Bold), s.TextColor(theme.TextMuted), s.FontSize(theme.FontSize-1), s.SingleLine(true))
		})
		a.keyboardPane("conflict-editor", editor.DiffView(state).Grow(1)).Label(tr("Conflict resolver"))
	})
}

// conflictResolverActions builds the pills on a conflict's <<<<<<< line.
func (a *app) conflictResolverActions(theme *ui.Theme, bar ui.Element, index int, regions []conflictRegion) {
	c := ui.Current()
	// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
	bar.Gap(theme.Space(1))
	disabled := a.actionBusy
	type pick struct {
		label string
		side  conflictSide
	}
	picks := []pick{{"Keep HEAD", conflictCurrent}}
	if index < len(regions) && regions[index].hasBase() {
		picks = append(picks, pick{"Keep Base", conflictBase})
	}
	picks = append(picks, pick{"Take Incoming", conflictIncoming}, pick{"Both", conflictBoth})
	bar.Children(func() {
		// Which conflict this is, as the toolbar counts them; not a button.
		badge := ui.Badge(trf("Hunk %d / %d", index+1, len(regions))).Label(trf("Conflict %d of %d", index+1, len(regions)))
		if index == a.conflictState.selected {
			// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			badge.Background(theme.Danger).TextColor(s.Hex("#ffffff"))
		}
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, p := range picks {
			// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
			c.Key(fmt.Sprint("resolve ", index, " ", p.side))
			// TODO(mygo 1.0): .Padding(theme.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(theme.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(theme.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			button := navButtonBase().
				Style(s.Padding(0, theme.Space(1.5)), s.Radius(999), s.Background(theme.Surface), s.BorderWidth(1), s.BorderColor(theme.Accent), s.Cursor(s.CursorPointer)).Label(tr(p.label)).Tooltip(tr(p.label)).Disabled(disabled)
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			clicked := button.Clicked()
			button.Children(func() {
				// TODO(mygo 1.0): .FontSize(max(11, theme.FontSize-3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(theme.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(tr(p.label)).Style(s.FontSize(max(11, theme.FontSize-3)), s.TextColor(theme.Accent), s.SingleLine(true))
			})
			if clicked {
				a.conflictState.selected = index
				a.resolveRegionInBuffer(index, p.side)
				a.conflictResolver.Focus()
			}
		}
	})
}

// resolveAllInBuffer keeps one side of every conflict left in the Result as a
// single edit, so one Undo brings them all back.
func (a *app) resolveAllInBuffer(side conflictSide) {
	if !a.conflictResolverActive() || a.actionBusy {
		return
	}
	buffer := a.conflictView.Buffer
	count := len(conflictResolverRegions(buffer, a.conflictState.markerSize))
	buffer.Transact(func() {
		// The first conflict goes each time, so no index moves under the next.
		for range count {
			if !a.resolveRegionInBuffer(0, side) {
				return
			}
		}
	})
	a.conflictState.selected = 0
}

// confirmResolveAll asks before one side replaces every remaining conflict.
func (a *app) confirmResolveAll(side conflictSide, confirmLabel string) {
	if !a.conflictResolverActive() || a.actionBusy {
		return
	}
	count := len(conflictResolverRegions(a.conflictView.Buffer, a.conflictState.markerSize))
	if count == 0 {
		return
	}
	a.askConfirm(confirmRequest{
		title:        "Resolve all hunks",
		message:      trf("Resolve all %d conflicts in %s the same way?", count, a.conflictState.path),
		detail:       tr("Every conflict that is left takes this side. One Undo brings them all back."),
		confirmLabel: confirmLabel,
		run:          func() { a.resolveAllInBuffer(side) },
	})
}

// conflictResolveAllAction is the All menu of the Resolve group.
func (a *app) conflictResolveAllAction(count int) actionControl {
	reason := a.conflictMutationReason()
	if reason == "" && count == 0 {
		reason = conflictNoMarkersReason()
	}
	return actionControl{
		label: "All hunks", visibleLabel: "All", textOnly: true, keepIcon: true, icon: chevronDownIcon, disabled: reason != "", disabledReason: reason,
		description: "Resolve every remaining conflict the same way, after confirmation",
		menu: []actionControl{
			{label: "Keep HEAD in all hunks", run: func() { a.confirmResolveAll(conflictCurrent, "Keep HEAD") }},
			{label: "Take Incoming in all hunks", run: func() { a.confirmResolveAll(conflictIncoming, "Take Incoming") }},
			{label: "Both in all hunks", run: func() { a.confirmResolveAll(conflictBoth, "Both") }},
		},
	}
}

// conflictViewGroupLabel names the toolbar's tab group: in the resolver the
// tabs choose the version on the left, not a view of the file.
func (a *app) conflictViewGroupLabel() string {
	if a.conflictLeftTabs() {
		return "Left side"
	}
	return "View"
}

// conflictLeftTabs reports whether the Base / HEAD / Incoming tabs choose the
// version on the left of a diff: in the resolver, and for a whole-file
// conflict, which shows the same diff without markers to resolve.
func (a *app) conflictLeftTabs() bool {
	return !a.settings.ConflictResolverOff && !a.conflictReview &&
		(a.conflictResolverActive() || a.conflictSides != nil)
}

// conflictSidesDiff shows a whole-file conflict as the resolver does: the
// version chosen on the left against what the working tree holds, read-only,
// since the buttons above resolve the file as a whole.
func (a *app) conflictSidesDiff(theme *ui.Theme) {
	sides := a.conflictSides
	state := a.conflictResolver
	if state == nil {
		state = &editor.DiffState{Inline: editor.DiffInlineWordAlt, Indicators: editor.DiffNoIndicators}
		a.conflictResolver = state
	}
	title, text := a.conflictResolverOldText()
	path := sides.file.Path
	if state.Old == nil || a.conflictResolverOldTitle != title || a.conflictResolverOldValue != text || a.conflictResolverPath != path {
		state.Old = editor.NewBuffer(text)
		state.Old.SetLanguage(editor.LanguageFor(path))
		a.conflictResolverOldTitle, a.conflictResolverOldValue, a.conflictResolverPath = title, text, path
	}
	state.New = sides.viewState().Buffer
	state.Layout = editor.DiffSplit
	state.Editable = false
	state.LineActions, state.RenderLineActions = nil, nil
	state.Connectors = diffConnectors.Load()
	state.ExpandUnchanged = true
	state.Wrap = a.diffWrap
	state.KeepScrollbars = true
	state.Font = selectedBufferFont(a.settings.BufferFont, a.settings.BufferFontSize)
	state.LineHeight = float32(a.settings.BufferLineHeight)
	ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
		// TODO(mygo 1.0): .Padding(theme.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Gap(8), s.Padding(0, theme.Space(1))).Children(func() {
			// TODO(mygo 1.0): .TextColor(theme.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .FontSize(theme.FontSize - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(tr(title)).Style(s.FontWeight(s.Bold), s.TextColor(theme.TextMuted), s.FontSize(theme.FontSize-1), s.SingleLine(true))
			ui.Spacer().Style(s.Grow(1))
			// TODO(mygo 1.0): .TextColor(theme.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .FontSize(theme.FontSize - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(tr("Result (Working Tree)")).Style(s.FontWeight(s.Bold), s.TextColor(theme.TextMuted), s.FontSize(theme.FontSize-1), s.SingleLine(true))
		})
		a.keyboardPane("conflict-sides", editor.DiffView(state).Grow(1)).Label(tr("Conflict resolver"))
	})
}
