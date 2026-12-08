package app

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/legacy/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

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
func contributorBranchPickerWidth(c *ui.Context, text string) float32 {
	width := float32(len([]rune(text)))*c.Theme().FontSize*0.58 + 40
	return min(max(width, 150), 420)
}

// contributorBranchPicker is the searchable branch menu of the contributor
// views. A repository with hundreds of branches shows the first matches and
// says how many more there are.
func (a *app) contributorBranchPicker(c *ui.Context, width float32) {
	a.branchPicker(c, width, &a.cockpit.contributors.branchInput, nil, false)
}

// cockpitBranchPicker is the Contributors card's branch menu in the quiet
// header style.
func (a *app) cockpitBranchPicker(c *ui.Context, input *string, editing *bool) {
	a.cockpitFlatPicker(c, branchPickerSpec{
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
func (a *app) branchPicker(c *ui.Context, width float32, input *string, editing *bool, flat bool) {
	a.branchPickerWith(c, branchPickerSpec{
		width: width, input: input, editing: editing, shown: a.cockpit.contributors.branchInput, flat: flat,
		label: tr("Branch for contributors"), placeholder: tr("All branches"),
		choices: a.contributorBranchChoices, choose: a.selectContributorBranch,
	})
}

// cockpitFlatPicker is a card header's quiet branch menu: the icon and the
// name, sized to the name, with the filtered menu opening below.
func (a *app) cockpitFlatPicker(c *ui.Context, spec branchPickerSpec) {
	text := spec.shown
	if text == "" {
		text = spec.placeholder
	}
	spec.width = min(max(float32(len([]rune(text)))*c.Theme().FontSize*0.5+22, 64), 320)
	spec.flat = true
	a.branchPickerWith(c, spec)
}

// branchPickerWith draws the branch menu over spec.input. A second picker on
// the page keeps a text of its own, since two menus cannot share one; it shows
// spec.shown except while its owner is typing a filter, whose state editing
// holds from frame to frame. flat drops the pill for the card-header style.
func (a *app) branchPickerWith(c *ui.Context, spec branchPickerSpec) {
	theme := c.Theme()
	input, editing, flat, width := spec.input, spec.editing, spec.flat, spec.width
	if editing != nil && !*editing {
		*input = spec.shown
	}
	ui.Row(c).AlignItems(ui.Center).Gap(flatGap(flat)).Shrink(0).Children(func() {
		ui.Icon(c, branchIcon).FontSize(flatIcon(flat)).TextColor(theme.TextMuted)
		combo := ui.ComboboxBase(c, input)
		if editing != nil {
			*editing = combo.Filtering()
		}
		if flat {
			combo.Input.Width(width).Padding(4, 6).Background(ui.RGBA(0, 0, 0, 0)).Border(0, ui.RGBA(0, 0, 0, 0)).
				Radius(theme.Radius).FontSize(theme.FontSize - 1).TextColor(theme.TextMuted).
				Label(spec.label).Placeholder(spec.placeholder)
		} else {
			combo.Input.Width(width).Padding(3, 10).Background(theme.Surface).Border(1, theme.Border).
				Radius(999).Label(spec.label).Placeholder(spec.placeholder)
		}
		combo.Popup(func(panel ui.Element) {
			panel.Padding(4).Background(theme.Surface).Border(1, theme.Border).Radius(theme.Radius)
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
			filterPopupList(c, theme, func() {
				if len(matches) == 0 {
					ui.Row(c).Padding(7, 10).Children(func() {
						ui.Text(c, tr("No branches match")).TextColor(theme.TextMuted)
					})
					return
				}
				for _, choice := range shown {
					item := combo.Item(choice.branch+"\x00"+choice.label).Padding(7, 10)
					if item.Highlighted() {
						item.Background(theme.SurfaceHover)
					}
					item.Children(func() {
						ui.Text(c, choice.label).SingleLine().Tooltip(choice.label)
					})
				}
				if len(matches) > len(shown) {
					ui.Row(c).Padding(7, 10).Children(func() {
						ui.Text(c, trf("%d more — type to narrow the list", len(matches)-len(shown))).
							TextColor(theme.TextMuted).FontSize(theme.FontSize - 1)
					})
				}
			})
		})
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
func (a *app) cockpitCommandButton(c *ui.Context, id commandID, label string, primary bool) {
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
		button = navPrimaryButton(c, "")
	} else {
		button = navButton(c, "")
	}
	// A compact icon: the name is in the tooltip and the accessible label.
	button = compactIconButton(button).Label(tr(label)).Disabled(!state.Enabled)
	if state.DisabledReason != "" {
		button = button.Tooltip(tooltip + " · " + state.DisabledReason)
	} else {
		button = button.Tooltip(tooltip)
	}
	button.Children(func() {
		ui.Icon(c, cockpitCommandIcon(id)).FontSize(14)
	})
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

func cockpitSeverityColor(theme *ui.Theme, severity attentionSeverity) ui.Color {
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
func cockpitChip(c *ui.Context, text string, color ui.Color, icon *ui.SVG) {
	cockpitChipTip(c, text, "", color, icon)
}

// cockpitChipTip is a chip that explains itself on hover when tip is not empty.
func cockpitChipTip(c *ui.Context, text, tip string, color ui.Color, icon *ui.SVG) {
	theme := c.Theme()
	chip := ui.Row(c).AlignItems(ui.Center).Gap(5).Padding(2, 9).Radius(999).Shrink(0).
		Background(color.Alpha(0.14))
	if tip != "" {
		chip.Tooltip(tip)
	}
	chip.Children(func() {
		if icon != nil {
			ui.Icon(c, icon).FontSize(12).TextColor(color)
		}
		ui.Text(c, text).FontSize(theme.FontSize - 1).TextColor(color).SingleLine()
	})
}

// cockpitChipButton is a chip that can be pressed; it reports the press.
func cockpitChipButton(c *ui.Context, text string, color ui.Color) bool {
	theme := c.Theme()
	chip := navButtonBase(c).AlignItems(ui.Center).Gap(5).Padding(2, 9).Radius(999).Shrink(0).
		Background(color.Alpha(0.14)).Label(text)
	if chip.Hovered() {
		chip.Background(color.Alpha(0.24))
	}
	chip.Children(func() {
		ui.Text(c, text).FontSize(theme.FontSize - 1).TextColor(color).SingleLine()
	})
	return chip.Clicked()
}

func (a *app) cockpitView(c *ui.Context) {
	if a.editorOnlyWorkspace() {
		return
	}
	summary := a.cockpitSummary()
	root := ui.Column(c).Grow(1).FillWidth().MinWidth(0)
	width := a.measuredActionGroupWidth(c, root)
	a.cockpit.width = width
	root.Children(func() {
		a.cockpitHeatDayModal(c)
		scroll := ui.Scroll(c).Grow(1).TrackScroll(&a.cockpit.scroll).Focusable().Label(tr("Overview"))
		viewportHeight := scroll.LayoutBounds().H
		_, windowHeight := c.Size()
		// Scroll measures its content without a height constraint. Use the
		// committed viewport as a minimum, so short pages grow and tall ones scroll.
		size := [2]float32{viewportHeight, windowHeight}
		lastSize := ui.Local(scroll, [2]float32{}, func() [2]float32 { return [2]float32{-1, -1} })
		if *lastSize != size {
			*lastSize = size
			c.Invalidate()
		}
		scroll.Children(func() {
			ui.Column(c).FillWidth().MinWidth(0).MinHeight(viewportHeight).Padding(0, 2, 0, 2).Children(func() {
				a.cockpit.tileInRow = false
				a.cockpitContributorsCard(c, width >= 760)
				// Commit activity and the languages share a row when it is wide.
				if width >= 1100 && (a.cockpitHeatmapVisible() || !a.cockpit.insights.langUnavailable) {
					a.cockpit.tileInRow, a.cockpit.tileGrow = true, 2
					c.Key("cockpit-activity-row")
					ui.Row(c).FillWidth().MinWidth(0).MinHeight(cockpitActivityRowMinHeight).Grow(1).Shrink(0).AlignItems(ui.Stretch).Children(func() {
						a.cockpitHeatmapCard(c, width*2/3)
						a.cockpit.tileGrow = 1
						a.cockpitLanguagesCard(c)
					})
					a.cockpit.tileGrow = 0
				} else {
					// Stacked, each is as high as its content: an equal share of the
					// height would squeeze the grid into the card's title.
					a.cockpit.tileInRow, a.cockpit.tileFit = false, true
					a.cockpitHeatmapCard(c, width)
					a.cockpitLanguagesCard(c)
					a.cockpit.tileFit = false
				}
				a.cockpit.tileInRow = width >= 760
				if a.cockpit.tileInRow {
					c.Key("cockpit-status-grid")
					ui.Grid(c).FillWidth().MinWidth(0).Grow(2).Shrink(0).Columns(1).GridRows(2).Children(func() {
						c.Key("cockpit-insight-row")
						ui.Row(c).FillWidth().MinWidth(0).AlignItems(ui.Stretch).Children(func() {
							a.cockpitWorkingTreeCard(c, summary)
							a.cockpitCommitHistoryCard(c, summary)
						})
						c.Key("cockpit-status-row")
						ui.Row(c).FillWidth().MinWidth(0).AlignItems(ui.Stretch).Children(func() {
							a.cockpitBranchHealthCard(c)
							a.cockpitCollaborationCard(c, summary)
						})
					})
				} else {
					a.cockpitWorkingTreeCard(c, summary)
					a.cockpitCommitHistoryCard(c, summary)
					a.cockpitBranchHealthCard(c)
					a.cockpitCollaborationCard(c, summary)
				}
				a.cockpit.tileInRow = false
				a.cockpitRecentCard(c, summary)
			})
		})
	})
}

// cockpitCard is one status tile: a tinted icon and title, then its content.
// Tiles in a row share its width and height.
func (a *app) cockpitCard(c *ui.Context, id, title string, icon *ui.SVG, body func()) {
	a.cockpitCardWithActions(c, id, title, icon, nil, body)
}

// cockpitCardWithActions is cockpitCard with filters and buttons sitting on the
// title's own row, after the title.
func (a *app) cockpitCardWithActions(c *ui.Context, id, title string, icon *ui.SVG, actions func(), body func()) {
	a.cockpitCardWithBadge(c, id, title, icon, nil, actions, body)
}

// cockpitCardWithBadge is cockpitCardWithActions with a badge beside the title.
func (a *app) cockpitCardWithBadge(c *ui.Context, id, title string, icon *ui.SVG, badge, actions func(), body func()) {
	theme := c.Theme()
	c.Key("cockpit-card:" + id)
	card := ui.Column(c).MinWidth(0).Gap(4).Padding(7, 10).Clip()
	switch {
	case a.cockpit.tileInRow:
		card = card.Width(0).Grow(max(a.cockpit.tileGrow, 1))
	case a.cockpit.tileFit:
		card = card.FillWidth().Shrink(0)
	default:
		card = card.FillWidth().Grow(1).Shrink(0)
	}
	a.cockpitCardKeys(c, id, islandCard(c, card).Label(tr(title))).Children(func() {
		ui.Row(c).FillWidth().MinWidth(0).AlignItems(ui.Center).Gap(7).Shrink(0).Wrap().Children(func() {
			ui.Box(c).Size(20, 20).Radius(6).Center().Shrink(0).Background(theme.Accent.Alpha(0.14)).Children(func() {
				ui.Icon(c, icon).FontSize(12).TextColor(theme.Accent)
			})
			if badge != nil {
				ui.Text(c, tr(title)).Bold().FontSize(14)
				badge()
				ui.Spacer(c).Grow(1)
			} else {
				ui.Text(c, tr(title)).Bold().FontSize(14).Grow(1)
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
func cockpitPeriodButton(c *ui.Context, period int, label string) (int, bool) {
	theme := c.Theme()
	if period < 0 || period >= len(contributorRanges) {
		period = 0
	}
	button := navButtonBase(c).Padding(4, 8).Gap(6).AlignItems(ui.Center).Radius(theme.Radius).Shrink(0).
		Label(label).Tooltip(label + " · " + tr(contributorRanges[period].label))
	if button.Hovered() {
		button.Background(theme.SurfaceHover)
	}
	picked := -1
	button.PopoverMenuButton(func(m *ui.Menu) {
		for index, spec := range contributorRanges {
			if m.Item(tr(spec.label)).Checked(index == period).Chosen() {
				picked = index
			}
		}
	})
	// The icon is followed by the period in words, so the card says what it shows.
	button.Children(func() {
		ui.Icon(c, historyIcon).FontSize(15).TextColor(theme.TextMuted)
		ui.Text(c, tr(contributorRanges[period].label)).FontSize(theme.FontSize - 1).TextColor(theme.TextMuted).SingleLine()
	})
	return picked, picked >= 0 && picked != period
}

// cockpitTextLink is a small underlined word acting as a button.
func cockpitTextLink(c *ui.Context, text, label, tooltip string) bool {
	theme := c.Theme()
	button := navButtonBase(c).Padding(2, 4).Radius(theme.Radius).Shrink(0).Label(label).Tooltip(tooltip)
	if button.Hovered() {
		button.Background(theme.SurfaceHover)
	}
	button.Children(func() {
		ui.Text(c, text).FontSize(theme.FontSize - 1).TextColor(theme.Accent).Underline().SingleLine()
	})
	return button.Clicked()
}

// cockpitLoading is the placeholder a card shows while its data is read. It
// holds roughly the height the finished card has, so the page does not jump when
// the data arrives, and sits in the middle of that space.
func cockpitLoading(c *ui.Context, text string, height float32) {
	theme := c.Theme()
	ui.Row(c).FillWidth().MinWidth(0).MinHeight(height).Grow(1).Center().Gap(8).Children(func() {
		ui.Spinner(c).Label(text)
		ui.Text(c, text).TextColor(theme.TextMuted).FontSize(theme.FontSize - 1)
	})
}

// cockpitMetric is a tile's headline number with what it counts.
func cockpitMetric(c *ui.Context, value, caption string, color ui.Color) {
	theme := c.Theme()
	ui.Row(c).AlignItems(ui.End).Gap(8).Children(func() {
		ui.Text(c, value).FontSize(22).Bold().TextColor(color).SingleLine()
		ui.Text(c, caption).FontSize(theme.FontSize-1).TextColor(theme.TextMuted).SingleLine().Margin(0, 0, 3, 0)
	})
}

// cockpitCentered puts a card's body in the middle of the space under the
// header, and across it too when horizontal is set. Taller than that space the
// body keeps its own height and starts at the top, so nothing is pushed out of
// the card from above.
func cockpitCentered(c *ui.Context, horizontal bool, body func()) {
	column := ui.Column(c).FillWidth().MinWidth(0).Grow(1).Shrink(0).Justify(ui.Center).Gap(4)
	if horizontal {
		column = column.AlignItems(ui.Center)
	}
	column.Children(body)
}

func (a *app) cockpitWorkingTreeCard(c *ui.Context, summary cockpitSummary) {
	work := summary.WorkingTree
	// The buttons sit at the top right of the card, beside its title.
	actions := func() {
		pie := a.cockpit.workPie
		cockpitToggleGroup(c, func() {
			if cockpitViewToggle(c, "Show changes as bars", barChartIcon, !pie) {
				a.cockpit.workPie = false
			}
			if cockpitViewToggle(c, "Show changes as a pie chart", pieChartIcon, pie) {
				a.cockpit.workPie = true
			}
		})
		a.cockpitCommandButton(c, commandOpenChanges, "Open Changes", false)
		if work.Staged > 0 {
			a.cockpitCommandButton(c, commandCommitStaged, "Commit staged", false)
		}
	}
	// Stacked, an equal share of the height can be less than the chart needs,
	// and the card would cut it off.
	a.cockpit.tileFit = true
	defer func() { a.cockpit.tileFit = false }()
	a.cockpitCardWithActions(c, "working-tree", "Working tree", folderIcon, actions, func() {
		theme := c.Theme()
		total := work.Staged + work.Unstaged + work.Untracked + work.Conflicted
		if total == 0 {
			// Nothing to count: say so once instead of listing zeros.
			ui.Row(c).FillWidth().MinWidth(0).Grow(1).Center().Gap(8).Margin(4, 0, 4, 0).Children(func() {
				ui.Icon(c, commitIcon).FontSize(18).TextColor(theme.Success)
				ui.Text(c, tr("Working tree clean")).FontSize(theme.FontSize + 1).Bold()
			})
			return
		}
		parts := []cockpitWorkPart{
			{work.Staged, tr("Staged"), theme.Success},
			{work.Untracked, tr("Untracked"), theme.TextMuted},
			{work.Unstaged, tr("Modified"), theme.Warning},
		}
		if work.Conflicted > 0 {
			parts = append(parts, cockpitWorkPart{work.Conflicted, tr("Conflicts"), theme.Danger})
		}
		number := theme.Text
		if work.Conflicted > 0 {
			number = theme.Danger
		}
		// Left: the total, in a column as wide as Branch health's tab list so the
		// two dividers line up (a narrow card gives that up for the chart's room).
		// Right: where those changes stand, as bars or a pie.
		cockpitCentered(c, false, func() {
			row := ui.Row(c).FillWidth().MinWidth(0).Grow(1).AlignItems(ui.Stretch).Gap(10)
			width := a.measuredPaneWidth(c, row)
			row.Children(func() {
				column := ui.Column(c).Shrink(0).Justify(ui.Center).AlignItems(ui.Center).Gap(0)
				if width > 0 && width < cockpitWorkNarrowWidth {
					column = column.Padding(0, 2)
				} else {
					column = column.Width(150).Padding(0, 10)
				}
				column.Children(func() {
					ui.Text(c, fmt.Sprintf("%d", total)).FontSize(34).Bold().TextColor(number).SingleLine()
					ui.Text(c, tr("changed files")).FontSize(theme.FontSize - 1).TextColor(theme.TextMuted).SingleLine()
				})
				ui.Box(c).Width(1).AlignSelf(ui.Stretch).Background(theme.Border.Alpha(0.6)).Shrink(0)
				cockpitWorkChart(c, parts, total, a.cockpit.workPie)
			})
		})
	})
}

func (a *app) cockpitCollaborationCard(c *ui.Context, summary cockpitSummary) {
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
			a.cockpitCommandButton(c, commandOpenPull, "Pull", false)
			a.cockpitCommandButton(c, commandOpenPush, "Push", false)
			return
		}
		// Another branch than the checked-out one: pull and push act on it alone.
		if cockpitBranchActionButton(c, tr("Pull")+" · "+branch.Name, pullIcon, upstream != "" && !a.actionBusy) {
			a.beginPullBranch(branch)
		}
		if cockpitBranchActionButton(c, tr("Push")+" · "+branch.Name, pushIcon, !a.actionBusy) {
			a.confirmPushBranch(branch)
		}
	}
	var badge func()
	if ok {
		state := &a.cockpit.collab
		badge = func() {
			a.cockpitFlatPicker(c, branchPickerSpec{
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
	a.cockpitCardWithBadge(c, "collaboration", "Collaboration", branchesIcon, badge, actions, func() {
		theme := c.Theme()
		cockpitCentered(c, true, func() {
			if known {
				cockpitDivergenceBadges(c, ahead, behind)
			} else {
				cockpitMetric(c, "—", tr("Upstream divergence unavailable"), theme.TextMuted)
			}
			if upstream != "" {
				ui.Text(c, upstream).TextColor(theme.TextMuted).FontSize(theme.FontSize - 1).SingleLine().MinWidth(0)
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
func cockpitBranchActionButton(c *ui.Context, label string, icon *ui.SVG, enabled bool) bool {
	button := compactIconButton(navButton(c, "")).Label(label).Tooltip(label).Disabled(!enabled)
	button.Children(func() {
		ui.Icon(c, icon).FontSize(14)
	})
	return button.Clicked() && enabled
}

func (a *app) cockpitRecentCard(c *ui.Context, summary cockpitSummary) {
	actions := func() {
		a.cockpitCommandButton(c, commandOpenLog, "Open Command log", false)
	}
	a.cockpitCardWithActions(c, "recent", "Recent activity", historyIcon, actions, func() {
		theme := c.Theme()
		if len(summary.Recent) == 0 {
			ui.Text(c, tr("No activity has been recorded in this session")).
				TextColor(theme.TextMuted).FontSize(theme.FontSize - 1)
		}
		now := time.Now()
		for _, item := range summary.Recent {
			item := item
			c.Key("cockpit-activity:" + item.ID.String())
			row := navButtonBase(c).FillWidth().MinWidth(0).Gap(8).Padding(2, 8).
				AlignItems(ui.Center).Radius(theme.Radius).Role(ui.RoleOption).
				Label(item.Title + " — " + activityStateLabel(item.State))
			if row.Hovered() {
				row.Background(theme.SurfaceHover)
			}
			row.Children(func() {
				glyph, color := activitySeverityGlyph(theme, item.Severity)
				ui.Icon(c, glyph).FontSize(15).TextColor(color).Shrink(0)
				ui.Column(c).Gap(1).Grow(1).MinWidth(0).Children(func() {
					ui.Text(c, item.Title).SingleLine().Grow(1).MinWidth(0)
					ui.Text(c, activitySourceLabel(item.Source)+" · "+activityPersistenceLabel(item.Persistence)).
						TextColor(theme.TextMuted).FontSize(theme.FontSize - 2)
				})
				if when := activityTimeLabel(activityTimestamp(item.OccurredAt, item.UpdatedAt), now); when != "" {
					ui.Text(c, when).FontSize(theme.FontSize - 2).TextColor(theme.TextMuted).SingleLine().Shrink(0)
				}
				ui.Icon(c, chevronRightIcon).FontSize(12).TextColor(theme.TextMuted).Shrink(0)
			})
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
func (a *app) cockpitContributorsCard(c *ui.Context, wide bool) {
	state := a.cockpit.contributors
	if state.unavailable {
		return
	}
	actions := func() {
		a.cockpitBranchPicker(c, &a.cockpit.contributors.cardBranchInput, &a.cockpit.contributors.cardBranchEditing)
		if index, changed := cockpitPeriodButton(c, state.period, tr("Contributor period")); changed {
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
			if cockpitTextLink(c, tr("All"), tr("View all contributors"), tip) {
				a.showContributors()
			}
		}
	}
	// A narrow card is as high as its figures and chart, so nothing is squeezed
	// into overlapping.
	a.cockpit.tileFit = !wide
	defer func() { a.cockpit.tileFit = false }()
	a.cockpitCardWithActions(c, "contributors", "Contributors", personIcon, actions, func() {
		theme := c.Theme()
		switch {
		case state.err != "":
			ui.Text(c, tr("Could not read the contributors")).Bold().FontSize(theme.FontSize - 1)
			ui.Text(c, state.err).TextColor(theme.Danger).FontSize(theme.FontSize - 1)
			return
		case !state.loaded:
			cockpitLoading(c, tr("Reading the history…"), 150)
			return
		case state.summary.TotalCommits == 0:
			// In the middle of the card, not stuck to its top left corner.
			ui.Row(c).FillWidth().Grow(1).Center().Children(func() {
				ui.Text(c, tr("No commits yet")).TextColor(theme.TextMuted).FontSize(theme.FontSize - 1)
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
			cockpitMetric(c, fmt.Sprintf("%d", stats.Active), caption, theme.Text)
			ui.Row(c).AlignItems(ui.Center).Gap(6).Wrap().Children(func() {
				cockpitChip(c, contributorCountLabel(stats.Commits), theme.Success, nil)
				if period.days != 0 && stats.PreviousCommits > 0 {
					change := (stats.Commits - stats.PreviousCommits) * 100 / stats.PreviousCommits
					color := theme.TextMuted
					text := tr("same as the period before")
					switch {
					case change > 0:
						color, text = theme.Success, trf("%s more than the period before", fmt.Sprintf("%d%%", change))
					case change < 0:
						color, text = theme.Warning, trf("%s fewer than the period before", fmt.Sprintf("%d%%", -change))
					}
					cockpitChip(c, text, color, nil)
				}
				if first := contributorDate(summary.FirstCommit); first != "" && period.days == 0 {
					cockpitChip(c, trf("since %s", first), theme.TextMuted, nil)
				}
			})
			cockpitCommitChart(c, stats)
		}
		topColumn := func() {
			if len(stats.Top) == 0 {
				ui.Text(c, tr("No commits in this period")).TextColor(theme.TextMuted).FontSize(theme.FontSize - 1)
				return
			}
			heading := tr("Most active")
			if len(stats.Top) > 5 {
				heading = trf("Top 5 of %d active · their share of commits %s", len(stats.Top), fmt.Sprintf("%d%%", stats.TopFiveShare))
			}
			ui.Text(c, heading).Bold().FontSize(theme.FontSize - 1)
			most := 1
			for _, share := range stats.Top {
				most = max(most, share.Commits)
			}
			for index, share := range stats.Top {
				if index == 5 {
					break
				}
				share := share
				c.Key("cockpit-contributor:" + contributorKey(share.Contributor))
				name := authorLabel(share.Contributor.Name, share.Contributor.Email)
				row := navButtonBase(c).FillWidth().MinWidth(0).Gap(8).Padding(2, 4).AlignItems(ui.Center).
					Radius(theme.Radius).Role(ui.RoleOption).Label(name + " — " + contributorCountLabel(share.Commits))
				if row.Hovered() {
					row.Background(theme.SurfaceHover)
				}
				row.Children(func() {
					drawAuthorAvatar(c, share.Contributor.Name, share.Contributor.Email, 20, nil)
					ui.Text(c, name).SingleLine().Width(0).Grow(1).MinWidth(0)
					ui.Box(c).Height(4).Width(float32(max(4, 90*share.Commits/most))).Radius(2).
						Background(theme.Accent.Alpha(0.6)).Shrink(0)
					ui.Text(c, fmt.Sprintf("%d", share.Commits)).FontSize(theme.FontSize - 1).
						TextColor(theme.TextMuted).SingleLine().Width(40).TextAlign(ui.End).Shrink(0)
				})
				if row.Clicked() && a.showContributors != nil {
					a.showContributors()
				}
			}
		}
		if wide {
			ui.Row(c).FillWidth().MinWidth(0).Grow(1).Gap(16).AlignItems(ui.Stretch).Children(func() {
				ui.Column(c).Width(0).Grow(1).MinWidth(0).Gap(6).Children(statsColumn)
				ui.Box(c).Width(1).Shrink(0).Background(theme.Border.Alpha(0.5))
				ui.Column(c).Width(0).Grow(1).MinWidth(0).Gap(2).Children(topColumn)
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
func cockpitCommitChart(c *ui.Context, stats contributorRangeStats) {
	theme := c.Theme()
	most := 1
	for _, count := range stats.Buckets {
		most = max(most, count)
	}
	ui.Column(c).FillWidth().MinWidth(0).Grow(1).Gap(3).Children(func() {
		ui.Row(c).FillWidth().MinWidth(0).Grow(1).AlignItems(ui.Stretch).Gap(3).MinHeight(44).Label(tr("Commits over the period")).Children(func() {
			for index, count := range stats.Buckets {
				c.Key(fmt.Sprintf("cockpit-bar:%d", index))
				percent := float32(3)
				if count > 0 {
					percent = float32(max(8, 100*count/most))
				}
				color := theme.Accent.Alpha(0.45)
				if index == len(stats.Buckets)-1 {
					color = theme.Accent
				}
				from := time.Unix(stats.BucketStart+int64(index)*stats.BucketSeconds, 0).Local()
				tip := from.Format("2006-01-02")
				if stats.BucketSeconds > secondsPerDay {
					tip += " – " + from.Add(time.Duration(stats.BucketSeconds-1)*time.Second).Format("2006-01-02")
				}
				// The bar and the space above it share the slot's height by ratio.
				ui.Column(c).Width(0).Grow(1).MinWidth(0).Children(func() {
					ui.Box(c).FillWidth().Height(0).Grow(100 - percent)
					ui.Box(c).FillWidth().Height(0).Grow(percent).Radius(2).Background(color).
						Tooltip(tip + " · " + contributorCountLabel(count))
				})
			}
		})
		ui.Text(c, tr("Commits over the period")).FontSize(theme.FontSize - 2).TextColor(theme.TextMuted)
	})
}

// cockpitDivergenceBadges shows how far the branch leads and trails its
// upstream as two coloured badges: green for commits to push, amber for commits
// to pull, and a quiet grey while a side has none.
func cockpitDivergenceBadges(c *ui.Context, ahead, behind int) {
	badge := func(icon *ui.SVG, count int, caption string, color ui.Color) {
		theme := c.Theme()
		fill, edge, ink := color.Alpha(0.16), color.Alpha(0.5), color
		if count == 0 {
			fill, edge, ink = theme.Surface.Alpha(0.5), theme.Border, theme.TextMuted
		}
		ui.Row(c).AlignItems(ui.Center).Gap(5).Padding(4, 10).Radius(theme.Radius+4).
			Background(fill).Border(1, edge).Label(fmt.Sprintf("%d %s", count, caption)).Children(func() {
			ui.Icon(c, icon).FontSize(14).TextColor(ink)
			ui.Text(c, fmt.Sprintf("%d", count)).FontSize(theme.FontSize + 2).Bold().TextColor(ink).SingleLine()
			ui.Text(c, caption).FontSize(theme.FontSize - 1).TextColor(ink).SingleLine()
		})
	}
	theme := c.Theme()
	ui.Row(c).AlignItems(ui.Center).Gap(8).Wrap().Children(func() {
		badge(arrowUpIcon, ahead, tr("ahead"), theme.Success)
		badge(arrowDownIcon, behind, tr("behind"), theme.Warning)
	})
}
