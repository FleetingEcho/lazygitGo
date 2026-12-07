package app

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
type cockpitUIState struct {
	scroll ui.ScrollState
	// tileInRow says the card being built shares a row with another, so it takes
	// an equal share of the width; otherwise it fills the width of its column.
	tileInRow bool
	// tileGrow is the share of a row the card being built takes, 1 when unset.
	tileGrow float32
	// tileFit says a card stacked on its own is as high as its content, instead
	// of taking an equal share of the column's height.
	tileFit bool
	// width is the Overview's measured width, so charts can size their bars to it.
	width float32
	// contributors is the history statistics the Overview's Contributors card
	// shows, read in the background when the Overview is entered.
	contributors cockpitContributors
	// insights are the heat map, language and branch health views.
	insights cockpitInsights
	// commitBranch is the branch the Commit history card shows.
	commitBranch cockpitCommitBranch
	// workPie shows the Working tree card as a pie chart instead of bars.
	workPie bool
	// collab is the branch the Collaboration card is about.
	collab cockpitCollab
}

// cockpitCollab is the Collaboration card's own branch: the one checked out
// until the user picks another, whatever the other cards show.
type cockpitCollab struct {
	branch  string
	chosen  bool
	input   string
	editing bool
}

// contributorSummarySession is the optional capability behind the card;
// sessions without it leave the card out. An empty branch is every branch.
type contributorSummarySession interface {
	ContributorSummary(ctx context.Context, branch string) (repository.ContributorSummary, error)
}

// contributorSinceSession reads only the commits since a time, which keeps the
// Overview quick on a huge history; sessions without it read everything.
type contributorSinceSession interface {
	ContributorSummarySince(ctx context.Context, branch string, since int64) (repository.ContributorSummary, error)
}

// readContributorSummary reads the history since a Unix time (0 for all of it),
// as narrowly as the session allows.
func readContributorSummary(ctx context.Context, session contributorSummarySession, branch string, since int64) (repository.ContributorSummary, error) {
	if narrow, ok := session.(contributorSinceSession); ok {
		return narrow.ContributorSummarySince(ctx, branch, since)
	}
	return session.ContributorSummary(ctx, branch)
}

// contributorReadSince is the Unix time the Overview's read of a period starts
// at: twice the period back, so the period before it can be compared. All time
// reads everything.
func contributorReadSince(period int, now time.Time) int64 {
	if period < 0 || period >= len(contributorRanges) || contributorRanges[period].days == 0 {
		return 0
	}
	return now.AddDate(0, 0, -2*contributorRanges[period].days).Unix()
}

// syncCockpitBranch makes the Overview follow the checked-out branch until the
// user picks another one in the branch menu.
func (a *app) syncCockpitBranch() {
	state := &a.cockpit.contributors
	if state.branchChosen {
		return
	}
	// While the branches are still being read there is no checked-out branch to
	// follow, and an empty name would mean "every branch": keep what was chosen.
	if len(a.snapshot.Branches) == 0 {
		return
	}
	current := a.currentBranchName()
	label := ""
	if current != "" {
		label = current + " (" + tr("current") + ")"
	}
	// Only another branch resets the read. The picker's text is just a label
	// the user may have edited, so a different label alone never does.
	if state.branch != current {
		state.branch = current
		state.loading, state.loaded = false, false
		state.token++
	}
	state.branchInput = label
}

type contributorCacheEntry struct {
	summary    repository.ContributorSummary
	generation uint64
	loadedAt   time.Time
}

type cockpitContributors struct {
	loading     bool
	loaded      bool
	unavailable bool
	err         string
	summary     repository.ContributorSummary
	// period is the chosen range and stats the history counted for it.
	period int
	stats  contributorRangeStats
	// branch is the branch whose history is counted, "" for every branch;
	// branchInput is the text of the branch picker.
	branch      string
	branchInput string
	// cardBranchInput is the text of the Contributors card's own picker, which
	// follows branchInput the way the Commit activity card's does.
	cardBranchInput   string
	cardBranchEditing bool
	// branchChosen is set once the user picks a branch; until then the Overview
	// follows the checked-out one. windowed says the read holds only the
	// recent part of the history.
	branchChosen bool
	windowed     bool
	// cache keeps each branch's read for a while, so going back to a branch is
	// instant.
	cache      map[string]contributorCacheEntry
	generation uint64
	loadedAt   time.Time
	token      uint64
}

// cockpitContributorsMaxAge is how long a read of the history is reused when
// the Overview is entered again.
const cockpitContributorsMaxAge = 2 * time.Minute

// loadCockpitContributors counts the contributors of the chosen branch: from
// the cache when a recent read is held, otherwise from Git in the background.
func (a *app) loadCockpitContributors() {
	state := &a.cockpit.contributors
	if a.session == nil {
		return
	}
	a.syncCockpitBranch()
	if state.loading {
		return
	}
	session, ok := a.session.(contributorSummarySession)
	if !ok {
		state.unavailable = true
		return
	}
	state.unavailable = false
	branch := state.branch
	now := time.Now()
	since := contributorReadSince(state.period, now)
	key := contributorCacheKey(branch, state.period)
	state.windowed = since > 0
	if entry, ok := state.cache[key]; ok && entry.generation == a.generation && time.Since(entry.loadedAt) < cockpitContributorsMaxAge {
		if !state.loaded || state.summary.TotalCommits != entry.summary.TotalCommits || state.generation != entry.generation {
			state.summary, state.loaded, state.generation, state.loadedAt = entry.summary, true, entry.generation, entry.loadedAt
		}
		state.err = ""
		a.recomputeContributorStats()
		return
	}
	state.loading, state.loaded = true, false
	state.token++
	token := state.token
	generation := a.generation
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		summary, err := readContributorSummary(ctx, session, branch, since)
		a.update(func() {
			current := &a.cockpit.contributors
			if generation != a.generation || current.token != token {
				return
			}
			current.loading = false
			if err != nil {
				current.err = safeError(err)
				return
			}
			current.err = ""
			if current.cache == nil {
				current.cache = map[string]contributorCacheEntry{}
			}
			now := time.Now()
			current.cache[key] = contributorCacheEntry{summary: summary, generation: generation, loadedAt: now}
			current.summary, current.loaded = summary, true
			current.generation, current.loadedAt = generation, now
			a.recomputeContributorStats()
		})
	}()
}

// selectContributorBranch counts another branch's history ("" is every
// branch). A read of the previous branch still in flight is dropped.
func (a *app) selectContributorBranch(branch, label string) {
	state := &a.cockpit.contributors
	if state.branch == branch && state.branchInput == label {
		return
	}
	state.branch, state.branchInput = branch, label
	state.branchChosen = true
	state.loading = false
	state.token++
	state.loaded = false
	a.loadCockpitContributors()
}

// contributorBranchChoices are the branches the picker offers: every branch,
// the current one, then the other local branches and the remote ones.
func (a *app) contributorBranchChoices() []contributorBranchChoice {
	choices := []contributorBranchChoice{{label: tr("All branches")}}
	current := a.currentBranchName()
	if current != "" {
		choices = append(choices, contributorBranchChoice{branch: current, label: current + " (" + tr("current") + ")"})
	}
	for _, branch := range a.snapshot.Branches {
		if branch.Name == current {
			continue
		}
		choices = append(choices, contributorBranchChoice{branch: branch.Name, label: branchDisplay(branch)})
	}
	for _, remote := range a.snapshot.Remotes {
		for _, branch := range remote.Branches {
			name := remote.Name + "/" + branch.Name
			choices = append(choices, contributorBranchChoice{branch: name, label: name})
		}
	}
	return choices
}

func flatGap(flat bool) float32 {
	if flat {
		return 2
	}
	return 6
}

func flatIcon(flat bool) float32 {
	if flat {
		return 15
	}
	return 13
}

type contributorBranchChoice struct {
	branch string
	label  string
}

const contributorBranchChoiceLimit = 60

// contributorBranchPickerWidth sizes the branch input to the branch name it
// holds, within bounds, so a long name is readable.
func contributorBranchPickerWidth(text string) float32 {
	c := ui.Current()
	width := float32(len([]rune(text)))*c.Theme().FontSize*0.58 + 40
	return min(max(width, 150), 420)
}

// contributorBranchPicker is the searchable branch menu of the contributor
// views. A repository with hundreds of branches shows the first matches and
// says how many more there are.
func (a *app) contributorBranchPicker(width float32) {
	a.branchPicker(width, &a.cockpit.contributors.branchInput, nil, false)
}

// cockpitBranchPicker is the Contributors card's branch menu in the quiet
// header style.
func (a *app) cockpitBranchPicker(input *string, editing *bool) {
	a.cockpitFlatPicker(branchPickerSpec{
		input: input, editing: editing, shown: a.cockpit.contributors.branchInput,
		label: tr("Branch for contributors"), placeholder: tr("All branches"),
		choices: a.contributorBranchChoices, choose: a.selectContributorBranch,
	})
}

// branchPickerSpec describes one branch menu: what it shows, the branches it
// offers and what choosing one does. Each card has its own, so choosing in one
// never moves another.
type branchPickerSpec struct {
	width       float32
	input       *string
	editing     *bool
	shown       string
	flat        bool
	label       string
	placeholder string
	choices     func() []contributorBranchChoice
	choose      func(branch, label string)
}

// branchPicker is the contributor views' picker, over the shared contributor
// branch.
func (a *app) branchPicker(width float32, input *string, editing *bool, flat bool) {
	a.branchPickerWith(branchPickerSpec{
		width: width, input: input, editing: editing, shown: a.cockpit.contributors.branchInput, flat: flat,
		label: tr("Branch for contributors"), placeholder: tr("All branches"),
		choices: a.contributorBranchChoices, choose: a.selectContributorBranch,
	})
}

// cockpitFlatPicker is a card header's quiet branch menu: the icon and the
// name, sized to the name, with the filtered menu opening below.
func (a *app) cockpitFlatPicker(spec branchPickerSpec) {
	c := ui.Current()
	text := spec.shown
	if text == "" {
		text = spec.placeholder
	}
	spec.width = min(max(float32(len([]rune(text)))*c.Theme().FontSize*0.5+22, 64), 320)
	spec.flat = true
	a.branchPickerWith(spec)
}

// branchPickerWith draws the branch menu over spec.input. A second picker on
// the page keeps a text of its own, since two menus cannot share one; it shows
// spec.shown except while its owner is typing a filter, whose state editing
// holds from frame to frame. flat drops the pill for the card-header style.
func (a *app) branchPickerWith(spec branchPickerSpec) {
	c := ui.Current()
	theme := c.Theme()
	input, editing, flat, width := spec.input, spec.editing, spec.flat, spec.width
	if editing != nil && !*editing {
		*input = spec.shown
	}
	// TODO(mygo 1.0): .Gap(flatGap(flat)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Align(style.Center), style.Gap(flatGap(flat)), style.NoShrink(true)).Children(func() {
		// TODO(mygo 1.0): .FontSize(flatIcon(flat)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(branchIcon).Style(style.FontSize(flatIcon(flat)), style.TextColor(style.Palette.TextMuted))
		combo := ui.ComboboxBase(input)
		if editing != nil {
			*editing = combo.Filtering()
		}
		if flat {
			// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .FontSize is an attribute now: put s.FontSize(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
			combo.Input.Width(width).Padding(4, 6).Background(style.RGBA(0, 0, 0, 0)).Border(0, style.RGBA(0, 0, 0, 0)).
				Radius(theme.Radius).FontSize(theme.FontSize - 1).TextColor(style.Palette.TextMuted).
				Label(spec.label).Placeholder(spec.placeholder)
		} else {
			// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
			combo.Input.Width(width).Padding(3, 10).Background(style.Palette.Surface).Border(1, style.Palette.Border).
				Radius(999).Label(spec.label).Placeholder(spec.placeholder)
		}
		combo.Popup(func(panel ui.Element) {
			// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
			panel.Padding(4).Background(style.Palette.Surface).Border(1, style.Palette.Border).Radius(theme.Radius)
			needle := ""
			if combo.Filtering() {
				needle = strings.ToLower(strings.TrimSpace(*input))
			}
			var matches []contributorBranchChoice
			for _, choice := range spec.choices() {
				if needle == "" || strings.Contains(strings.ToLower(choice.label), needle) {
					matches = append(matches, choice)
				}
			}
			shown := matches
			if len(shown) > contributorBranchChoiceLimit {
				shown = shown[:contributorBranchChoiceLimit]
			}
			filterPopupList(theme, func() {
				if len(matches) == 0 {
					ui.Row().Style(style.Padding(7, 10)).Children(func() {
						ui.Text(tr("No branches match")).Style(style.TextColor(style.Palette.TextMuted))
					})
					return
				}
				for _, choice := range shown {
					// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
					item := combo.Item(choice.branch+"\x00"+choice.label).Padding(7, 10)
					if item.Highlighted() {
						item.Background(style.Palette.SurfaceHover)
					}
					item.Children(func() {
						ui.Text(choice.label).Style(style.SingleLine(true)).Tooltip(choice.label)
					})
				}
				if len(matches) > len(shown) {
					ui.Row().Style(style.Padding(7, 10)).Children(func() {
						ui.Text(trf("%d more — type to narrow the list", len(matches)-len(shown))).
							Style(style.TextColor(style.Palette.TextMuted), style.FontSize(theme.FontSize-1))
					})
				}
			})
		})
		// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
		if value, ok := combo.Chosen(); ok {
			branch, label, _ := strings.Cut(value, "\x00")
			if branch == "" {
				label = ""
			}
			spec.choose(branch, label)
		}
	})
}

func (a *app) cockpitInput() cockpitInput {
	reviewed, reviewTotal := a.reviewProgress()
	input := cockpitInput{
		Snapshot: a.snapshot, DetailsLoading: a.repositoryDetailsLoading,
		Crash: a.crash, ActionError: a.actionError, CommandFailure: a.actionError,
		Reviewed: reviewed, ReviewTotal: reviewTotal, ReviewLoading: a.review.loading,
		Agents: agentTaskClones(a.agents.tasks), AgentsLoading: a.agents.loading,
		AgentsError: a.agents.err, Remote: a.location.IsRemote(),
		Indexing: a.code.filesLoading || a.code.searchRunning,
	}
	input.AgentsLoaded = a.agents.loadedRepo != "" && a.agents.loadedRepo == a.agentRepositoryID()
	input.DirtyEditors = len(a.dirtyCodePaths())
	if a.fileEditState != nil && a.fileEditState.Buffer != nil && a.fileEditState.Buffer.Modified() {
		input.DirtyEditors++
	}
	if a.conflictView != nil && a.conflictView.Buffer != nil && a.conflictView.Buffer.Modified() {
		input.DirtyEditors++
	}
	input.LSPBusy = a.lsp.goStarting
	for _, server := range a.lsp.additional {
		if server != nil && (server.starting || server.analyzing) {
			input.LSPBusy = true
			break
		}
	}
	if activity, ok := a.activityInput(); ok {
		input.Transfers = activity.Transfers
		input.Recent = (activityFeed{}).Project(activityInputs{Apps: []activityAppInput{activity}}, activityQuery{Limit: 5})
	}
	return input
}

func (a *app) cockpitSummary() cockpitSummary {
	return buildCockpitSummary(a.cockpitInput())
}

func (s *shell) commandStateFor(id commandID) commandState {
	ctx := s.commandContext()
	for _, spec := range s.catalogFor(ctx).specs {
		if spec.ID != id {
			continue
		}
		state := commandState{Visible: true, Enabled: true}
		if spec.Resolve != nil {
			state = spec.Resolve(ctx)
		}
		state.DisabledReason = tr(state.DisabledReason)
		return state
	}
	return commandState{DisabledReason: tr("Command is unavailable")}
}

func (a *app) runCockpitCommand(id commandID) {
	if a.invokeCommand == nil {
		return
	}
	if result := a.invokeCommand(id); !result.Accepted() && result.Reason != "" {
		a.notify("warning", "Command unavailable", result.Reason)
	}
}

func cockpitCommandIcon(id commandID) *ui.SVG {
	switch id {
	case commandOpenFetch:
		return fetchIcon
	case commandOpenPull:
		return pullIcon
	case commandOpenPush:
		return pushIcon
	case commandOpenRefresh:
		return refreshIcon
	case commandOpenLog:
		return logIcon
	case commandCommitStaged:
		return commitIcon
	case commandContinue:
		return continueIcon
	case commandOpenRecovery:
		return historyIcon
	case commandOpenAgents:
		return appIcon
	case commandOpenChanges, commandOpenCockpit:
		return folderIcon
	default:
		return openRepoIcon
	}
}

// cockpitCommandButton resolves availability for this exact frame and invokes
// by stable ID, so cards and the palette share both reasons and execution.
func (a *app) cockpitCommandButton(id commandID, label string, primary bool) {
	state := commandState{Visible: true, Enabled: true}
	if a.resolveCommand != nil {
		state = a.resolveCommand(id)
	}
	if !state.Visible {
		return
	}
	tooltip := tr(label)
	var button ui.Element
	if primary {
		button = navPrimaryButton("")
	} else {
		button = navButton("")
	}
	// A compact icon: the name is in the tooltip and the accessible label.
	button = compactIconButton(button).Label(tr(label)).Disabled(!state.Enabled)
	if state.DisabledReason != "" {
		button = button.Tooltip(tooltip + " · " + state.DisabledReason)
	} else {
		button = button.Tooltip(tooltip)
	}
	button.Children(func() {
		ui.Icon(cockpitCommandIcon(id)).Style(style.FontSize(14))
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	if button.Clicked() && state.Enabled {
		a.runCockpitCommand(id)
	}
}

func cockpitSeverityLabel(severity attentionSeverity) string {
	switch severity {
	case attentionSeverityError:
		return tr("Error")
	case attentionSeverityWarning:
		return tr("Attention")
	case attentionSeveritySuccess:
		return tr("Ready")
	default:
		return tr("Info")
	}
}

func cockpitSeverityColor(theme *ui.Theme, severity attentionSeverity) style.Color {
	switch severity {
	case attentionSeverityError:
		return theme.Danger
	case attentionSeverityWarning:
		return theme.Warning
	case attentionSeveritySuccess:
		return theme.Success
	}
	return theme.Accent
}

func cockpitSeverityGlyph(severity attentionSeverity) *ui.SVG {
	switch severity {
	case attentionSeverityError, attentionSeverityWarning:
		return conflictIcon
	case attentionSeveritySuccess:
		return commandSuccessIcon
	}
	return infoIcon
}

// cockpitChip is a small rounded label: a status the eye can read in passing.
func cockpitChip(text string, color style.Color, icon *ui.SVG) {
	cockpitChipTip(text, "", color, icon)
}

// cockpitChipTip is a chip that explains itself on hover when tip is not empty.
func cockpitChipTip(text, tip string, color style.Color, icon *ui.SVG) {
	c := ui.Current()
	theme := c.Theme()
	// TODO(mygo 1.0): .Background(color.Alpha(0.14)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	chip := ui.Row().Style(style.Align(style.Center), style.Gap(5), style.Padding(2, 9), style.Radius(999), style.NoShrink(true), style.Background(color.Alpha(0.14)))
	if tip != "" {
		chip.Tooltip(tip)
	}
	chip.Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if icon != nil {
			ui.Icon(icon).Style(style.FontSize(12), style.TextColor(color))
		}
		ui.Text(text).Style(style.FontSize(theme.FontSize-1), style.TextColor(color), style.SingleLine(true))
	})
}

// cockpitChipButton is a chip that can be pressed; it reports the press.
func cockpitChipButton(text string, color style.Color) bool {
	c := ui.Current()
	theme := c.Theme()
	// TODO(mygo 1.0): .Background(color.Alpha(0.14)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	chip := navButtonBase().Style(style.Align(style.Center), style.Gap(5), style.Padding(2, 9), style.Radius(999), style.NoShrink(true), style.Background(color.Alpha(0.14))).Label(text)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if chip.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		chip.Background(color.Alpha(0.24))
	}
	chip.Children(func() {
		ui.Text(text).Style(style.FontSize(theme.FontSize-1), style.TextColor(color), style.SingleLine(true))
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	return chip.Clicked()
}

func (a *app) cockpitView() {
	c := ui.Current()
	if a.editorOnlyWorkspace() {
		return
	}
	summary := a.cockpitSummary()
	root := ui.Column().Style(style.Grow(1), style.Width(style.Fill), style.MinWidth(0))
	width := a.measuredActionGroupWidth(root)
	a.cockpit.width = width
	root.Children(func() {
		a.cockpitHeatDayModal()
		scroll := ui.ScrollView().Style(style.Grow(1)).TrackScroll(&a.cockpit.scroll).Focusable().Label(tr("Overview"))
		viewportHeight := scroll.LayoutBounds().H
		// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
		_, windowHeight := c.Size()
		// Scroll measures its content without a height constraint. Use the
		// committed viewport as a minimum, so short pages grow and tall ones scroll.
		size := [2]float32{viewportHeight, windowHeight}
		// TODO(mygo 1.0): ui.Local is gone: make the state in the component with ui.NewSignal, and clean up with ui.OnCleanup
		lastSize := ui.Local(scroll, [2]float32{}, func() [2]float32 { return [2]float32{-1, -1} })
		if *lastSize != size {
			*lastSize = size
			// TODO(mygo 1.0): c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)
			c.Invalidate()
		}
		scroll.Children(func() {
			// TODO(mygo 1.0): .MinHeight(viewportHeight) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.MinHeight(viewportHeight), style.Padding(0, 2, 0, 2)).Children(func() {
				a.cockpit.tileInRow = false
				a.cockpitContributorsCard(width >= 760)
				// Commit activity and the languages share a row when it is wide.
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if width >= 1100 && (a.cockpitHeatmapVisible() || !a.cockpit.insights.langUnavailable) {
					a.cockpit.tileInRow, a.cockpit.tileGrow = true, 2
					// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
					c.Key("cockpit-activity-row")
					ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.MinHeight(cockpitActivityRowMinHeight), style.Grow(1), style.NoShrink(true), style.Align(style.Stretch)).Children(func() {
						a.cockpitHeatmapCard(width * 2 / 3)
						a.cockpit.tileGrow = 1
						a.cockpitLanguagesCard()
					})
					a.cockpit.tileGrow = 0
				} else {
					// Stacked, each is as high as its content: an equal share of the
					// height would squeeze the grid into the card's title.
					a.cockpit.tileInRow, a.cockpit.tileFit = false, true
					a.cockpitHeatmapCard(width)
					a.cockpitLanguagesCard()
					a.cockpit.tileFit = false
				}
				a.cockpit.tileInRow = width >= 760
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if a.cockpit.tileInRow {
					c.Key("cockpit-status-grid")
					ui.Box().Style(style.Width(style.Fill), style.MinWidth(0), style.Grow(2), style.NoShrink(true), style.Columns(style.Repeat(1, style.Fr(1))), style.Rows(style.Repeat(2, style.Fr(1)))).Children(func() {
						c.Key("cockpit-insight-row")
						ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Align(style.Stretch)).Children(func() {
							a.cockpitWorkingTreeCard(summary)
							a.cockpitCommitHistoryCard(summary)
						})
						c.Key("cockpit-status-row")
						ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Align(style.Stretch)).Children(func() {
							a.cockpitBranchHealthCard()
							a.cockpitCollaborationCard(summary)
						})
					})
				} else {
					a.cockpitWorkingTreeCard(summary)
					a.cockpitCommitHistoryCard(summary)
					a.cockpitBranchHealthCard()
					a.cockpitCollaborationCard(summary)
				}
				a.cockpit.tileInRow = false
				a.cockpitRecentCard(summary)
			})
		})
	})
}

// cockpitCard is one status tile: a tinted icon and title, then its content.
// Tiles in a row share its width and height.
func (a *app) cockpitCard(id, title string, icon *ui.SVG, body func()) {
	a.cockpitCardWithActions(id, title, icon, nil, body)
}

// cockpitCardWithActions is cockpitCard with filters and buttons sitting on the
// title's own row, after the title.
func (a *app) cockpitCardWithActions(id, title string, icon *ui.SVG, actions func(), body func()) {
	a.cockpitCardWithBadge(id, title, icon, nil, actions, body)
}

// cockpitCardWithBadge is cockpitCardWithActions with a badge beside the title.
func (a *app) cockpitCardWithBadge(id, title string, icon *ui.SVG, badge, actions func(), body func()) {
	c := ui.Current()
	// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
	c.Key("cockpit-card:" + id)
	card := ui.Column().Style(style.MinWidth(0), style.Gap(4), style.Padding(7, 10), style.Overflow(style.Clip))
	switch {
	case a.cockpit.tileInRow:
		// TODO(mygo 1.0): .Grow is an attribute now: put s.Grow(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
		card = card.Width(0).Grow(max(a.cockpit.tileGrow, 1))
	case a.cockpit.tileFit:
		// TODO(mygo 1.0): .Shrink is an attribute now: put s.Shrink(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .FillWidth is an attribute now: put s.Width(s.Fill) in the element's Style, given a signal or a function of the state
		card = card.FillWidth().Shrink(0)
	default:
		// TODO(mygo 1.0): .Shrink is an attribute now: put s.Shrink(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Grow is an attribute now: put s.Grow(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .FillWidth is an attribute now: put s.Width(s.Fill) in the element's Style, given a signal or a function of the state
		card = card.FillWidth().Grow(1).Shrink(0)
	}
	a.cockpitCardKeys(id, islandCard(card).Label(tr(title))).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Align(style.Center), style.Gap(7), style.NoShrink(true), style.Wrap(true)).Children(func() {
			// TODO(mygo 1.0): .Background(style.Palette.Accent.Alpha(0.14)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(20), style.Height(20), style.Radius(6), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true), style.Background(style.Palette.Accent.Alpha(0.14))).Children(func() {
				ui.Icon(icon).Style(style.FontSize(12), style.TextColor(style.Palette.Accent))
			})
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if badge != nil {
				ui.Text(tr(title)).Style(style.FontWeight(style.Bold), style.FontSize(14))
				badge()
				ui.Spacer().Style(style.Grow(1))
			} else {
				ui.Text(tr(title)).Style(style.FontWeight(style.Bold), style.FontSize(14), style.Grow(1))
			}
			if actions != nil {
				actions()
			}
		})
		body()
	})
}

// cockpitPeriodButton is a card's own time-range control: a clock icon and the
// current period in words, as a button whose menu lists the periods, the
// current one checked. Each card keeps its own period. It returns the new
// period's index when the user picked another one.
func cockpitPeriodButton(period int, label string) (int, bool) {
	c := ui.Current()
	theme := c.Theme()
	if period < 0 || period >= len(contributorRanges) {
		period = 0
	}
	button := navButtonBase().Style(style.Padding(4, 8), style.Gap(6), style.Align(style.Center), style.Radius(theme.Radius), style.NoShrink(true)).
		Label(label).Tooltip(label + " · " + tr(contributorRanges[period].label))
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if button.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		button.Background(style.Palette.SurfaceHover)
	}
	picked := -1
	button.PopoverMenuButton(func(m *ui.Menu) {
		for index, spec := range contributorRanges {
			// TODO(mygo 1.0): this handler changes picked, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			m.Item(tr(spec.label)).Checked(index == period).OnClick(func() {
				picked = index
			})
		}
	})
	// The icon is followed by the period in words, so the card says what it shows.
	button.Children(func() {
		ui.Icon(historyIcon).Style(style.FontSize(15), style.TextColor(style.Palette.TextMuted))
		ui.Text(tr(contributorRanges[period].label)).Style(style.FontSize(theme.FontSize-1), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
	})
	return picked, picked >= 0 && picked != period
}

// cockpitTextLink is a small underlined word acting as a button.
func cockpitTextLink(text, label, tooltip string) bool {
	c := ui.Current()
	theme := c.Theme()
	button := navButtonBase().Style(style.Padding(2, 4), style.Radius(theme.Radius), style.NoShrink(true)).Label(label).Tooltip(tooltip)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if button.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		button.Background(style.Palette.SurfaceHover)
	}
	button.Children(func() {
		ui.Text(text).Style(style.FontSize(theme.FontSize-1), style.TextColor(style.Palette.Accent), style.Underline(true), style.SingleLine(true))
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	return button.Clicked()
}

// cockpitLoading is the placeholder a card shows while its data is read. It
// holds roughly the height the finished card has, so the page does not jump when
// the data arrives, and sits in the middle of that space.
func cockpitLoading(text string, height float32) {
	c := ui.Current()
	theme := c.Theme()
	ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.MinHeight(height), style.Grow(1), style.Align(style.Center), style.Justify(style.Center), style.Gap(8)).Children(func() {
		ui.Spinner().Label(text)
		ui.Text(text).Style(style.TextColor(style.Palette.TextMuted), style.FontSize(theme.FontSize-1))
	})
}

// cockpitMetric is a tile's headline number with what it counts.
func cockpitMetric(value, caption string, color style.Color) {
	c := ui.Current()
	theme := c.Theme()
	ui.Row().Style(style.Align(style.End), style.Gap(8)).Children(func() {
		ui.Text(value).Style(style.FontSize(22), style.FontWeight(style.Bold), style.TextColor(color), style.SingleLine(true))
		ui.Text(caption).Style(style.FontSize(theme.FontSize-1), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.Margin(0, 0, 3, 0))
	})
}

// cockpitCentered puts a card's body in the middle of the space under the
// header, and across it too when horizontal is set. Taller than that space the
// body keeps its own height and starts at the top, so nothing is pushed out of
// the card from above.
func cockpitCentered(horizontal bool, body func()) {
	column := ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Grow(1), style.NoShrink(true), style.Justify(style.Center), style.Gap(4))
	if horizontal {
		// TODO(mygo 1.0): .AlignItems is an attribute now: put s.Align(…) in the element's Style, given a signal or a function of the state
		column = column.AlignItems(style.Center)
	}
	column.Children(body)
}

func (a *app) cockpitWorkingTreeCard(summary cockpitSummary) {
	c := ui.Current()
	work := summary.WorkingTree
	// The buttons sit at the top right of the card, beside its title.
	actions := func() {
		pie := a.cockpit.workPie
		cockpitToggleGroup(func() {
			if cockpitViewToggle("Show changes as bars", barChartIcon, !pie) {
				a.cockpit.workPie = false
			}
			if cockpitViewToggle("Show changes as a pie chart", pieChartIcon, pie) {
				a.cockpit.workPie = true
			}
		})
		a.cockpitCommandButton(commandOpenChanges, "Open Changes", false)
		if work.Staged > 0 {
			a.cockpitCommandButton(commandCommitStaged, "Commit staged", false)
		}
	}
	// Stacked, an equal share of the height can be less than the chart needs,
	// and the card would cut it off.
	a.cockpit.tileFit = true
	defer func() { a.cockpit.tileFit = false }()
	a.cockpitCardWithActions("working-tree", "Working tree", folderIcon, actions, func() {
		theme := c.Theme()
		total := work.Staged + work.Unstaged + work.Untracked + work.Conflicted
		if total == 0 {
			// Nothing to count: say so once instead of listing zeros.
			ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Grow(1), style.Align(style.Center), style.Justify(style.Center), style.Gap(8), style.Margin(4, 0, 4, 0)).Children(func() {
				ui.Icon(commitIcon).Style(style.FontSize(18), style.TextColor(style.Palette.Success))
				ui.Text(tr("Working tree clean")).Style(style.FontSize(theme.FontSize+1), style.FontWeight(style.Bold))
			})
			return
		}
		parts := []cockpitWorkPart{
			{work.Staged, tr("Staged"), style.Palette.Success},
			{work.Untracked, tr("Untracked"), style.Palette.TextMuted},
			{work.Unstaged, tr("Modified"), style.Palette.Warning},
		}
		if work.Conflicted > 0 {
			parts = append(parts, cockpitWorkPart{work.Conflicted, tr("Conflicts"), style.Palette.Danger})
		}
		number := style.Palette.Text
		if work.Conflicted > 0 {
			number = style.Palette.Danger
		}
		// Left: the total, in a column as wide as Branch health's tab list so the
		// two dividers line up (a narrow card gives that up for the chart's room).
		// Right: where those changes stand, as bars or a pie.
		cockpitCentered(false, func() {
			row := ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Grow(1), style.Align(style.Stretch), style.Gap(10))
			width := a.measuredPaneWidth(row)
			row.Children(func() {
				column := ui.Column().Style(style.NoShrink(true), style.Justify(style.Center), style.Align(style.Center), style.Gap(0))
				if width > 0 && width < cockpitWorkNarrowWidth {
					// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
					column = column.Padding(0, 2)
				} else {
					// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
					column = column.Width(150).Padding(0, 10)
				}
				column.Children(func() {
					ui.Textf("%d", total).Style(style.FontSize(34), style.FontWeight(style.Bold), style.TextColor(number), style.SingleLine(true))
					ui.Text(tr("changed files")).Style(style.FontSize(theme.FontSize-1), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
				})
				// TODO(mygo 1.0): .Background(style.Palette.Border.Alpha(0.6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Width(1), style.AlignSelf(style.Stretch), style.Background(style.Palette.Border.Alpha(0.6)), style.NoShrink(true))
				cockpitWorkChart(parts, total, a.cockpit.workPie)
			})
		})
	})
}

func (a *app) cockpitCollaborationCard(summary cockpitSummary) {
	c := ui.Current()
	branch, ok := a.collabBranch()
	upstream := summary.Collaboration.Upstream
	ahead, behind, known := summary.Collaboration.Ahead, summary.Collaboration.Behind, summary.Collaboration.DivergenceKnown
	onCurrent := true
	if ok {
		onCurrent = branch.Head
		var counts [2]string
		counts[0], counts[1], known = aheadBehind(branch)
		ahead, _ = strconv.Atoi(counts[0])
		behind, _ = strconv.Atoi(counts[1])
		upstream = upstreamName(branch)
	}
	actions := func() {
		if onCurrent {
			a.cockpitCommandButton(commandOpenPull, "Pull", false)
			a.cockpitCommandButton(commandOpenPush, "Push", false)
			return
		}
		// Another branch than the checked-out one: pull and push act on it alone.
		if cockpitBranchActionButton(tr("Pull")+" · "+branch.Name, pullIcon, upstream != "" && !a.actionBusy) {
			a.beginPullBranch(branch)
		}
		if cockpitBranchActionButton(tr("Push")+" · "+branch.Name, pushIcon, !a.actionBusy) {
			a.confirmPushBranch(branch)
		}
	}
	var badge func()
	if ok {
		state := &a.cockpit.collab
		badge = func() {
			a.cockpitFlatPicker(branchPickerSpec{
				input: &state.input, editing: &state.editing, shown: branch.Name,
				label: tr("Branch for Collaboration"), placeholder: tr("Branch"),
				choices: a.collabBranchChoices,
				choose: func(name, _ string) {
					if name != "" {
						state.branch, state.chosen = name, true
					}
				},
			})
		}
	}
	a.cockpitCardWithBadge("collaboration", "Collaboration", branchesIcon, badge, actions, func() {
		theme := c.Theme()
		cockpitCentered(true, func() {
			if known {
				cockpitDivergenceBadges(ahead, behind)
			} else {
				cockpitMetric("—", tr("Upstream divergence unavailable"), style.Palette.TextMuted)
			}
			if upstream != "" {
				ui.Text(upstream).Style(style.TextColor(style.Palette.TextMuted), style.FontSize(theme.FontSize-1), style.SingleLine(true), style.MinWidth(0))
			}
		})
	})
}

// collabBranch is the branch the Collaboration card is about: the one the user
// picked, else the checked-out one.
func (a *app) collabBranch() (repository.Branch, bool) {
	state := a.cockpit.collab
	if state.chosen {
		for _, branch := range a.snapshot.Branches {
			if branch.Name == state.branch {
				return branch, true
			}
		}
	}
	for _, branch := range a.snapshot.Branches {
		if branch.Head && !branch.DetachedHead {
			return branch, true
		}
	}
	return repository.Branch{}, false
}

// collabBranchChoices are the local branches, the checked-out one first.
func (a *app) collabBranchChoices() []contributorBranchChoice {
	var choices []contributorBranchChoice
	for _, branch := range a.snapshot.Branches {
		if branch.Head && !branch.DetachedHead {
			choices = append(choices, contributorBranchChoice{branch: branch.Name, label: branch.Name + " (" + tr("current") + ")"})
		}
	}
	for _, branch := range a.snapshot.Branches {
		if !branch.Head {
			choices = append(choices, contributorBranchChoice{branch: branch.Name, label: branch.Name})
		}
	}
	return choices
}

// confirmPushBranch publishes one branch other than the checked-out one.
func (a *app) confirmPushBranch(branch repository.Branch) {
	name := branch.Name
	a.confirmAttention("Push", name,
		"This publishes local commits to the remote branch. Review the destination and commits before continuing.", func() {
			a.beginRepositoryActionMessage(tr("Pushed the branch"), "", func(ctx context.Context, s repository.Session) error {
				return requireBranchRemoteSession(s).PushStack(ctx, []string{name})
			}, nil)
		})
}

// cockpitBranchActionButton is a card header's icon button for an action on a
// branch; it returns true when pressed.
func cockpitBranchActionButton(label string, icon *ui.SVG, enabled bool) bool {
	button := compactIconButton(navButton("")).Label(label).Tooltip(label).Disabled(!enabled)
	button.Children(func() {
		ui.Icon(icon).Style(style.FontSize(14))
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	return button.Clicked() && enabled
}

func (a *app) cockpitRecentCard(summary cockpitSummary) {
	c := ui.Current()
	actions := func() {
		a.cockpitCommandButton(commandOpenLog, "Open Command log", false)
	}
	a.cockpitCardWithActions("recent", "Recent activity", historyIcon, actions, func() {
		theme := c.Theme()
		if len(summary.Recent) == 0 {
			ui.Text(tr("No activity has been recorded in this session")).
				Style(style.TextColor(style.Palette.TextMuted), style.FontSize(theme.FontSize-1))
		}
		now := time.Now()
		for _, item := range summary.Recent {
			item := item
			// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
			c.Key("cockpit-activity:" + item.ID.String())
			row := navButtonBase().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(8), style.Padding(2, 8), style.Align(style.Center), style.Radius(theme.Radius)).Role(ui.RoleOption).
				Label(item.Title + " — " + activityStateLabel(item.State))
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			if row.Hovered() {
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				row.Background(style.Palette.SurfaceHover)
			}
			row.Children(func() {
				glyph, color := activitySeverityGlyph(theme, item.Severity)
				// TODO(mygo 1.0): .TextColor(color) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(glyph).Style(style.FontSize(15), style.TextColor(color), style.NoShrink(true))
				ui.Column().Style(style.Gap(1), style.Grow(1), style.MinWidth(0)).Children(func() {
					ui.Text(item.Title).Style(style.SingleLine(true), style.Grow(1), style.MinWidth(0))
					ui.Text(activitySourceLabel(item.Source)+" · "+activityPersistenceLabel(item.Persistence)).
						Style(style.TextColor(style.Palette.TextMuted), style.FontSize(theme.FontSize-2))
				})
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if when := activityTimeLabel(activityTimestamp(item.OccurredAt, item.UpdatedAt), now); when != "" {
					ui.Text(when).Style(style.FontSize(theme.FontSize-2), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.NoShrink(true))
				}
				ui.Icon(chevronRightIcon).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.NoShrink(true))
			})
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			if row.Clicked() && a.openActivityTarget != nil {
				if result := a.openActivityTarget(item.Target); !result.Opened && result.Reason != "" {
					a.notify("warning", "Activity target unavailable", result.Reason)
				}
			}
		}
	})
}

// cockpitContributorsCard shows who has been working in a period the user
// picks: totals and trend, a chart of commits over the period and the most
// active contributors. It is left out when the session cannot read contributors.
func (a *app) cockpitContributorsCard(wide bool) {
	c := ui.Current()
	state := a.cockpit.contributors
	if state.unavailable {
		return
	}
	actions := func() {
		a.cockpitBranchPicker(&a.cockpit.contributors.cardBranchInput, &a.cockpit.contributors.cardBranchEditing)
		if index, changed := cockpitPeriodButton(state.period, tr("Contributor period")); changed {
			a.cockpit.contributors.period = index
			// The read covers twice the period, so a longer one needs a new read
			// (kept per branch and period, so going back is instant).
			a.recomputeContributorStats()
			a.loadCockpitContributors()
		}
		if a.showContributors != nil {
			tip := tr("Open the Activity Center's contributor list")
			if state.loaded && state.stats.Total > 5 {
				tip = trf("View all contributors (%d more)", state.stats.Total-5)
			}
			if cockpitTextLink(tr("All"), tr("View all contributors"), tip) {
				a.showContributors()
			}
		}
	}
	// A narrow card is as high as its figures and chart, so nothing is squeezed
	// into overlapping.
	a.cockpit.tileFit = !wide
	defer func() { a.cockpit.tileFit = false }()
	a.cockpitCardWithActions("contributors", "Contributors", personIcon, actions, func() {
		theme := c.Theme()
		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		switch {
		case state.err != "":
			ui.Text(tr("Could not read the contributors")).Style(style.FontWeight(style.Bold), style.FontSize(theme.FontSize-1))
			ui.Text(state.err).Style(style.TextColor(style.Palette.Danger), style.FontSize(theme.FontSize-1))
			return
		case !state.loaded:
			cockpitLoading(tr("Reading the history…"), 150)
			return
		case state.summary.TotalCommits == 0:
			// In the middle of the card, not stuck to its top left corner.
			ui.Row().Style(style.Width(style.Fill), style.Grow(1), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				ui.Text(tr("No commits yet")).Style(style.TextColor(style.Palette.TextMuted), style.FontSize(theme.FontSize-1))
			})
			return
		}
		stats := state.stats
		period := contributorRanges[stats.Range]
		summary := state.summary
		statsColumn := func() {
			caption := trf("of %d contributors were active", stats.Total)
			if state.windowed {
				caption = tr("contributors were active")
			}
			cockpitMetric(fmt.Sprintf("%d", stats.Active), caption, style.Palette.Text)
			ui.Row().Style(style.Align(style.Center), style.Gap(6), style.Wrap(true)).Children(func() {
				cockpitChip(contributorCountLabel(stats.Commits), style.Palette.Success, nil)
				if period.days != 0 && stats.PreviousCommits > 0 {
					change := (stats.Commits - stats.PreviousCommits) * 100 / stats.PreviousCommits
					color := style.Palette.TextMuted
					text := tr("same as the period before")
					switch {
					case change > 0:
						color, text = style.Palette.Success, trf("%s more than the period before", fmt.Sprintf("%d%%", change))
					case change < 0:
						color, text = style.Palette.Warning, trf("%s fewer than the period before", fmt.Sprintf("%d%%", -change))
					}
					cockpitChip(text, color, nil)
				}
				if first := contributorDate(summary.FirstCommit); first != "" && period.days == 0 {
					cockpitChip(trf("since %s", first), style.Palette.TextMuted, nil)
				}
			})
			cockpitCommitChart(stats)
		}
		topColumn := func() {
			if len(stats.Top) == 0 {
				ui.Text(tr("No commits in this period")).Style(style.TextColor(style.Palette.TextMuted), style.FontSize(theme.FontSize-1))
				return
			}
			heading := tr("Most active")
			if len(stats.Top) > 5 {
				heading = trf("Top 5 of %d active · their share of commits %s", len(stats.Top), fmt.Sprintf("%d%%", stats.TopFiveShare))
			}
			ui.Text(heading).Style(style.FontWeight(style.Bold), style.FontSize(theme.FontSize-1))
			most := 1
			for _, share := range stats.Top {
				most = max(most, share.Commits)
			}
			for index, share := range stats.Top {
				if index == 5 {
					break
				}
				share := share
				// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
				c.Key("cockpit-contributor:" + contributorKey(share.Contributor))
				name := authorLabel(share.Contributor.Name, share.Contributor.Email)
				row := navButtonBase().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(8), style.Padding(2, 4), style.Align(style.Center), style.Radius(theme.Radius)).Role(ui.RoleOption).Label(name + " — " + contributorCountLabel(share.Commits))
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				if row.Hovered() {
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					row.Background(style.Palette.SurfaceHover)
				}
				row.Children(func() {
					drawAuthorAvatar(share.Contributor.Name, share.Contributor.Email, 20, nil)
					ui.Text(name).Style(style.SingleLine(true), style.Width(0), style.Grow(1), style.MinWidth(0))
					// TODO(mygo 1.0): .Width(float32(max(4, 90*share.Commits/most))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(style.Palette.Accent.Alpha(0.6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(style.Height(4), style.Width(float32(max(4, 90*share.Commits/most))), style.Radius(2), style.Background(style.Palette.
						Accent.Alpha(0.6)), style.NoShrink(true))
					ui.Textf("%d", share.Commits).Style(style.FontSize(theme.FontSize-1), style.TextColor(style.Palette.
						TextMuted), style.SingleLine(true), style.Width(40), style.TextAlign(style.End), style.NoShrink(true))
				})
				// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
				if row.Clicked() && a.showContributors != nil {
					a.showContributors()
				}
			}
		}
		if wide {
			ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Grow(1), style.Gap(16), style.Align(style.Stretch)).Children(func() {
				ui.Column().Style(style.Width(0), style.Grow(1), style.MinWidth(0), style.Gap(6)).Children(statsColumn)
				// TODO(mygo 1.0): .Background(style.Palette.Border.Alpha(0.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Width(1), style.NoShrink(true), style.Background(style.Palette.Border.Alpha(0.5)))
				ui.Column().Style(style.Width(0), style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(topColumn)
			})
		} else {
			// No room beside the chart: the ranking is left out, and "All" still
			// opens the whole list.
			statsColumn()
		}
	})
}

// cockpitCommitChart draws the period's commits as small bars, newest last,
// each with its date range and count in its tooltip.
func cockpitCommitChart(stats contributorRangeStats) {
	c := ui.Current()
	theme := c.Theme()
	most := 1
	for _, count := range stats.Buckets {
		most = max(most, count)
	}
	ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Grow(1), style.Gap(3)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Grow(1), style.Align(style.Stretch), style.Gap(3), style.MinHeight(44)).Label(tr("Commits over the period")).Children(func() {
			for index, count := range stats.Buckets {
				// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
				c.Key(fmt.Sprintf("cockpit-bar:%d", index))
				percent := float32(3)
				if count > 0 {
					percent = float32(max(8, 100*count/most))
				}
				color := style.Palette.Accent.Alpha(0.45)
				if index == len(stats.Buckets)-1 {
					color = style.Palette.Accent
				}
				from := time.Unix(stats.BucketStart+int64(index)*stats.BucketSeconds, 0).Local()
				tip := from.Format("2006-01-02")
				if stats.BucketSeconds > secondsPerDay {
					tip += " – " + from.Add(time.Duration(stats.BucketSeconds-1)*time.Second).Format("2006-01-02")
				}
				// The bar and the space above it share the slot's height by ratio.
				ui.Column().Style(style.Width(0), style.Grow(1), style.MinWidth(0)).Children(func() {
					ui.Box().Style(style.Width(style.Fill), style.Height(0), style.Grow(100-percent))
					// TODO(mygo 1.0): .Background(color) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(style.Width(style.Fill), style.Height(0), style.Grow(percent), style.Radius(2), style.Background(color)).
						Tooltip(tip + " · " + contributorCountLabel(count))
				})
			}
		})
		ui.Text(tr("Commits over the period")).Style(style.FontSize(theme.FontSize-2), style.TextColor(style.Palette.TextMuted))
	})
}

// cockpitDivergenceBadges shows how far the branch leads and trails its
// upstream as two coloured badges: green for commits to push, amber for commits
// to pull, and a quiet grey while a side has none.
func cockpitDivergenceBadges(ahead, behind int) {
	c := ui.Current()
	badge := func(icon *ui.SVG, count int, caption string, color style.Color) {
		theme := c.Theme()
		fill, edge, ink := color.Alpha(0.16), color.Alpha(0.5), color
		if count == 0 {
			fill, edge, ink = style.Palette.Surface.Alpha(0.5), style.Palette.Border, style.Palette.TextMuted
		}
		// TODO(mygo 1.0): .Background(fill) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(edge) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Align(style.Center), style.Gap(5), style.Padding(4, 10), style.Radius(theme.Radius+4), style.Background(fill), style.BorderWidth(1), style.BorderColor(edge)).Label(fmt.Sprintf("%d %s", count, caption)).Children(func() {
			ui.Icon(icon).Style(style.FontSize(14), style.TextColor(ink))
			ui.Textf("%d", count).Style(style.FontSize(theme.FontSize+2), style.FontWeight(style.Bold), style.TextColor(ink), style.SingleLine(true))
			ui.Text(caption).Style(style.FontSize(theme.FontSize-1), style.TextColor(ink), style.SingleLine(true))
		})
	}

	ui.Row().Style(style.Align(style.Center), style.Gap(8), style.Wrap(true)).Children(func() {
		badge(arrowUpIcon, ahead, tr("ahead"), style.Palette.Success)
		badge(arrowDownIcon, behind, tr("behind"), style.Palette.Warning)
	})
}
