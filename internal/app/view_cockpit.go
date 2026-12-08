package app

import (
	"context"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
type cockpitUIState struct {
	scroll *ui.ScrollState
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
	// uiport: stub. Original: git show 6290ff7:internal/app/view_cockpit.go
	return *new(float32)
}

// contributorBranchPicker is the searchable branch menu of the contributor
// views. A repository with hundreds of branches shows the first matches and
// says how many more there are.
func (a *app) contributorBranchPicker(width float32) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_cockpit.go
}

// cockpitBranchPicker is the Contributors card's branch menu in the quiet
// header style.
func (a *app) cockpitBranchPicker(input *string, editing *bool) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_cockpit.go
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
	// uiport: stub. Original: git show 6290ff7:internal/app/view_cockpit.go
}

// cockpitFlatPicker is a card header's quiet branch menu: the icon and the
// name, sized to the name, with the filtered menu opening below.
func (a *app) cockpitFlatPicker(spec branchPickerSpec) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_cockpit.go
}

// branchPickerWith draws the branch menu over spec.input. A second picker on
// the page keeps a text of its own, since two menus cannot share one; it shows
// spec.shown except while its owner is typing a filter, whose state editing
// holds from frame to frame. flat drops the pill for the card-header style.
func (a *app) branchPickerWith(spec branchPickerSpec) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_cockpit.go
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
	// uiport: stub. Original: git show 6290ff7:internal/app/view_cockpit.go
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
	// uiport: stub. Original: git show 6290ff7:internal/app/view_cockpit.go
}

// cockpitChipTip is a chip that explains itself on hover when tip is not empty.
func cockpitChipTip(text, tip string, color style.Color, icon *ui.SVG) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_cockpit.go
}

// cockpitChipButton is a chip that can be pressed; it reports the press.
func cockpitChipButton(text string, color style.Color) bool {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_cockpit.go
	return *new(bool)
}

func (a *app) cockpitView() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_cockpit.go
}

// cockpitCard is one status tile: a tinted icon and title, then its content.
// Tiles in a row share its width and height.
func (a *app) cockpitCard(id, title string, icon *ui.SVG, body func()) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_cockpit.go
}

// cockpitCardWithActions is cockpitCard with filters and buttons sitting on the
// title's own row, after the title.
func (a *app) cockpitCardWithActions(id, title string, icon *ui.SVG, actions func(), body func()) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_cockpit.go
}

// cockpitCardWithBadge is cockpitCardWithActions with a badge beside the title.
func (a *app) cockpitCardWithBadge(id, title string, icon *ui.SVG, badge, actions func(), body func()) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_cockpit.go
}

// cockpitPeriodButton is a card's own time-range control: a clock icon and the
// current period in words, as a button whose menu lists the periods, the
// current one checked. Each card keeps its own period. It returns the new
// period's index when the user picked another one.
func cockpitPeriodButton(period int, label string) (int, bool) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_cockpit.go
	return *new(int), *new(bool)
}

// cockpitTextLink is a small underlined word acting as a button.
func cockpitTextLink(text, label, tooltip string) bool {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_cockpit.go
	return *new(bool)
}

// cockpitLoading is the placeholder a card shows while its data is read. It
// holds roughly the height the finished card has, so the page does not jump when
// the data arrives, and sits in the middle of that space.
func cockpitLoading(text string, height float32) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_cockpit.go
}

// cockpitMetric is a tile's headline number with what it counts.
func cockpitMetric(value, caption string, color style.Color) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_cockpit.go
}

// cockpitCentered puts a card's body in the middle of the space under the
// header, and across it too when horizontal is set. Taller than that space the
// body keeps its own height and starts at the top, so nothing is pushed out of
// the card from above.
func cockpitCentered(horizontal bool, body func()) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_cockpit.go
}

func (a *app) cockpitWorkingTreeCard(summary cockpitSummary) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_cockpit.go
}

func (a *app) cockpitCollaborationCard(summary cockpitSummary) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_cockpit.go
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
	// uiport: stub. Original: git show 6290ff7:internal/app/view_cockpit.go
	return *new(bool)
}

func (a *app) cockpitRecentCard(summary cockpitSummary) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_cockpit.go
}

// cockpitContributorsCard shows who has been working in a period the user
// picks: totals and trend, a chart of commits over the period and the most
// active contributors. It is left out when the session cannot read contributors.
func (a *app) cockpitContributorsCard(wide bool) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_cockpit.go
}

// cockpitCommitChart draws the period's commits as small bars, newest last,
// each with its date range and count in its tooltip.
func cockpitCommitChart(stats contributorRangeStats) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_cockpit.go
}

// cockpitDivergenceBadges shows how far the branch leads and trails its
// upstream as two coloured badges: green for commits to push, amber for commits
// to pull, and a quiet grey while a side has none.
func cockpitDivergenceBadges(ahead, behind int) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_cockpit.go
}
