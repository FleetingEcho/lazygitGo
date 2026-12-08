package app

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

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
	list        listState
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

// compareFileMenu is the context menu of a compared file's row. A comparison
// spans two revisions rather than one commit, so it offers the actions that
// need no commit: the checked-out file, its blame and history, and its paths.
func (a *app) compareFileMenu(m *ui.Menu, row int, services uiServices) {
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
	// uiport: stub. Original: git show a64f6cf:internal/app/compare.go
}

// compareDiffViewOptions keeps the patch-read and presentation actions in one
// compact title-bar group, followed by download and fullscreen.
func (a *app) compareDiffViewOptions(fullscreen bool) {
	// uiport: stub. Original: git show a64f6cf:internal/app/compare.go
}

const (
	compareControlHeight    float32 = 32
	comparePaneDividerInset float32 = 8
)

// swapRefsTooltip says what swapping does in each mode: the two read the
// direction very differently, which the icon alone cannot show.
const swapRefsTooltip = "Swap the From and To refs.\nBranch changes: shows what To added since the refs diverged, so swapping shows the other side's changes.\nExact difference: compares the same two ends, so swapping only reverses additions and deletions."

func compareHeaderIconButton(label, tooltip string, icon *ui.SVG, disabled bool, run func()) {
	// uiport: stub. Original: git show a64f6cf:internal/app/compare.go
}

func (a *app) comparePage() {
	// uiport: stub. Original: git show a64f6cf:internal/app/compare.go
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
	// uiport: stub. Original: git show a64f6cf:internal/app/compare.go
	return *new(ui.Element)
}

// compareRefInput keeps revisions editable while offering known branches and
// tags. Unlike a closed combobox, an unmatched value is a valid Git revision.
func (a *app) compareRefInput(label, placeholder string, value *string) ui.Element {
	// uiport: stub. Original: git show a64f6cf:internal/app/compare.go
	return *new(ui.Element)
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
	// uiport: stub. Original: git show a64f6cf:internal/app/compare.go
}

// compareFilesView is the file tab: the changed files and the chosen diff.
func (a *app) compareFilesView(theme *ui.Theme) {
	// uiport: stub. Original: git show a64f6cf:internal/app/compare.go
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
