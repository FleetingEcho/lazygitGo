package app

import (
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// Store navigation only. No document text, diffs, commands, or checked boxes
// are needed to return to a view. Resolve identities against fresh data.
type workspacePosition struct {
	Section                            string
	History, Graph, BranchFilter       repository.CommitFilter
	HistoryDefault, GraphDefault       bool
	Branch, RemoteBranch, BranchSearch string
	BranchList                         branchListFilter
	Commit, FirstCommit, CommitFile    string
	Row, FirstRow                      int
	BranchCommit, BranchCommitFile     string
	BranchCommitRow                    int
	File, FileSearch                   string
	Staged, IgnoreUntracked            bool
	FileStatus                         changesStatusFilter
	FirstChange, FirstStaged           int
	DiffY                              *float64
	Code                               string
	Line, Column                       int
	CodeY                              float64
}

type workspaceResume struct {
	workspacePosition
	active, branchPending bool
	branchCommitPending   bool
	commitToken           uint64
}

func loadWorkspacePosition(dir string, session repository.Session, snapshot repository.Snapshot, path string) workspaceResume {
	if dir == "" || snapshot.Root == "" {
		return workspaceResume{}
	}
	location := openedLocation(session, snapshot, path)
	mode, ok := session.(interface{ JJ() bool })
	file := workspaceFile(dir, location.String(), ok && mode.JJ(), "position")
	var p workspacePosition
	if readWorkspaceData(file, &p) != nil || !slices.Contains(workspaceSectionIDs, p.Section) {
		return workspaceResume{}
	}
	if p.BranchCommit == "" && p.Section == workspaceSectionIDs[sectionBranches] {
		// Written before the branch's commit was kept from every page.
		p.BranchCommit, p.BranchCommitRow, p.BranchCommitFile = p.Commit, p.Row, p.CommitFile
	}
	p.dropDeepCommits()
	return workspaceResume{workspacePosition: p, active: true}
}

func (a *app) saveWorkspacePosition() {
	if !a.settings.RestoreWorkspace || a.state != stateReady || a.session == nil || a.editorOnlyWorkspace() ||
		a.workspaceTab < 0 || a.workspaceTab >= len(workspaceSectionIDs) {
		return
	}
	path := a.workspaceDataPath("position")
	if path == "" {
		return
	}
	selected := a.captureSelection("")
	p := workspacePosition{
		Section:        workspaceSectionIDs[a.workspaceTab],
		History:        pageCommitFilter(a.historyFilter.applied, sectionHistory),
		Graph:          pageCommitFilter(a.graphFilter.applied, sectionGraph),
		HistoryDefault: a.historyFilter.defaulted || a.historyFilter.pending,
		GraphDefault:   a.graphFilter.defaulted || a.graphFilter.pending,
		BranchFilter:   pageCommitFilter(a.branchFilter, sectionBranches),
		Branch:         selected.branch, RemoteBranch: a.selectedRemoteRef, BranchSearch: a.branchSearch, BranchList: a.branchListFilterApplied,
		File: selected.path, Staged: selected.staged, FileSearch: a.fileSearch, FileStatus: a.fileStatusFilter, IgnoreUntracked: a.ignoreUntracked,
	}
	saveDiff := func(state *editor.DiffState) {
		if state != nil && state.ViewportHeight() > 0 {
			y := state.ScrollY()
			p.DiffY = &y
		}
	}
	if branch := a.shownBranchName(); a.resume.branchCommitPending {
		// It closes before the commit was back: the next time has it again.
		p.BranchCommit, p.BranchCommitRow, p.BranchCommitFile = a.resume.BranchCommit, a.resume.BranchCommitRow, a.resume.BranchCommitFile
	} else if branch != "" && a.branchCommitsBranch == a.branchCommitsKey(branch) {
		p.BranchCommitRow = a.selectedBranchCommit
		p.BranchCommit = commitHashAt(a.branchCommits, p.BranchCommitRow)
		if p.BranchCommit != "" && a.branchCommitFilesHash == p.BranchCommit && a.selectedBranchCommitFile >= 0 && a.selectedBranchCommitFile < len(a.branchCommitFiles) {
			p.BranchCommitFile = a.branchCommitFiles[a.selectedBranchCommitFile].Path
		}
	}
	switch a.workspaceTab {
	case sectionHistory, sectionGraph:
		p.Row, p.Commit = a.selectedCommit, selected.commit
		p.FirstRow, _ = a.commitList.Visible()
		p.FirstCommit = commitHashAt(a.visibleCommits(), p.FirstRow)
		if p.Commit != "" && a.commitFilesHash == p.Commit && a.selectedCommitFile >= 0 && a.selectedCommitFile < len(a.commitFiles) {
			p.CommitFile = a.commitFiles[a.selectedCommitFile].Path
			if a.commitDiffHash == p.Commit && a.commitDiffPath == p.CommitFile {
				saveDiff(a.commitDiffState)
			}
		}
	case sectionBranches:
		p.Row, p.Commit, p.CommitFile = p.BranchCommitRow, p.BranchCommit, p.BranchCommitFile
		p.FirstRow, _ = a.branchCommitList.Visible()
		p.FirstCommit = commitHashAt(a.branchCommits, p.FirstRow)
		if p.CommitFile != "" && a.branchCommitDiffHash == p.Commit && a.branchCommitDiffPath == p.CommitFile {
			saveDiff(a.branchCommitDiffState)
		}
	case sectionChanges:
		p.FirstChange, _ = a.fileList.Visible()
		p.FirstStaged, _ = a.stagedList.Visible()
		if row, ok := a.selectedChange(); ok && a.diffKey == row.file.Path+"\x00"+row.sideKey() {
			saveDiff(a.diffState)
		}
	case sectionCode:
		if doc := a.activeCodeDocument(); doc != nil && doc.loaded && !doc.readOnly && !doc.binary && doc.state != nil {
			pos := doc.state.CursorPos()
			p.Code, p.Line, p.Column, p.CodeY = doc.path, pos.Line+1, pos.Col, doc.state.ScrollY()
		}
	}
	if err := writeWorkspaceData(path, p); err != nil && a.commandLog != nil {
		a.commandLog.Note(tr("Could not save workspace position") + " " + safeError(err))
	}
}

func (a *app) resumeWorkspace(fallback int) {
	p := &a.resume
	target := slices.Index(workspaceSectionIDs, p.Section)
	if target < 0 || !a.sectionVisible(target) {
		target = fallback
		p.Commit, p.DiffY = "", nil
	}
	a.fileSearch, a.ignoreUntracked = p.FileSearch, p.IgnoreUntracked
	if p.FileStatus <= changesStatusUntracked {
		a.fileStatusFilter = p.FileStatus
	}
	a.branchFilter = pageCommitFilter(p.BranchFilter, sectionBranches)
	a.branchSearch, a.branchListFilterApplied = p.BranchSearch, p.BranchList
	a.changeRows = a.changeRowsFrom(a.snapshot.Files)
	a.selectedFile = changeRowIndex(a.changeRows, p.File, p.Staged)
	if a.selectedFile < 0 {
		a.selectedFile = firstChangeFile(a.changeRows)
	}
	if target == sectionChanges {
		sections := a.changeSectionsOf(a.changeRows)
		queueScroll(&a.fileList, p.FirstChange, len(sections.changes))
		queueScroll(&a.stagedList, p.FirstStaged, len(sections.staged))
	}
	a.setWorkspaceTab(target)
	p.branchPending = true
	a.resumeBranch()
	if target == sectionGraph && p.Commit != "" {
		a.graphHeadSeen = a.snapshot.HeadHash
	}
	a.prepareResumeQuery(sectionHistory, p.History, p.HistoryDefault)
	a.prepareResumeQuery(sectionGraph, p.Graph, p.GraphDefault)
	// Keep the shared opening read when both pages follow the same branch.
	h, g := &a.historyFilter, &a.graphFilter
	if h.defaulted && g.defaulted && h.applied == g.applied {
		h.limit, g.limit = max(h.limit, g.limit), max(h.limit, g.limit)
		a.runCommitFilterQueries("", true, sectionHistory, sectionGraph)
	} else {
		for _, section := range []int{sectionHistory, sectionGraph} {
			if a.commitQueryFor(section).narrows() {
				a.runCommitFilter(section, "")
			}
		}
	}
	if isCommitSection(target) && p.Commit != "" {
		p.commitToken = a.commitQueryFor(target).token
	}
}

// A progressive open has no branch rows until the details snapshot arrives.
func (a *app) resumeBranch() {
	p := &a.resume
	if !p.branchPending || len(a.snapshot.Branches) == 0 && len(a.snapshot.Remotes) == 0 {
		return
	}
	p.branchPending = false
	a.selectedBranch = selectedBranchIndex(a.snapshot.Branches, p.Branch)
	a.selectedRemoteRef = p.RemoteBranch
	a.syncBranchRow()
	branch := a.selectedRemoteRef
	if branch == "" && a.selectedBranch >= 0 && a.selectedBranch < len(a.snapshot.Branches) {
		branch = a.snapshot.Branches[a.selectedBranch].Name
	}
	// On another page the commit waits for the branch's page to be shown.
	if p.BranchCommit != "" && branch != "" && (branch == p.Branch || branch == p.RemoteBranch) {
		a.branchCommitsKeep = p.BranchCommit
		p.branchCommitPending = true
		a.branchCommitsLimit = pageLimit(p.BranchCommitRow, p.branchFirstRow())
	}
}

// resumeDepth is how many commits down a list the chosen one is come back to.
// The list is read from its top to that commit, so a deeper one would make
// opening a repository slow: the list starts at its newest commit instead.
const resumeDepth = 500

// dropDeepCommits forgets the places that lie deeper than resumeDepth. A list
// scrolled far from its chosen commit comes back at that commit.
func (p *workspacePosition) dropDeepCommits() {
	if p.Row >= resumeDepth {
		p.Commit, p.CommitFile, p.Row, p.DiffY = "", "", 0, nil
	}
	if p.Commit == "" || p.FirstRow >= resumeDepth {
		p.FirstCommit, p.FirstRow = p.Commit, p.Row
	}
	if p.BranchCommitRow >= resumeDepth {
		p.BranchCommit, p.BranchCommitFile, p.BranchCommitRow = "", "", 0
	}
}

// pageLimit is how many commits to read to have both rows.
func pageLimit(row, firstRow int) int {
	return min(resumeDepth, max(0, row, firstRow)) + repository.SnapshotCommitLimit
}

// branchFirstRow is the row the branch's commits were scrolled to, which is
// kept for the page that was open alone.
func (p workspacePosition) branchFirstRow() int {
	if p.Section != workspaceSectionIDs[sectionBranches] {
		return 0
	}
	return p.FirstRow
}

func (a *app) prepareResumeQuery(target int, filter repository.CommitFilter, follow bool) {
	p := &a.resume
	q := a.commitQueryFor(target)
	filter = pageCommitFilter(filter, target)
	if follow {
		ref := a.followedRef()
		if ref == "" && a.snapshot.HeadHash != "" {
			ref = a.snapshot.Branch
			if a.snapshot.Head != "" {
				ref = "HEAD"
			}
		}
		filter = repository.CommitFilter{Branch: ref}
		q.defaulted, q.pending = ref != "", ref == ""
	}
	q.applied, q.draft, q.headHash = filter, filter, a.snapshot.HeadHash
	q.limit = repository.SnapshotCommitLimit
	// A cleared History normally uses the first snapshot page. Read the
	// requested depth directly when the selected commit may be further down.
	resuming := target == a.workspaceTab && p.Commit != ""
	q.all = filter.Branch == "" && (target == sectionGraph || resuming)
	if resuming {
		q.limit = pageLimit(p.Row, p.FirstRow)
	}
}

func queueScroll(list *listState, row, count int) {
	if count == 0 || row <= 0 {
		return
	}
	// The old element may still be attached until the next frame.
	list.pending, list.pendingRow, list.pendingAlign = true, min(row, count-1), s.Start
}

// ofBranch says the position was on the branch whose commits are read by name.
func (p workspacePosition) ofBranch(name string) bool {
	if p.RemoteBranch != "" {
		return name == "refs/remotes/"+p.RemoteBranch
	}
	return name == p.Branch
}

// resumeBranchCommit chooses the commit the branch's page had open.
func (a *app) resumeBranchCommit(commits []repository.Commit) {
	p := &a.resume
	if a.resumeCommit(sectionBranches, commits, &a.branchCommitList) {
		return
	}
	index := selectedCommitIndexNear(commits, p.BranchCommit, p.BranchCommitRow)
	if commitHashAt(commits, index) != p.BranchCommit {
		return
	}
	a.branchCommitList.Choose(index)
	queueScroll(&a.branchCommitList, index, len(commits))
	a.branchCommitFilesKeepPath = p.BranchCommitFile
}

func (a *app) resumeCommit(target int, commits []repository.Commit, list *listState) bool {
	p := &a.resume
	if a.workspaceTab != target || p.Section != workspaceSectionIDs[target] || p.Commit == "" {
		return false
	}
	index := selectedCommitIndexNear(commits, p.Commit, p.Row)
	if commitHashAt(commits, index) != p.Commit {
		return false
	}
	list.Choose(index)
	first := selectedCommitIndexNear(commits, p.FirstCommit, p.FirstRow)
	if commitHashAt(commits, first) != p.FirstCommit {
		first = index
	}
	queueScroll(list, first, len(commits))
	if target == sectionBranches {
		a.branchCommitFilesKeepPath = p.CommitFile
	} else if p.CommitFile != "" {
		a.historyDiffTarget = &historyDiffTarget{hash: p.Commit, path: p.CommitFile}
	}
	return true
}

func (a *app) resumeDiff(state *editor.DiffState, element ui.Element) {
	p := &a.resume
	if p.DiffY == nil || state.ViewportHeight() <= 0 || workspaceSectionIDs[a.workspaceTab] != p.Section {
		return
	}
	switch a.workspaceTab {
	case sectionChanges:
		row, ok := a.selectedChange()
		if state != a.diffState || !ok || row.file.Path != p.File || row.staged != p.Staged {
			return
		}
	case sectionHistory, sectionGraph:
		if state != a.commitDiffState || a.commitDiffHash != p.Commit || a.commitDiffPath != p.CommitFile {
			return
		}
	case sectionBranches:
		if state != a.branchCommitDiffState || a.branchCommitDiffHash != p.Commit || a.branchCommitDiffPath != p.CommitFile {
			return
		}
	default:
		return
	}
	leaveDiffScrolled(state)
	state.SetScrollY(max(0, *p.DiffY))
	p.DiffY = nil
	element.Repaint()
}
