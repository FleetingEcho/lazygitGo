package app

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/legacy/ui"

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

// cockpitCommitBranch is the branch the card shows when it is not the checked
// out one, and the commits read for it.
type cockpitCommitBranch struct {
	branch    string
	loadedFor string
	commits   []repository.Commit
	loading   bool
	err       string
	token     uint64
	scroll    ui.ScrollState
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
func (a *app) cockpitCommitBranchButton(c *ui.Context) {
	theme := c.Theme()
	state := &a.cockpit.commitBranch
	current := state.branch
	if current == "" {
		current = a.snapshot.Branch
	}
	button := navButtonBase(c).Padding(4, 8).Gap(6).AlignItems(ui.Center).Radius(theme.Radius).Shrink(1).MinWidth(0).
		Label(tr("Branch")).Tooltip(tr("Choose the branch whose commits are shown") + " · " + current)
	if button.Hovered() {
		button.Background(theme.SurfaceHover)
	}
	button.PopoverMenuButton(func(m *ui.Menu) {
		for _, branch := range a.snapshot.Branches {
			if branch.DetachedHead || branch.Name == "" {
				continue
			}
			if m.Item(branch.Name).Checked(branch.Name == current).Chosen() && branch.Name != current {
				// Only this card's state changes; the rows it already holds stay
				// until the chosen branch's arrive. A read still in flight for
				// the old choice is dropped by the new token.
				// The rows on screen (the checked-out branch's the first time)
				// stay until the new ones arrive, so the card never collapses to
				// a loading line and reflows the page.
				shown, _, _ := a.cockpitHistoryCommits()
				// A copy of what the card shows, not a window onto the
				// snapshot's array, so it keeps no more than it displays.
				state.commits = slices.Clone(shown[:min(len(shown), cockpitCommitHistoryLimit)])
				state.loadedFor = ""
				state.branch, state.err, state.loading = branch.Name, "", false
				state.token++
				state.scroll = ui.ScrollState{}
			}
		}
	})
	button.Children(func() {
		ui.Icon(c, branchIcon).FontSize(14).TextColor(theme.TextMuted).Shrink(0)
		ui.Text(c, current).FontSize(theme.FontSize - 1).TextColor(theme.TextMuted).SingleLine().Ellipsis("…").MinWidth(0)
	})
}

// cockpitCommitGlyph distinguishes merges, tagged releases, branch tips and
// ordinary commits without inventing activity that is not in Git history.
func cockpitCommitGlyph(theme *ui.Theme, commit repository.Commit) (*ui.SVG, ui.Color) {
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
func (a *app) cockpitCommitHistoryCard(c *ui.Context, summary cockpitSummary) {
	actions := func() {
		if _, loading, _ := a.cockpitHistoryCommits(); loading {
			ui.Spinner(c).Label(tr("Reading the history…"))
		}
		a.cockpitCommitBranchButton(c)
		if !a.sectionVisible(sectionHistory) {
			return
		}
		if cockpitTextLink(c, tr("View all"), tr("View all commit history"), tr("Commit history")) {
			a.setWorkspaceTab(sectionHistory)
		}
	}
	a.cockpitCardWithActions(c, "commit-history", "Commit history", historyIcon, actions, func() {
		theme := c.Theme()
		commits, branchLoading, branchErr := a.cockpitHistoryCommits()
		if branchErr != "" {
			ui.Text(c, branchErr).TextColor(theme.Danger).FontSize(theme.FontSize - 1)
			return
		}
		if len(commits) == 0 {
			if branchLoading || summary.Repository.DetailsLoading {
				cockpitLoading(c, tr("Reading the history…"), 130)
				return
			}
			ui.Row(c).FillWidth().MinWidth(0).Grow(1).Center().Children(func() {
				ui.Text(c, tr("No commits yet")).TextColor(theme.TextMuted).FontSize(theme.FontSize - 1)
			})
			return
		}
		if len(commits) > cockpitCommitHistoryLimit {
			commits = commits[:cockpitCommitHistoryLimit]
		}
		scroll := ui.Scroll(c).FillWidth().MinWidth(0).
			Grow(1).Basis(0).MinHeight(cockpitCommitHistoryMinViewport).MaxHeight(cockpitCommitHistoryViewport).TrackScroll(&a.cockpit.commitBranch.scroll)
		scroll.Children(func() {
			ui.Column(c).FillWidth().MinWidth(0).Padding(0, scrollbarGutter(theme), 0, 0).Children(func() {
				for index, commit := range commits {
					commit := commit
					c.Key(fmt.Sprintf("cockpit-commit:%d:%s", index, commit.Hash))
					subject := strings.TrimSpace(commit.Subject)
					if subject == "" {
						subject = commit.ShortHash
					}
					row := navButtonBase(c).FillWidth().MinWidth(0).Gap(9).Padding(3, 4).
						AlignItems(ui.Center).Clip().Radius(theme.Radius).Role(ui.RoleOption).Label(subject)
					if row.Hovered() {
						row.Background(theme.SurfaceHover)
					}
					row.Children(func() {
						glyph, color := cockpitCommitGlyph(theme, commit)
						ui.Icon(c, glyph).FontSize(16).TextColor(color).Shrink(0)
						ui.Column(c).Gap(1).Grow(1).MinWidth(0).Children(func() {
							ui.Text(c, subject).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
							if meta := cockpitCommitHistoryMeta(commit, a.snapshot.Branch); meta != "" {
								ui.Text(c, meta).SingleLine().Ellipsis("…").MinWidth(0).
									TextColor(theme.TextMuted).FontSize(theme.FontSize - 1)
							}
						})
					})
					if row.Clicked() {
						a.showCommitInHistory(commit.Hash)
					}
				}
			})
		})
	})
}
