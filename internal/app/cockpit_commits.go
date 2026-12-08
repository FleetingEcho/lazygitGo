package app

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// cockpitCommitHistoryLimit is how many commits the card reads and scrolls;
// the rest scroll inside a fixed viewport.
const (
	cockpitCommitHistoryLimit     = 30
	cockpitCommitHistoryRowHeight = 46
	// cockpitCommitHistoryViewport is a fixed height, not a share of the rows, so
	// the card keeps the height of the tiles beside it however many commits it
	// holds, and the page does not resize when the branch changes.
	cockpitCommitHistoryViewport = 4.5 * cockpitCommitHistoryRowHeight
	// cockpitCommitHistoryMinViewport is the least the list shows when the tiles
	// beside the card are short; the list never asks the card for more room than
	// its row gives it, so it scrolls inside the card instead of spilling out.
	cockpitCommitHistoryMinViewport = 2 * cockpitCommitHistoryRowHeight
)

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// cockpitCommitBranch is the branch the card shows when it is not the checked
// out one, and the commits read for it.
type cockpitCommitBranch struct {
	branch    string
	loadedFor string
	commits   []repository.Commit
	loading   bool
	err       string
	token     uint64
	scroll    *ui.ScrollState
}

// cockpitHistoryCommits is the commits of the chosen branch: the loaded History
// page for the checked-out branch, else a read of that branch started once.
func (a *app) cockpitHistoryCommits() (commits []repository.Commit, loading bool, errText string) {
	state := &a.cockpit.commitBranch
	if state.branch == "" || state.branch == a.snapshot.Branch {
		// The snapshot's own rows are shown; nothing is held for another branch.
		state.commits, state.loadedFor = nil, ""
		return a.snapshot.Commits, false, ""
	}
	if state.loadedFor != state.branch && !state.loading && state.err == "" {
		branch := state.branch
		session := a.session
		reader, ok := session.(branchCommitsSession)
		if session == nil || !ok {
			state.err = tr("This repository cannot list another branch's commits.")
			return nil, false, state.err
		}
		generation := a.generation
		ctx := a.repositoryWork.Context()
		state.loading = true
		state.token++
		token := state.token
		go func() {
			defer a.recoverBackground()
			read, err := reader.BranchCommits(ctx, branch, cockpitCommitHistoryLimit)
			a.updateChanged(func() bool {
				if generation != a.generation || token != state.token {
					return false
				}
				state.loading = false
				if err != nil {
					state.err = safeError(err)
				} else {
					state.commits, state.loadedFor = read, branch
				}
				return a.workspaceTab == sectionOverview
			})
		}()
	}
	if state.loadedFor == state.branch {
		return state.commits, false, ""
	}
	// The previous branch's rows stay until the new ones arrive, so the card
	// keeps its height and the cards around it do not move while it reads.
	return state.commits, state.loading, state.err
}

// cockpitCommitBranchButton names the branch the card shows and lists the local
// branches to switch to.
func (a *app) cockpitCommitBranchButton() {
	// uiport: stub. Original: git show a64f6cf:internal/app/cockpit_commits.go
}

// cockpitCommitGlyph distinguishes merges, tagged releases, branch tips and
// ordinary commits without inventing activity that is not in Git history.
func cockpitCommitGlyph(theme *ui.Theme, commit repository.Commit) (*ui.SVG, s.Color) {
	if len(commit.Tags) > 0 {
		return tagsIcon, theme.Warning
	}
	for _, ref := range commit.Refs {
		if ref.Kind == repository.CommitRefTag {
			return tagsIcon, theme.Warning
		}
	}
	if len(commit.Parents) > 1 {
		return mergeIcon, theme.Accent
	}
	for _, ref := range commit.Refs {
		if ref.Kind == repository.CommitRefBranch {
			return branchIcon, theme.Success
		}
	}
	if strings.HasPrefix(strings.ToLower(commit.Subject), "create") {
		return branchIcon, theme.Success
	}
	return graphIcon, theme.Accent
}

// cockpitCommitHistoryMeta puts the useful ref, compact age and short hash on
// the quiet second line. The current branch names a merge when Git supplied no
// decoration; ordinary commits need only their time and hash.
func cockpitCommitHistoryMeta(commit repository.Commit, currentBranch string) string {
	parts := make([]string, 0, 3)
	if len(commit.Tags) > 0 {
		parts = append(parts, strings.Join(commit.Tags, ", "))
	} else {
		decoration := ""
		for _, ref := range commit.Refs {
			if ref.Kind != repository.CommitRefBranch || ref.Name == "" {
				continue
			}
			decoration = ref.Name
			if ref.Head {
				break
			}
		}
		if decoration == "" && len(commit.Parents) > 1 {
			decoration = currentBranch
		}
		if decoration != "" {
			parts = append(parts, decoration)
		}
	}
	if when := relTime(commit.UnixTimestamp); when != "" {
		parts = append(parts, when)
	}
	shortHash := commit.ShortHash
	if shortHash == "" {
		shortHash = commit.Hash
		if len(shortHash) > 7 {
			shortHash = shortHash[:7]
		}
	}
	if shortHash != "" {
		parts = append(parts, shortHash)
	}
	return strings.Join(parts, " · ")
}

// cockpitCommitHistoryCard brings the repository's real, already-loaded
// History page into the Overview. It does not start another Git history scan.
func (a *app) cockpitCommitHistoryCard(summary cockpitSummary) {
	// uiport: stub. Original: git show a64f6cf:internal/app/cockpit_commits.go
}
