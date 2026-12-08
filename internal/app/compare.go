package app

import (
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// TODO(mygo 1.0): ui.ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
// comparisonState owns the page's drafts, applied read options, and results.
// Applied values never alias the editable form: a background read keeps the
// refs and options it started with even when the user changes the next one.
type comparisonState struct {
	from    string
	to      string
	context string
	options repository.DiffOptions
	mode    compareMode
	tab     compareTab

	appliedFrom    string
	appliedTo      string
	appliedOptions repository.DiffOptions
	// appliedBase is the revision the file view starts from when it is not the
	// typed ref: the merge base of a branch-changes comparison.
	appliedBase  string
	commits      compareCommitsState
	files        []repository.CommitFile
	filesLoading bool
	filesError   string

	fileSearch  string
	fileRows    []fileTreeRow
	selected    int
	selectedRow int
	list        ui.ListState
	listWidth   float32

	diffKey          string
	diffPatch        string
	diffState        *editor.DiffState
	diffLoading      bool
	diffError        string
	wholeDiffLoading bool
	token            uint64
	// detailMax shows the chosen commit's detail in a full-size modal.
	detailMax bool
	// inDetailModal is set while the modal draws, so its body leaves out the
	// button that opens it.
	inDetailModal bool
}

// openCompare switches to the comparison page without disturbing another
// section's selection or diff. The latest commit is a useful default only when
// it has a parent; a root-only repository asks for its starting ref explicitly.
func (a *app) openCompare() {
	if a.state != stateReady || a.session == nil {
		return
	}
	if !a.sectionVisible(sectionCompare) {
		a.settings.VisibleSections = append(a.settings.VisibleSections, workspaceSectionIDs[sectionCompare])
		a.settings.VisibleSections = normalizeVisibleSections(a.settings.VisibleSections)
	}
	a.setWorkspaceTab(sectionCompare)
	if a.compare.context == "" {
		a.compare.context = "3"
	}
	if a.compare.from == "" && a.compare.to == "" && len(a.snapshot.Commits) > 0 {
		a.compare.to = "HEAD"
		if len(a.snapshot.Commits[0].Parents) > 0 {
			a.compare.from = "HEAD~1"
		}
	}
}

// closeCompare rejects anything the comparison page's reads still have in
// flight. Completed results remain so a new comparison can reuse its options.
func (a *app) closeCompare() {
	a.compare.token++
	a.compare.filesLoading = false
	a.compare.diffLoading = false
	a.compare.wholeDiffLoading = false
	a.compare.diffKey = ""
}

// resetComparison drops every ref and result belonging to the old repository.
func (a *app) resetComparison() {
	a.closeCompare()
	a.compare.from = ""
	a.compare.to = ""
	a.compare.context = "3"
	a.compare.options = repository.DiffOptions{ContextLines: 3}
	a.compare.appliedFrom = ""
	a.compare.appliedTo = ""
	a.compare.appliedBase = ""
	a.resetCompareCommits()
	a.compare.appliedOptions = repository.DiffOptions{}
	a.compare.files = nil
	a.compare.filesError = ""
	a.compare.fileSearch = ""
	a.compare.fileRows = nil
	a.compare.selected = -1
	a.compare.selectedRow = -1
	a.compare.diffKey = ""
	a.compare.diffPatch = ""
	a.compare.diffState = nil
	a.compare.diffError = ""
	a.compare.wholeDiffLoading = false
	a.compare.detailMax = false
}

// resetComparePage restores the initial controls without reloading results.
func (a *app) resetComparePage() {
	a.resetComparison()
	a.openCompare()
}

// beginCompare applies the current drafts and starts a new file-list read.
// Changing either refs or an option invalidates both the list and file diff.
func (a *app) beginCompare() {
	if a.session == nil || a.compare.filesLoading {
		return
	}
	from, to := strings.TrimSpace(a.compare.from), strings.TrimSpace(a.compare.to)
	if from == "" || to == "" {
		a.compare.filesError = tr("Choose both refs to compare.")
		return
	}
	contextLines, err := strconv.Atoi(a.compare.context)
	if err != nil || contextLines < 0 {
		a.compare.filesError = tr("Choose a valid diff context.")
		return
	}
	options := repository.DiffOptions{
		IgnoreWhitespace: a.compare.options.IgnoreWhitespace,
		ContextLines:     contextLines,
	}
	a.compare.from, a.compare.to = from, to
	a.compare.options = options
	a.compare.appliedFrom, a.compare.appliedTo = from, to
	a.compare.appliedOptions = options
	a.compare.files = nil
	a.compare.appliedBase = ""
	a.resetCompareCommits()
	a.compare.filesLoading = true
	a.compare.filesError = ""
	a.compare.selected = -1
	a.compare.selectedRow = -1
	a.compare.diffKey = ""
	a.compare.diffPatch = ""
	a.compare.diffState = nil
	a.compare.diffLoading = false
	a.compare.diffError = ""
	a.compare.wholeDiffLoading = false
	a.compare.token++

	session := a.session
	generation := a.generation
	token := a.compare.token
	mode := a.compare.mode
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		// The commits only one side has, and where the two diverged. A session
		// that cannot list them, or a read that fails, still compares files:
		// the file read below reports any real problem with the refs.
		var comparison repository.CommitComparison
		haveCommits := false
		if lister, ok := session.(commitComparisonSession); ok {
			if result, commitErr := lister.CompareCommits(ctx, from, to, repository.CompareCommitsLimit); commitErr == nil {
				comparison, haveCommits = result, true
			}
		}
		base := from
		if mode == compareModeBranch && haveCommits && comparison.MergeBase != "" {
			base = comparison.MergeBase
		}
		files, err := requireHistorySession(session).CompareFiles(ctx, base, to, options)
		a.updateChanged(func() bool {
			if generation != a.generation || token != a.compare.token {
				return false
			}
			a.compare.filesLoading = false
			if err != nil {
				a.compare.filesError = safeError(err)
				return a.workspaceTab == sectionCompare
			}
			if files == nil {
				files = []repository.CommitFile{}
			}
			a.compare.files = files
			if base != from {
				a.compare.appliedBase = base
			}
			if haveCommits {
				a.setCompareCommits(comparison)
			}
			if len(files) > 0 {
				a.compare.selected = 0
			}
			return a.workspaceTab == sectionCompare
		})
	}()
}

// refreshAppliedCompare reloads after an option change only once a comparison
// has been applied; editing a fresh form does not start reads on every click.
func (a *app) refreshAppliedCompare() {
	if a.compare.appliedFrom != "" && !a.compare.filesLoading {
		a.beginCompare()
		return
	}
	if a.compare.appliedFrom != "" {
		// A new choice supersedes the read in flight. Allow the replacement.
		a.compare.filesLoading = false
		a.beginCompare()
	}
}

// swapCompare reverses the drafts and immediately reverses an applied result.
func (a *app) swapCompare() {
	a.compare.from, a.compare.to = a.compare.to, a.compare.from
	if a.compare.appliedFrom != "" {
		if a.compare.filesLoading {
			a.compare.filesLoading = false
		}
		a.beginCompare()
	}
}

// syncCompareFileRows filters without losing the source index Git actions use,
// then adds the shared directory hierarchy. Filtering or changing modes moves
// the selection to the first visible file when its previous file is hidden.
func (a *app) syncCompareFileRows() []fileTreeRow {
	previous := a.compare.selected
	visible := filteredSourceRows(len(a.compare.files), a.compare.fileSearch, func(index int) string {
		file := a.compare.files[index]
		return file.Path + "\n" + file.PreviousPath
	})
	paths := make([]string, len(visible))
	for index, source := range visible {
		paths[index] = a.compare.files[source].Path
	}
	rows := a.fileTreeRows(fileTreeCompareScope, paths)
	for index := range rows {
		if !rows[index].isDirectory() {
			rows[index].source = visible[rows[index].source]
		}
	}
	if directory := selectedFileTreeDirectory(a.compare.fileRows, a.compare.selectedRow); directory != "" {
		a.compare.selectedRow = fileTreeDirectoryIndex(rows, directory)
		a.compare.selected = -1
		if a.compare.selectedRow < 0 {
			syncFileTreeRow(rows, &a.compare.selectedRow, &a.compare.selected)
		}
	} else {
		syncFileTreeRow(rows, &a.compare.selectedRow, &a.compare.selected)
	}
	if a.compare.selected != previous {
		a.clearCompareDiff()
	}
	return rows
}

// selectCompareFileRow separates visible tree rows from their source files. A
// directory has no diff, so choosing one also drops any old file patch.
func (a *app) selectCompareFileRow(row int) {
	previous := a.compare.selected
	selectFileTreeRow(a.compare.fileRows, row, &a.compare.selectedRow, &a.compare.selected)
	if a.compare.selected != previous || a.compare.selected < 0 {
		a.clearCompareDiff()
	}
}

func (a *app) clearCompareDiff() {
	a.compare.diffKey = ""
	a.compare.diffPatch = ""
	a.compare.diffState = nil
	a.compare.diffLoading = false
	a.compare.diffError = ""
}

// TODO(mygo 1.0): ui.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
// compareFileMenu is the context menu of a compared file's row. A comparison
// spans two revisions rather than one commit, so it offers the actions that
// need no commit: the checked-out file, its blame and history, and its paths.
func (a *app) compareFileMenu(m *ui.Menu, row int, services ui.Services) {
	if row < 0 || row >= len(a.compare.fileRows) || a.compare.fileRows[row].isDirectory() {
		return
	}
	a.commitFileMenu(m, nil, a.compare.files[a.compare.fileRows[row].source], services)
}

// selectCompareSource also serves the full-window file list, where changing a
// file must start its read even though the ordinary page is behind the overlay.
func (a *app) selectCompareSource(source int) {
	previous := a.compare.selected
	a.compare.selected = source
	a.compare.fileRows = a.syncCompareFileRows()
	if a.compare.selected != previous || a.compare.selected < 0 {
		a.clearCompareDiff()
	}
	a.requestCompareFileDiff()
}

// requestCompareFileDiff reads the selected file with exactly the options that
// produced its list. diffKey rejects a slower response for a previous file;
// token and generation reject responses for a previous comparison or repo.
func (a *app) requestCompareFileDiff() {
	if a.compare.filesLoading || a.compare.filesError != "" ||
		a.compare.selected < 0 || a.compare.selected >= len(a.compare.files) {
		return
	}
	file := a.compare.files[a.compare.selected]
	a.startCompareDiff(file.Path, a.compareFilesFrom(), a.compare.appliedTo, file)
}

// comparePage puts display options beside the title and both refs in one
// compact action row, leaving the rest of the workspace to files and diffs.
const compareDiffActionSize float32 = 22

// compareDiffActionButton is deliberately smaller than the ordinary diff
// toolbar: these actions sit beside the file title rather than on their own row.
func compareDiffActionButton(label, tooltip string, icon *ui.SVG, active, disabled bool, run func()) {
	var button ui.Element
	if active {
		button = navPrimaryButton("")
	} else {
		button = navButton("")
	}
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	// TODO(mygo 1.0): .Center is an attribute now: put s.Align(s.Center), s.Justify(s.Center) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Size is an attribute now: put s.Width(…), s.Height(…) in the element's Style, given a signal or a function of the state
	clicked := button.Size(compareDiffActionSize, compareDiffActionSize).Padding(0).Center().
		Label(tr(label)).Tooltip(tr(tooltip)).Disabled(disabled).Clicked()
	button.Children(func() {
		ui.Icon(icon).Style(s.FontSize(12))
	})
	if clicked {
		run()
	}
}

// compareDiffViewOptions keeps the patch-read and presentation actions in one
// compact title-bar group, followed by download and fullscreen.
func (a *app) compareDiffViewOptions(fullscreen bool) {
	c := ui.Current()
	ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
		compareDiffActionButton("Toggle whitespace-only diff changes", "Alt+W · Hide or show whitespace-only changes",
			diffWhitespaceIcon, a.compare.options.IgnoreWhitespace, false, a.toggleDiffWhitespace)
		contextButton := navButton("").Style(s.Width(compareDiffActionSize), s.Height(compareDiffActionSize), s.Padding(0), s.Align(s.Center), s.Justify(s.Center))
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		contextClicked := contextButton.Label(tr("Change diff context lines")).
			Tooltip(tr("Alt+U · Cycle through 0, 1, 3, 5, and 10 context lines")).Clicked()
		contextButton.Children(func() {
			ui.Row().Style(s.Gap(1), s.Align(s.Center)).Children(func() {
				ui.Icon(diffContextIcon).Style(s.FontSize(10))
				// TODO(mygo 1.0): .FontSize(c.Theme().FontSize - 5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(strconv.Itoa(a.compare.options.ContextLines)).Style(s.FontSize(c.Theme().FontSize - 5))
			})
		})
		if contextClicked {
			a.cycleDiffContext()
		}

		layoutTooltip, layoutIcon := "Switch to side-by-side diff", diffSplitIcon
		if a.diffSplit {
			layoutTooltip, layoutIcon = "Switch to unified diff", diffUnifiedIcon
		}
		compareDiffActionButton("Toggle diff layout", layoutTooltip, layoutIcon, false, false, a.toggleDiffLayout)

		if a.diffSplit {
			tip := "Show connecting bands between the sides"
			if diffConnectors.Load() {
				tip = "Hide connecting bands between the sides"
			}
			compareDiffActionButton("Toggle diff connectors", tip, diffConnectorsIcon, diffConnectors.Load(), false, a.toggleDiffConnectors)
		}

		wrapTooltip := "Long lines scroll sideways — click to wrap them"
		if a.diffWrap {
			wrapTooltip = "Long lines are wrapped — click to scroll them sideways"
		}
		compareDiffActionButton("Toggle diff line wrapping", wrapTooltip, diffWrapIcon, a.diffWrap, false, a.toggleDiffWrap)
		movedTooltip := "Mark lines that moved within the file (if any)"
		if diffMovedLines.Load() {
			movedTooltip = "Hide the moved-line notes"
		}
		compareDiffActionButton("Toggle moved-line notes", movedTooltip, diffMovedLinesIcon, diffMovedLines.Load(), false, a.toggleDiffMovedLines)

		shown, ok := a.activeDiff()
		compareDiffActionButton("Save diff", "Save this diff to a file", downloadIcon,
			false, !ok || shown.patch == "", a.exportDiff)
		if fullscreen {
			compareDiffActionButton("Restore diff view", "Restore diff view", shrinkIcon, false, false, a.closeDiffFullscreen)
		} else {
			label, tip, icon := "Maximize panel", "Give this panel the whole window", widenIcon
			if a.paneMax.on {
				label, tip, icon = "Restore panel", "Show the side panes again", narrowIcon
			}
			compareDiffActionButton(label, tip, icon, false, false, a.toggleMaximizePane)
		}
	})
}

const (
	compareControlHeight    float32 = 32
	comparePaneDividerInset float32 = 8
)

// swapRefsTooltip says what swapping does in each mode: the two read the
// direction very differently, which the icon alone cannot show.
const swapRefsTooltip = "Swap the From and To refs.\nBranch changes: shows what To added since the refs diverged, so swapping shows the other side's changes.\nExact difference: compares the same two ends, so swapping only reverses additions and deletions."

func compareHeaderIconButton(label, tooltip string, icon *ui.SVG, disabled bool, run func()) {
	button := navButton("").Style(s.Width(compareControlHeight), s.Height(compareControlHeight), s.Padding(0), s.Align(s.Center), s.Justify(s.Center))
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	clicked := button.Label(tr(label)).Tooltip(tr(tooltip)).Disabled(disabled).Clicked()
	button.Children(func() {
		ui.Icon(icon).Style(s.FontSize(14))
	})
	if clicked {
		run()
	}
}

func (a *app) comparePage() {
	c := ui.Current()
	theme := c.Theme()
	islandCard(ui.Column().Style(s.Grow(1))).Children(func() {
		ui.Column().Style(s.Gap(8), s.Padding(10, 12)).Children(func() {
			// The title and the two modes share a row: the page keeps its height
			// for the results below.
			ui.Row().Style(s.Align(s.Center), s.Gap(16), s.Wrap(true)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Icon(compareIcon).Style(s.FontSize(16), s.TextColor(s.Palette.Accent))
					ui.Text(tr("Compare refs")).Style(s.FontSize(16), s.FontWeight(s.Bold))
				})
				a.compareModeTabs()
			})
			ui.Row().Style(s.Align(s.End), s.Gap(8)).Children(func() {
				fromCaption, toCaption := a.compareRefCaptions()
				from := a.compareRefField(fromCaption, "From ref", "main or HEAD~1", &a.compare.from)
				compareHeaderIconButton("Swap refs", swapRefsTooltip, swapIcon,
					strings.TrimSpace(a.compare.from) == "" || strings.TrimSpace(a.compare.to) == "", a.swapCompare)
				to := a.compareRefField(toCaption, "To ref", "feature or HEAD", &a.compare.to)
				compare := compactTextButton(navPrimaryButton(tr("Compare"))).Style(s.Height(compareControlHeight)).
					Tooltip(tr("Read the changed files and their diffs")).
					Disabled(strings.TrimSpace(a.compare.from) == "" || strings.TrimSpace(a.compare.to) == "" || a.compare.filesLoading)
				// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
				// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
				if compare.Clicked() || from.Submitted() || to.Submitted() {
					a.beginCompare()
				}
				compareHeaderIconButton("Refresh comparison", "Refresh comparison", refreshIcon,
					a.compare.appliedFrom == "" || a.compare.filesLoading, a.refreshAppliedCompare)
				compareHeaderIconButton("Cancel comparison", "Cancel comparison", closeIcon, false, a.resetComparePage)
			})
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if direction := a.compareDirection(); direction != "" {
				ui.Text(direction).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1), s.SingleLine(true)).Tooltip(direction)
			}
		})
		ui.Divider().Style(s.Width(s.Fill))
		ui.Column().Style(s.Grow(1), s.Padding(10, 12)).
			Role(ui.RoleRegion).Label(tr("Comparison results")).Children(func() {
			a.compareResults(theme)
		})
	})
}

// compareRefCaptions names the role of each ref. A hosting merge request is
// written source → target, the reverse of a diff's from → to, so the two
// inputs say which one is the branch being merged into.
func (a *app) compareRefCaptions() (from, to string) {
	if a.compare.mode == compareModeBranch {
		return "Base (merge target)", "Compare (changes to merge)"
	}
	return "From ref", "To ref"
}

// compareDirection says in one sentence what the two refs will show, or "" until
// both are chosen.
func (a *app) compareDirection() string {
	from, to := strings.TrimSpace(a.compare.from), strings.TrimSpace(a.compare.to)
	if from == "" || to == "" {
		return ""
	}
	from, to = shortCompareRevision(from), shortCompareRevision(to)
	if a.compare.mode == compareModeBranch {
		return trf("Shows what merging %[1]s into %[2]s would bring in.", to, from)
	}
	return trf("Shows every difference from %[1]s to %[2]s, including changes made on either side.", from, to)
}

// compareRefField is a ref input under the caption naming its role.
func (a *app) compareRefField(caption, label, placeholder string, value *string) ui.Element {
	c := ui.Current()
	theme := c.Theme()
	var input ui.Element
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
		ui.Text(tr(caption)).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1), s.SingleLine(true))
		ui.Row().Children(func() {
			input = a.compareRefInput(label, placeholder, value).Style(s.Grow(1))
		})
	})
	return input
}

// compareRefInput keeps revisions editable while offering known branches and
// tags. Unlike a closed combobox, an unmatched value is a valid Git revision.
func (a *app) compareRefInput(label, placeholder string, value *string) ui.Element {
	c := ui.Current()
	theme := c.Theme()
	combo := ui.ComboboxBase(value)
	// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Grow is an attribute now: put s.Grow(…) in the element's Style, given a signal or a function of the state
	input := combo.Input.Grow(1).Height(compareControlHeight).Padding(7, 10).
		Background(s.Palette.Surface).Border(1, s.Palette.Border).Radius(theme.Radius).
		Label(tr(label)).Placeholder(tr(placeholder)).AutoComplete(ui.AutoCompleteList)
	combo.Popup(func(panel ui.Element) {
		// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		panel.Padding(4).Background(s.Palette.Surface).Border(1, s.Palette.Border).Radius(theme.Radius)
		choices := a.compareRefChoices(*value, combo.Filtering())
		filterPopupList(theme, func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if len(choices) == 0 {
				ui.Row().Style(s.Padding(7, 10)).Children(func() {
					ui.Text(tr("No matches")).Style(s.TextColor(s.Palette.TextMuted))
				})
				return
			}
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for _, ref := range choices {
				// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
				item := combo.Item(ref).Padding(7, 10)
				if item.Highlighted() {
					item.Background(s.Palette.SurfaceHover)
				}
				item.Children(func() { ui.Text(ref).Style(s.SingleLine(true)).Tooltip(ref) })
			}
		})
	})
	// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
	if ref, ok := combo.Chosen(); ok {
		*value = ref
	}
	return input
}

// compareRefChoices lists familiar revisions on click and narrows them while
// the user types. Keep the list bounded for repositories with many refs.
func (a *app) compareRefChoices(typed string, filtering bool) []string {
	choices := make([]string, 0, 1+len(a.snapshot.Branches)+len(a.snapshot.Tags))
	seen := make(map[string]bool)
	add := func(ref string) {
		if ref != "" && !seen[ref] {
			seen[ref] = true
			choices = append(choices, ref)
		}
	}
	add("HEAD")
	add("HEAD~1")
	for _, branch := range a.snapshot.Branches {
		add("refs/heads/" + branch.Name)
	}
	for _, remote := range a.snapshot.Remotes {
		for _, branch := range remote.Branches {
			name := branch.RemoteName
			if name == "" {
				name = remote.Name
			}
			if name != "" && branch.Name != "" {
				add("refs/remotes/" + name + "/" + branch.Name)
			}
		}
	}
	for _, tag := range a.snapshot.Tags {
		add("refs/tags/" + tag.Name)
	}
	if filtering {
		needle := strings.ToLower(strings.TrimSpace(typed))
		if needle != "" {
			matched := choices[:0]
			for _, ref := range choices {
				if strings.Contains(strings.ToLower(ref), needle) {
					matched = append(matched, ref)
				}
			}
			choices = matched
		}
	}
	if len(choices) > 200 {
		choices = choices[:200]
	}
	return choices
}

func (a *app) compareResults(theme *ui.Theme) {
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch {
	case a.compare.filesLoading:
		ui.Row().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
			ui.Spinner().Label(tr("Loading comparison"))
			// TODO(mygo 1.0): .TextColor(theme.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(tr("Loading comparison…")).Style(s.TextColor(theme.TextMuted))
		})
		return
	case a.compare.filesError != "":
		ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(10)).Children(func() {
			ui.Text(tr("The comparison could not be read.")).Style(s.FontWeight(s.Bold))
			// TODO(mygo 1.0): .TextColor(theme.Danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(a.compare.filesError).Style(s.TextColor(theme.Danger), s.TextAlign(s.Center))
			navButton(tr("Try again")).OnClick(func() {
				a.beginCompare()
			})
		})
		return
	case a.compare.files == nil:
		a.emptyRegion("empty-compare", tr("Choose two refs, then Compare."), ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(6))).Children(func() {
			ui.Text(tr("Choose two refs, then Compare.")).Style(s.FontWeight(s.Bold))
			// TODO(mygo 1.0): .TextColor(theme.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(tr("Use branch names, tags, commit hashes, or revisions such as HEAD~3.")).
				Style(s.TextColor(theme.TextMuted))
		})
		return
	case len(a.compare.files) == 0 && !a.compareCommitsAvailable():
		a.emptyRegion("empty-compare", tr("No changes between these refs."), ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center))).Children(func() {
			// TODO(mygo 1.0): .TextColor(theme.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(tr("No changes between these refs.")).Style(s.TextColor(theme.TextMuted))
		})
		return
	}

	ui.Column().Style(s.Grow(1), s.Height(s.Fill), s.Gap(8)).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.compareCommitsAvailable() {
			// The result tabs and the account of the comparison share a row.
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
				a.compareResultTabs()
				ui.Box().Style(s.Grow(1))
				a.compareSummary()
			})
		} else {
			a.compareSummary()
		}
		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		switch {
		case a.compareEffectiveTab() != compareTabFiles:
			a.compareCommitsView(theme)
		case len(a.compare.files) == 0:
			ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				// TODO(mygo 1.0): .TextColor(theme.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(tr("No changes between these refs.")).Style(s.TextColor(theme.TextMuted))
			})
		default:
			a.compareFilesView(theme)
		}
	})
}

// compareFilesView is the file tab: the changed files and the chosen diff.
func (a *app) compareFilesView(theme *ui.Theme) {
	a.compare.fileRows = a.syncCompareFileRows()
	collapsiblePaneSplitNested(&a.compare.listWidth, &a.workspacePaneCollapsed[sectionCompare],
		"Expand list pane", func() {
			ui.Column().Style(s.Grow(1), s.Height(s.Fill), s.Gap(7), s.Padding(0, comparePaneDividerInset, 0, 0)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(7)).Children(func() {
					paneTitle(folderIcon, "Changed files")
					ui.Spacer().Style(s.Grow(1))
					ui.Badge(strconv.Itoa(len(a.compare.files)))
					a.fileTreeModeButton()
					paneCollapseButton(&a.workspacePaneCollapsed[sectionCompare], "Collapse list pane")
				})
				ui.Row().Style(s.Align(s.Center), s.Gap(7)).Children(func() {
					// TODO(mygo 1.0): ui.SearchField takes a signal in 1.0, not a pointer: keep a.compare.fileSearch in a *ui.Signal and pass it
					// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
					recordedField(ui.SearchField(&a.compare.fileSearch)).Bind(&a.sectionSearch[sectionCompare]).
						Label(tr("Search files")).Placeholder(tr("Search files")).Style(s.Grow(1))
					a.searchNavigationButtons(strings.TrimSpace(a.compare.fileSearch) != "")
					a.exportCompareDiffButton()
				})
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if len(a.compare.fileRows) == 0 {
					ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						// TODO(mygo 1.0): .TextColor(theme.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(tr("No files match this filter")).Style(s.TextColor(theme.TextMuted))
					})
					return
				}
				guides := treeGuideGroups(a.compare.fileRows)
				// TODO(mygo 1.0): .Rows is not in 1.0: see docs/ui/migration.md
				list := a.keyboardList(&a.compare.list, len(a.compare.fileRows)).Style(s.Grow(1)).Rows(func(row ui.ListRow) {
					item := a.compare.fileRows[row.Index]
					if item.isDirectory() {
						directory := a.fileTreeDirectoryRow(row.Context, fileTreeCompareScope, item, row.Selected(), func() {
							a.selectCompareFileRow(row.Index)
						})
						guides.decorate(directory, item, row)
						return
					}
					file := a.compare.files[item.source]
					services := row.Context.Services()
					// TODO(mygo 1.0): .Padding(float32(8 + 16*item.depth)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					fileRow := ui.Row(row.Context).Style(s.Gap(8), s.Align(s.Center), s.Padding(6, 8, 6, float32(8+16*item.depth)))
					a.pinDiffTabOnDoubleClick(fileRow, file.Path)
					guides.decorate(fileRow, item, row).Children(func() {
						fileTypeMark(row.Context, file.Path, 13, row.Selected())
						ui.Text(row.Context, item.name).Style(s.Grow(1), s.SingleLine(true)).Tooltip(file.Path)
						commitFileDiffStat(row.Context, file, row.Selected())
						statusSlot(row.Context, statusLetter(file.Status), rowStatusColor(theme, row, theme.Warning))
					}).ObserveInput(a.rightClickChooses(func() { a.selectCompareFileRow(row.Index) })).
						PopoverMenu(func(m *ui.Menu) { a.compareFileMenu(m, row.Index, services) })
				})
				if a.keyboardListChanged(&a.compare.list, list) {
					a.selectCompareFileRow(a.compare.selectedRow)
				}
				normalizeFileTreeRow(a.compare.fileRows, &a.compare.selectedRow, &a.compare.selected)
			})
		}, func() {
			ui.Column().Style(s.Grow(1), s.Height(s.Fill), s.Gap(7), s.Padding(0, 0, 0, comparePaneDividerInset)).Children(func() {
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if a.compare.selected < 0 || a.compare.selected >= len(a.compare.files) {
					a.emptyRegion("empty-compare-diff", tr("Select a file to see its diff."), ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center))).Children(func() {
						// TODO(mygo 1.0): .TextColor(theme.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(tr("Select a file to see its diff.")).Style(s.TextColor(theme.TextMuted))
					})
					return
				}
				file := a.compare.files[a.compare.selected]
				a.zenTabStrip()
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).
					Role(ui.RoleRegion).Label(tr("File diff")).Children(func() {
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if a.diffTabsVisible() {
						ui.Box().Style(s.Grow(1))
					} else {
						ui.Text(file.Path).Style(s.FontWeight(s.Bold), s.SingleLine(true), s.Grow(1)).Tooltip(file.Path)
					}
					a.compareDiffViewOptions(false)
				})
				a.requestCompareFileDiff()
				// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				switch {
				case a.compare.diffLoading:
					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.Spinner().Label(tr("Loading diff"))
						// TODO(mygo 1.0): .TextColor(theme.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(tr("Loading diff…")).Style(s.TextColor(theme.TextMuted))
					})
				case a.compare.diffError != "":
					// TODO(mygo 1.0): .TextColor(theme.Danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(a.compare.diffError).Style(s.TextColor(theme.Danger)).Selectable()
				case a.compare.diffState != nil:
					a.keyboardDiffViewer(a.compare.diffState)
				default:
					ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						// TODO(mygo 1.0): .TextColor(theme.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(tr("No textual diff")).Style(s.TextColor(theme.TextMuted))
					})
				}
			})
		})
}

// startCompareDiff reads one file's diff between two revisions with the
// options that produced the file list. key names what is being read, so a
// slower response for another file is dropped; token and generation reject
// responses for a previous comparison or repository.
func (a *app) startCompareDiff(key, from, to string, file repository.CommitFile) {
	if a.compare.diffKey == key {
		return
	}
	a.compare.diffKey = key
	a.compare.diffPatch = ""
	a.compare.diffState = nil
	a.compare.diffLoading = true
	a.compare.diffError = ""

	session := a.session
	generation := a.generation
	token := a.compare.token
	options := a.compare.appliedOptions
	layout, wrap := a.diffLayout(), a.diffWrap
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		diff, err := requireHistorySession(session).CompareFileDiff(ctx, from, to, file, options)
		var state *editor.DiffState
		if err == nil && (diff.Patch != "" || diff.OldText != "" || diff.NewText != "") {
			state, err = buildDiffState(layout, wrap, repository.File{Path: file.Path}, diff, options)
		}
		a.updateChanged(func() bool {
			if generation != a.generation || token != a.compare.token || a.compare.diffKey != key {
				return false
			}
			a.compare.diffLoading = false
			if err != nil {
				a.compare.diffError = safeError(err)
				return a.workspaceTab == sectionCompare
			}
			a.compare.diffPatch = diff.Patch
			a.compare.diffState = state
			return a.workspaceTab == sectionCompare
		})
	}()
}
