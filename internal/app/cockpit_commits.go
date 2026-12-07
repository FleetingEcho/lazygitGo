package app

import (
	"fmt"
	"slices"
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
func (a *app) cockpitCommitBranchButton() {
	c := ui.Current()
	theme := c.Theme()
	state := &a.cockpit.commitBranch
	current := state.branch
	if current == "" {
		current = a.snapshot.Branch
	}
	button := navButtonBase().Style(s.Padding(4, 8), s.Gap(6), s.Align(s.Center), s.Radius(theme.Radius), s.Shrink(1), s.MinWidth(0)).
		Label(tr("Branch")).Tooltip(tr("Choose the branch whose commits are shown") + " · " + current)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if button.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		button.Background(s.Palette.SurfaceHover)
	}
	button.PopoverMenuButton(func(m *ui.Menu) {
		for _, branch := range a.snapshot.Branches {
			if branch.DetachedHead || branch.Name == "" {
				continue
			}
			// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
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
				// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
				state.scroll = ui.ScrollState{}
			}
		}
	})
	button.Children(func() {
		ui.Icon(branchIcon).Style(s.FontSize(14), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
		ui.Text(current).Style(s.FontSize(theme.FontSize-1), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
	})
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
	c := ui.Current()
	actions := func() {
		if _, loading, _ := a.cockpitHistoryCommits(); loading {
			ui.Spinner().Label(tr("Reading the history…"))
		}
		a.cockpitCommitBranchButton()
		if !a.sectionVisible(sectionHistory) {
			return
		}
		if cockpitTextLink(tr("View all"), tr("View all commit history"), tr("Commit history")) {
			a.setWorkspaceTab(sectionHistory)
		}
	}
	a.cockpitCardWithActions("commit-history", "Commit history", historyIcon, actions, func() {
		theme := c.Theme()
		commits, branchLoading, branchErr := a.cockpitHistoryCommits()
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if branchErr != "" {
			ui.Text(branchErr).Style(s.TextColor(s.Palette.Danger), s.FontSize(theme.FontSize-1))
			return
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(commits) == 0 {
			if branchLoading || summary.Repository.DetailsLoading {
				cockpitLoading(tr("Reading the history…"), 130)
				return
			}
			ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Text(tr("No commits yet")).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
			})
			return
		}
		if len(commits) > cockpitCommitHistoryLimit {
			commits = commits[:cockpitCommitHistoryLimit]
		}
		scroll := ui.ScrollView().Style(s.Width(s.Fill), s.MinWidth(0), s.Grow(1), s.Basis(0), s.MinHeight(cockpitCommitHistoryMinViewport), s.MaxHeight(cockpitCommitHistoryViewport)).TrackScroll(&a.cockpit.commitBranch.scroll)
		scroll.Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Padding(0, scrollbarGutter(theme), 0, 0)).Children(func() {
				// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				for index, commit := range commits {
					commit := commit
					// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
					c.Key(fmt.Sprintf("cockpit-commit:%d:%s", index, commit.Hash))
					subject := strings.TrimSpace(commit.Subject)
					if subject == "" {
						subject = commit.ShortHash
					}
					row := navButtonBase().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(9), s.Padding(3, 4), s.Align(s.Center), s.Overflow(s.Clip), s.Radius(theme.Radius)).Role(ui.RoleOption).Label(subject)
					// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
					if row.Hovered() {
						// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
						row.Background(s.Palette.SurfaceHover)
					}
					row.Children(func() {
						glyph, color := cockpitCommitGlyph(theme, commit)
						// TODO(mygo 1.0): .TextColor(color) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Icon(glyph).Style(s.FontSize(16), s.TextColor(color), s.NoShrink(true))
						ui.Column().Style(s.Gap(1), s.Grow(1), s.MinWidth(0)).Children(func() {
							ui.Text(subject).Style(s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.MinWidth(0))
							if meta := cockpitCommitHistoryMeta(commit, a.snapshot.Branch); meta != "" {
								ui.Text(meta).Style(s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.TextColor(s.Palette.
									TextMuted), s.FontSize(theme.FontSize-1))
							}
						})
					})
					row.OnClick(func() {
						a.showCommitInHistory(commit.Hash)
					})
				}
			})
		})
	})
}
