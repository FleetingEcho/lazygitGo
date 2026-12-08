package app

import (
	"context"
	"errors"
	"os"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/workspace"
)

// homeWorktreePickerState owns an on-demand read of one repository from Home.
// Nothing scans every recent repository: the user explicitly chooses a source
// before a session is opened, and the token keeps a closed/replaced picker from
// accepting an older result.
type homeWorktreePickerState struct {
	open      bool
	dropdown  bool
	menuOpen  bool
	source    string
	location  workspace.Location
	worktrees []repository.Worktree
	loading   bool
	err       string
	token     uint64
}

func (a *app) openHomeWorktrees(source string) {
	source = strings.TrimSpace(source)
	if source == "" || a.opener == nil {
		return
	}
	state := &a.homeWorktrees
	state.token++
	token, generation := state.token, a.generation
	state.open = true
	state.dropdown = false
	state.source = source
	state.location = workspace.Location{}
	state.worktrees = nil
	state.loading = true
	state.err = ""
	go func() {
		defer a.recoverBackground()
		session, err := a.opener.Open(context.Background(), source)
		var snapshot repository.Snapshot
		var location workspace.Location
		if err == nil {
			snapshot, err = session.Snapshot(context.Background())
			location = openedLocation(session, snapshot, source)
			closeRepositorySession(session)
		}
		a.update(func() {
			if token != a.homeWorktrees.token || generation != a.generation || !a.homeWorktrees.open ||
				(a.homeWorktrees.dropdown && !a.homeWorktrees.menuOpen) {
				return
			}
			a.homeWorktrees.loading = false
			if err != nil {
				if a.homeWorktrees.dropdown && errors.Is(err, os.ErrNotExist) {
					a.homeWorktrees.err = tr("Repository folder no longer exists")
					return
				}
				a.homeWorktrees.err = safeError(err)
				return
			}
			a.homeWorktrees.location = location
			a.homeWorktrees.worktrees = append([]repository.Worktree(nil), snapshot.Worktrees...)
		})
	}()
}

func (a *app) closeHomeWorktrees() {
	a.homeWorktrees.open = false
	a.homeWorktrees.dropdown = false
	a.homeWorktrees.menuOpen = false
	a.homeWorktrees.token++
}

// hasOpenableLinkedWorktree distinguishes a useful quick-open menu from a
// repository whose records contain only its main or unavailable worktrees.
func hasOpenableLinkedWorktree(worktrees []repository.Worktree) bool {
	for _, worktree := range worktrees {
		if !worktree.Main && !worktree.Missing && strings.TrimSpace(worktree.Path) != "" {
			return true
		}
	}
	return false
}

// homeWorktreeMenu fills a recent card's compact dropdown. Its first build
// starts the read; later frames replace the busy item with the results while
// the menu stays open. Dismissing and reopening it reads the repository again.
func (a *app) homeWorktreeMenu(m *ui.Menu, source string) {
	state := &a.homeWorktrees
	reopen := !state.menuOpen || !state.dropdown || state.source != source
	state.dropdown = true
	// The first open is temporarily uncontrolled so sibling cards cannot steal
	// the shared binding. Record that their owner's menu is already opening.
	state.menuOpen = true
	if reopen {
		a.openHomeWorktrees(source)
		state.dropdown = true
	}
	m.MaxWidth(460)
	switch {
	case state.loading:
		m.Item(tr("Opening repository")).Disabled(true)
		return
	case state.err != "":
		m.Item(state.err).Disabled(true).Tooltip(state.err)
		return
	case !hasOpenableLinkedWorktree(state.worktrees):
		m.Item(tr("No linked worktrees")).Disabled(true)
		return
	}
	for _, worktree := range state.worktrees {
		worktree := worktree
		name := worktree.Name
		if strings.TrimSpace(name) == "" {
			name = repoName(worktree.Path)
		}
		label := name
		if worktree.Main {
			label += " · " + tr("Main worktree")
		} else if worktree.Branch != "" {
			label += " · " + worktree.Branch
		}
		if worktree.Missing {
			label += " · " + tr("Missing")
		}
		path := a.homeWorktreePath(worktree)
		m.Item(label).ID(path).Tooltip(path).Disabled(worktree.Missing || path == "").OnClick(func() {
			a.openHomeWorktree(worktree)
		})
	}
}

func (a *app) homeWorktreePath(worktree repository.Worktree) string {
	location := a.homeWorktrees.location
	location.Root = strings.TrimSpace(worktree.Path)
	if location.Valid() {
		return location.String()
	}
	return strings.TrimSpace(worktree.Path)
}

func (a *app) openHomeWorktree(worktree repository.Worktree) {
	path := a.homeWorktreePath(worktree)
	if path == "" || worktree.Missing {
		return
	}
	a.closeHomeWorktrees()
	a.openRecent(path)
}

// homeWorktreesModal opens an existing main or linked worktree without first
// replacing Home with its source repository. Remote paths retain their profile.
func (a *app) homeWorktreesModal() {
	c := ui.Current()
	state := &a.homeWorktrees
	if state.dropdown {
		return
	}
	a.repositoryFormModal(&state.open, 720, "Open worktree",
		"Choose a main or linked worktree to open", worktreesIcon, func() {
			// TODO(mygo 1.0): .FontSize(c.Theme().FontSize - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(state.source).Style(s.FontSize(c.Theme().FontSize-1), s.TextColor(s.Palette.
				TextMuted), s.SingleLine(true)).Tooltip(state.source)
			// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			switch {
			case state.loading:
				ui.Row().Style(s.Align(s.Center), s.Gap(10), s.Padding(18)).Children(func() {
					ui.Spinner().Label(tr("Opening repository"))
					ui.Text(tr("Opening repository")).Style(s.TextColor(s.Palette.TextMuted))
				})
			case state.err != "":
				ui.Text(state.err).Style(s.TextColor(s.Palette.Danger)).Selectable()
			case len(state.worktrees) == 0:
				ui.Text(tr("No worktrees found")).Style(s.TextColor(s.Palette.TextMuted))
			default:
				ui.ScrollView().Style(s.Height(300)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
						for _, worktree := range state.worktrees {
							worktree := worktree
							// TODO(mygo 1.0): .Radius(c.Theme().Radius) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							row := ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Padding(10), s.Background(s.Palette.
								Surface), s.BorderWidth(1), s.BorderColor(s.Palette.
								Border), s.Radius(c.Theme().Radius))
							row.Children(func() {
								ui.Icon(worktreesIcon).Style(s.FontSize(18), s.TextColor(s.Palette.Accent))
								ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
									ui.Row().Style(s.Align(s.Center), s.Gap(7)).Children(func() {
										name := worktree.Name
										if strings.TrimSpace(name) == "" {
											name = repoName(worktree.Path)
										}
										ui.Text(name).Style(s.FontWeight(s.Bold), s.SingleLine(true))
										if worktree.Main {
											ui.Badge(tr("Main worktree"))
										}
										if worktree.Branch != "" {
											ui.Badge(worktree.Branch)
										}
										if worktree.Missing {
											ui.Badge(tr("Missing"))
										}
									})
									// TODO(mygo 1.0): .FontSize(c.Theme().FontSize - 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text(worktree.Path).Style(s.FontSize(c.Theme().FontSize-2), s.TextColor(s.Palette.
										TextMuted), s.SingleLine(true)).Tooltip(worktree.Path)
								})
								button := navPrimaryButton(tr("Open")).Label(tr("Open worktree") + " " + worktree.Path).
									Disabled(worktree.Missing || strings.TrimSpace(worktree.Path) == "")
								button.OnClick(func() {
									a.openHomeWorktree(worktree)
								})
							})
						}
					})
				})
			}
			ui.Row().Style(s.Justify(s.End)).Children(func() {
				dialogSecondaryButton(tr("Cancel")).OnClick(func() {
					a.closeHomeWorktrees()
				})
			})
		})
}
