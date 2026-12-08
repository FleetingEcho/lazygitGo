package app

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Conflict/hunk action buttons share one compact presentation preference.
// Keep the values stable: they are persisted in settings.json.
const (
	conflictActionStyleIcons       = "icons"
	conflictActionStyleIconsLabels = "icons+labels"
	conflictActionStyleGuided      = "guided"
)

func normalizeConflictActionStyle(style string) string {
	switch strings.ToLower(strings.TrimSpace(style)) {
	case conflictActionStyleIconsLabels:
		return conflictActionStyleIconsLabels
	case conflictActionStyleGuided:
		return conflictActionStyleGuided
	default:
		return conflictActionStyleIcons
	}
}

func conflictActionStyleChoice(style string) int {
	switch normalizeConflictActionStyle(style) {
	case conflictActionStyleIconsLabels:
		return 1
	case conflictActionStyleGuided:
		return 2
	default:
		return 0
	}
}

func conflictActionStyleForChoice(choice int) string {
	switch choice {
	case 1:
		return conflictActionStyleIconsLabels
	case 2:
		return conflictActionStyleGuided
	default:
		return conflictActionStyleIcons
	}
}

// actionControl is the complete discoverability contract for one conflict or
// hunk action. Both presentations use the same accessible label and Tooltip;
// disabledReason explains why an action cannot run instead of only dimming it.
type actionControl struct {
	label          string
	visibleLabel   string // optional compact visual text; label stays accessible
	shortcut       string
	description    string
	tooltip        string // optional complete tooltip used by existing iconButton callers
	icon           *ui.SVG
	disabled       bool
	disabledReason string
	run            func()
	menu           []actionControl
	primary        bool
	textOnly       bool
	// keepIcon shows the icon beside the text of a textOnly action.
	keepIcon bool
	// small draws the button a size down, as the conflict toolbar's are.
	small bool
}

func (action actionControl) localizedTooltip() string {
	base := action.tooltip
	if base == "" {
		base = action.label
	}
	parts := []string{tr(base)}
	if action.shortcut != "" {
		parts = append(parts, action.shortcut)
	}
	if action.description != "" {
		parts = append(parts, tr(action.description))
	}
	if action.disabled && action.disabledReason != "" {
		parts = append(parts, tr(action.disabledReason))
	}
	return strings.Join(parts, " · ")
}

// renderActionControl is the single MyGo button path used by compact icons,
// icons with labels, and the primary text action. A disabled MyGo button does
// not hover, so its wrapper owns the same Tooltip without taking input.
func renderActionControl(action actionControl, showLabel bool) {
	c := ui.Current()
	tooltip := action.localizedTooltip()
	visibleLabel := action.label
	if action.visibleLabel != "" {
		visibleLabel = action.visibleLabel
	}
	showIcon := action.icon != nil && (!action.textOnly || action.keepIcon)
	if action.textOnly {
		showLabel = true
	}
	render := func() {
		var button ui.Element
		if action.primary {
			button = navPrimaryButton("")
		} else {
			button = navButton("")
		}
		switch {
		case showLabel && action.small:
			button = smallTextButton(button)
			if showIcon {
				// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
				button = button.Gap(5)
			}
		case showLabel:
			button = compactTextButton(button)
			if showIcon {
				// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
				button = button.Gap(6)
			}
		case action.small:
			button = smallIconButton(button)
		default:
			button = compactIconButton(button)
		}
		button.Label(tr(action.label)).Tooltip(tooltip).Disabled(action.disabled)
		if len(action.menu) > 0 {
			button.PopoverMenuButton(func(m *ui.Menu) {
				for _, item := range action.menu {
					menuItem := m.Item(tr(item.label)).Disabled(item.disabled)
					if item.disabled && item.disabledReason != "" {
						menuItem.Trailing(tr(item.disabledReason))
					}
					if menuItem.Chosen() && item.run != nil {
						item.run()
						// TODO(mygo 1.0): c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)
						c.Invalidate()
					}
				}
			})
		}
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		clicked := button.Clicked()
		button.Children(func() {
			if showIcon {
				size := float32(14)
				if action.small {
					size = 12
				}
				ui.Icon(action.icon).Style(s.FontSize(size))
			}
			if showLabel {
				text := ui.Text(tr(visibleLabel)).Style(s.SingleLine(true))
				if action.small {
					// TODO(mygo 1.0): .FontSize is an attribute now: put s.FontSize(…) in the element's Style, given a signal or a function of the state
					text.FontSize(c.Theme().FontSize - 1)
				}
			}
		})
		if len(action.menu) == 0 && clicked && !action.disabled && action.run != nil {
			action.run()
		}
	}
	if action.disabled {
		ui.Row().Tooltip(tooltip).Children(render)
		return
	}
	render()
}

// conflictActionButton applies the user's action-style preference. Primary
// text actions, such as Mark resolved, retain their established appearance.
func (a *app) conflictActionButton(action actionControl) {
	style := normalizeConflictActionStyle(a.settings.ConflictActionStyle)
	a.conflictActionButtonWithLabels(action,
		style == conflictActionStyleIconsLabels || style == conflictActionStyleGuided)
}

func (a *app) conflictActionButtonWithLabels(action actionControl, showLabel bool) {
	c := ui.Current()
	action.small = action.small || a.smallToolbarActions
	if action.run != nil {
		run := action.run
		action.run = func() {
			run()
			// TODO(mygo 1.0): c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)
			c.Invalidate()
		}
	}
	renderActionControl(action, showLabel)
}

// conflictActionToolbar lays out an ordinary hunk-action group. It must not
// infer the group's room from the window: Changes can place it in either a
// wide or narrow splitter child. The conflict resolver adds its own measured
// group layout below, while this shared path retains the established wrap.
func (a *app) conflictActionToolbar(label string, actions []actionControl) {
	ui.Row().Style(s.MinWidth(0), s.MaxWidth(s.Percent(100)), s.Align(s.Center), s.Gap(6), s.Wrap(true)).Label(tr(label)).Children(func() {
		for _, action := range actions {
			a.conflictActionButton(action)
		}
	})
}

// conflictCompactActionGroup is one indivisible unit in the measured narrow
// conflict toolbar. The group button keeps Hunk / View / Apply visible while
// its Popover supplies the same labels and unavailable reasons as the full
// controls. Frequently used Apply choices remain direct icon buttons beside
// it; the user's label preference therefore never removes their tooltips.
func (a *app) conflictCompactActionGroup(label string, icon *ui.SVG,
	menu, direct []actionControl, showGroupLabel bool,
) {
	ui.Row().Style(s.MinWidth(0), s.Align(s.Center), s.Gap(6)).Label(tr(label) + " group").Children(func() {
		if len(menu) > 0 {
			renderActionControl(actionControl{
				label: label, visibleLabel: label, icon: icon, small: a.smallToolbarActions,
				description: "Show this action group with labels and unavailable reasons", menu: menu,
			}, showGroupLabel)
		} else if showGroupLabel {
			ui.Text(tr(label)).Style(s.SingleLine(true))
		}
		for _, action := range direct {
			a.conflictActionButtonWithLabels(action, false)
		}
	})
}

// paneLayoutState schedules a frame after the parent splitter has committed
// a new size. Element.Bounds is deliberately the previous frame's geometry,
// so the measured pane itself chooses the layout; window and splitter values
// only detect when another measurement is needed.
type paneLayoutState struct {
	ready                       bool
	paneWidth, windowWidth      float32
	fileWidth, navWidth         float32
	fileCollapsed, navCollapsed bool
}

const (
	conflictCompactPaneWidth = float32(600)
	conflictTinyPaneWidth    = float32(240)
)

func (a *app) measuredPaneWidth(element ui.Element) float32 {
	c := ui.Current()
	paneWidth := element.Bounds().W
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	windowWidth, _ := c.Size()
	// TODO(mygo 1.0): ui.Local is gone: make the state in the component with ui.NewSignal, and clean up with ui.OnCleanup
	state := ui.Local(element, paneLayoutState{}, func() paneLayoutState { return paneLayoutState{} })
	measurementChanged := !state.ready || state.paneWidth != paneWidth ||
		state.windowWidth != windowWidth || state.fileWidth != a.filePaneWidth ||
		state.navWidth != a.navPaneWidth || state.fileCollapsed != a.filePaneCollapsed ||
		state.navCollapsed != a.navPaneCollapsed
	if measurementChanged {
		// A bounded, changed-only redraw is what makes resize and splitter input
		// settle immediately instead of leaving the previous mode on screen.
		// TODO(mygo 1.0): c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)
		c.Invalidate()
		state.ready = true
		state.paneWidth = paneWidth
		state.windowWidth = windowWidth
		state.fileWidth = a.filePaneWidth
		state.navWidth = a.navPaneWidth
		state.fileCollapsed = a.filePaneCollapsed
		state.navCollapsed = a.navPaneCollapsed
	}
	return paneWidth
}

func (a *app) measuredActionGroupWidth(row ui.Element) float32 {
	return a.measuredPaneWidth(row)
}

func (a *app) conflictToolbarRow() (ui.Element, bool, bool) {
	c := ui.Current()
	theme := c.Theme()
	// The toolbar is a card of its own, so it reads as one control strip above
	// the file rather than loose buttons.
	row := ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center), s.Gap(22), s.Wrap(true), s.Padding(10, 12), s.Background(s.Palette.
		Surface), s.BorderWidth(1), s.BorderColor(s.Palette.
		Border), s.Radius(theme.Radius+2)).Label(tr("Conflict toolbar"))

	paneWidth := a.measuredActionGroupWidth(row)
	compact := paneWidth <= 0 || paneWidth < conflictCompactPaneWidth
	tiny := paneWidth <= 0 || paneWidth < conflictTinyPaneWidth
	if compact {
		// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
		row.Gap(8)
	}
	return row, compact, tiny
}

// conflictCompactApplyGroup is the Resolve group of a narrow toolbar. The
// choices people make most (keep the current side, keep the incoming side, take
// the last pick back) are buttons that name themselves; only the rarer ones
// wait behind a "More" menu. When even the labels do not fit, every action is
// an icon and the menu holds them all with their descriptions.
func (a *app) conflictCompactApplyGroup(actions []actionControl, tiny bool) {
	if tiny {
		a.conflictCompactActionGroup("Resolve", applyFileIcon, actions, nil, false)
		return
	}
	var direct, overflow []actionControl
	for _, action := range actions {
		switch action.label {
		case "Use current", "Use incoming", "Undo resolution":
			direct = append(direct, action)
		default:
			overflow = append(overflow, action)
		}
	}
	ui.Row().Style(s.MinWidth(0), s.Align(s.Center), s.Gap(6)).Label(tr("Resolve") + " group").Children(func() {
		for _, action := range direct {
			// The revert stays an icon: its tooltip and the confirmation it
			// opens say what it does, and it keeps the row short.
			a.conflictActionButtonWithLabels(action, action.label != "Undo resolution")
		}
		if len(overflow) > 0 {
			renderActionControl(actionControl{
				label: "More conflict actions", visibleLabel: "More", icon: moreIcon, small: a.smallToolbarActions,
				description: "Show the other ways to resolve this conflict", menu: overflow,
			}, false)
		}
	})
}

// conflictMutationReason applies to Result mutations, not to immutable stage
// buffers or navigation. Keeping it separate makes every disabled action
// explain the actual state rather than claiming that a hunk does not exist.
func (a *app) conflictMutationReason() string {
	if a.actionBusy {
		return "Wait for the current Git action to finish."
	}
	if a.conflictStageTab != 3 && !a.conflictLeftTabs() {
		return "Switch to Result to change the conflict."
	}
	return ""
}

func conflictNoMarkersReason() string {
	return "There are no conflict markers left to resolve."
}

// conflictRevertAction takes the last resolved hunk back to its conflict. It is
// disabled, with the reason, while nothing has been resolved yet.
func (a *app) conflictRevertAction(state *conflictState) actionControl {
	reason := a.conflictMutationReason()
	if reason == "" && len(state.undo) == 0 && !a.conflictResolverCanUndo() {
		reason = "No resolved hunk to revert yet."
	}
	if a.conflictResolverActive() {
		return actionControl{
			label: "Undo", shortcut: "Ctrl/Cmd+Z or Alt+Z", description: "Undo the last step and go back to the previous one", icon: undoIcon,
			disabled: reason != "", disabledReason: reason, run: a.confirmUndoConflictResolution,
		}
	}
	return actionControl{
		label: "Undo resolution", shortcut: "Ctrl/Cmd+Z or Alt+Z", description: "Undo the last conflict resolution without changing the index", icon: revertIcon,
		disabled: reason != "", disabledReason: reason, run: a.confirmUndoConflictResolution,
	}
}

// conflictResetAction puts the file back to the conflict as first opened. It
// asks first, and stays available however many picks and edits came before.
func (a *app) conflictResetAction(state *conflictState) actionControl {
	reason := a.conflictMutationReason()
	if reason == "" && state.isInitial() && !(a.conflictResolverActive() && a.conflictView.Buffer.CanUndo()) {
		reason = "Result already matches the initial conflict."
	}
	return actionControl{
		label: "Reset", description: "Discard every pick and edit and return to the conflict as first opened", icon: conflictResetIcon,
		disabled: reason != "", disabledReason: reason, run: a.confirmRestoreInitialConflict,
	}
}

func (a *app) inlineConflictApplyActions(state *conflictState, region conflictRegion, hasRegion bool) []actionControl {
	resolveReason := a.conflictMutationReason()
	if resolveReason == "" && len(state.regions) == 0 {
		resolveReason = conflictNoMarkersReason()
	}
	resolveDisabled := resolveReason != ""
	actions := []actionControl{
		{label: "Use current", shortcut: "Alt+1", description: "Keep the current side's hunk", icon: useCurrentIcon,
			disabled: resolveDisabled, disabledReason: resolveReason, run: func() { a.resolveConflictSide(conflictCurrent) }},
	}
	if hasRegion && region.hasBase() {
		actions = append(actions, actionControl{label: "Use base", shortcut: "Alt+2", description: "Keep the common ancestor's hunk", icon: historyIcon,
			disabled: resolveDisabled, disabledReason: resolveReason, run: func() { a.resolveConflictSide(conflictBase) }})
	}
	actions = append(actions,
		actionControl{label: "Use incoming", shortcut: "Alt+3", description: "Keep the incoming side's hunk", icon: useIncomingIcon,
			disabled: resolveDisabled, disabledReason: resolveReason, run: func() { a.resolveConflictSide(conflictIncoming) }},
		actionControl{label: "Use both", shortcut: "Alt+4", description: "Keep the hunks of both sides, without the ancestor", icon: diffSplitIcon,
			disabled: resolveDisabled, disabledReason: resolveReason, run: func() { a.resolveConflictSide(conflictBoth) }},
	)
	if !a.conflictResolverActive() {
		// The resolver keeps Reset apart, beside Mark resolved.
		actions = append(actions, a.conflictResetAction(state))
	}
	// Undo takes a slot only once a resolution actually exists; the narrow
	// toolbar, which wraps, shows it from the start (see conflictRevertAction).
	if a.conflictResolverActive() {
		actions = append(actions, a.conflictResolveAllAction(len(state.regions)))
	}
	if len(state.undo) > 0 || a.conflictResolverActive() {
		actions = append(actions, a.conflictRevertAction(state))
	}
	if a.conflictResolverActive() {
		// The resolver's buttons read as text, in the words of the buttons on
		// the conflicts themselves, so the toolbar and the diff agree.
		names := map[string]string{
			"Use current": "Keep HEAD", "Use base": "Keep Base", "Use incoming": "Take Incoming", "Use both": "Both",
		}
		for i := range actions {
			if name, ok := names[actions[i].label]; ok {
				actions[i].visibleLabel, actions[i].textOnly = name, true
			}
		}
	}
	return actions
}
