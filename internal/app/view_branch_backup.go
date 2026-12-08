package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"

	"github.com/egoist/mygo/legacy/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// backupBranchDefault is the name a backup starts with: backup/<branch>.
var errBackupUnsupported = errors.New("this repository cannot back up a branch here")

const backupBranchPrefix = "backup/"

// backupBranchDefault is backup/<branch>. The prefix is added every time, so
// backing up a backup gives backup/backup/<branch>, and so on.
func backupBranchDefault(source string) string { return backupBranchPrefix + source }

// backupBranchFreeName is the default name, or the first of name-2, name-3…
// that no branch has, so the dialog opens on a name that can be used.
func backupBranchFreeName(source string, branches []repository.Branch) string {
	base := backupBranchDefault(source)
	name := base
	for n := 2; backupNameProblem(name, branches) != "" && n < 1000; n++ {
		name = fmt.Sprintf("%s-%d", base, n)
	}
	return name
}

// backupNameProblem says why name cannot be a new local branch next to the
// existing ones, or "" when it can. A name clashes when a branch already has it,
// and also when one of them would have to be a directory of the other
// (backup and backup/x cannot both exist).
func backupNameProblem(name string, branches []repository.Branch) string {
	name = strings.TrimSpace(name)
	switch {
	case name == "":
		return ""
	case strings.ContainsAny(name, " \t\n~^:?*[\\") || strings.Contains(name, "..") || strings.Contains(name, "@{"),
		strings.HasPrefix(name, "-") || strings.HasPrefix(name, "/") || strings.HasSuffix(name, "/") ||
			strings.HasSuffix(name, ".") || strings.HasSuffix(name, ".lock") || strings.Contains(name, "//"):
		return trf("“%s” is not a valid branch name.", name)
	}
	for _, branch := range branches {
		switch {
		case branch.Name == name:
			return trf("A branch named %s already exists. Choose another name.", name)
		case strings.HasPrefix(branch.Name, name+"/"):
			return trf("%s exists as a folder of branches (for example %s). Choose another name.", name, branch.Name)
		case strings.HasPrefix(name, branch.Name+"/"):
			return trf("The branch %s already exists, so %s cannot be created beside it. Choose another name.", branch.Name, name)
		}
	}
	return ""
}

func (a *app) openBackupBranchForm(source string) {
	if a.actionBusy || source == "" {
		return
	}
	a.backupSource = source
	a.backupName = backupBranchFreeName(source, a.snapshot.Branches)
	a.backupPlain = false
	a.showBackupForm = true
}

// openCreateBranchHereForm is the same dialog for a plain new branch at source:
// no suggested name, and the branch is made without being checked out.
func (a *app) openCreateBranchHereForm(source string) {
	if a.actionBusy || source == "" {
		return
	}
	a.backupSource = source
	a.backupName = ""
	a.backupPlain = true
	a.showBackupForm = true
}

// backupStashNotice is what the dialog after a backup that stashed says.
type backupStashNotice struct {
	open                 bool
	branch, backup, name string
}

// backupStashesChanges says backing up source also saves a copy of the working
// tree's changes to a stash: only the checked-out branch has any, and a backup
// without them would not hold the work the user sees on it. The changes
// themselves are never moved.
func (a *app) backupStashesChanges(source string) bool {
	return !a.backupPlain && source != "" && source == a.snapshot.Branch && len(a.snapshot.Files) > 0
}

func (a *app) beginBackupBranch() {
	name := strings.TrimSpace(a.backupName)
	source := a.backupSource
	if a.actionBusy || name == "" || source == "" || backupNameProblem(name, a.snapshot.Branches) != "" {
		return
	}
	message := trf("Backed up %s to %s", source, name)
	if a.backupPlain {
		message = trf("Created branch %s", name)
	}
	stash := a.backupStashesChanges(source)
	var copied atomic.Bool
	stashMessage := name + " (uncommitted changes)"
	a.beginRepositoryActionMessage(message, "",
		func(ctx context.Context, session repository.Session) error {
			backup, ok := session.(repository.BranchBackupSession)
			if !ok {
				return errBackupUnsupported
			}
			if err := backup.BackupBranch(ctx, source, name); err != nil {
				return err
			}
			if !stash {
				return nil
			}
			// A copy only: the user's changes stay in their working tree. The
			// branch is backed up first, so a copy that fails leaves a backup
			// that exists.
			saved, err := backup.SaveChangesCopy(ctx, stashMessage)
			if err != nil {
				return fmt.Errorf("%s was backed up to %s, but a copy of its changes could not be stashed: %w", source, name, err)
			}
			copied.Store(saved)
			return nil
		}, func() {
			a.showBackupForm = false
			a.backupName, a.backupSource = "", ""
			if stash && copied.Load() {
				a.backupStashed = backupStashNotice{open: true, branch: source, backup: name, name: stashMessage}
				// The stash list is read after the action, and the choice the
				// refresh restores is the old one: the Stash page chooses the
				// new stash itself once it is listed.
				a.pendingStashSelect = stashMessage
			}
		})
}

// backupBranchModal asks for the name of the backup of one branch. The branch
// is copied where it stands: nothing is checked out.
func (a *app) backupBranchModal(c *ui.Context) {
	if !a.showBackupForm {
		return
	}
	theme := c.Theme()
	title, subtitle, field, action := tr("Backup branch"), trf("Save a copy of %s as a new branch.", a.backupSource), tr("Backup branch name"), tr("Create backup")
	placeholder := backupBranchDefault(a.backupSource)
	if a.backupPlain {
		title, subtitle, field, action = tr("Create Branch"), trf("Create a new branch at %s without switching to it.", a.backupSource), tr("Branch name"), tr("Create branch")
		placeholder = tr("feature/my-branch")
	}
	problem := backupNameProblem(a.backupName, a.snapshot.Branches)
	ui.Overlay(c, func() {
		back := ui.Row(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).
			Justify(ui.Center).AlignItems(ui.Center).
			Background(ui.RGBA(0, 0, 0, 0.35)).Modal()
		modalEnter(c, back)
		a.registerTerminalModalShortcuts(back)
		back.Children(func() {
			panel := ui.Column(c).Width(500).MaxWidthPercent(92).
				Padding(22).Gap(16).Background(theme.Background).
				Border(1, theme.Border).Radius(theme.Radius + 4).
				Role(ui.RoleDialog).Label(title).
				Children(func() {
					ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
						ui.Box(c).Size(34, 34).Radius(9).Center().
							Background(theme.Accent.Alpha(0.14)).Children(func() {
							ui.Icon(c, branchIcon).FontSize(18).TextColor(theme.Accent)
						})
						ui.Column(c).Gap(2).Grow(1).Children(func() {
							ui.Text(c, title).FontSize(17).Bold()
							ui.Text(c, subtitle).SingleLine().Ellipsis("…").MinWidth(0).Tooltip(subtitle).
								TextColor(theme.TextMuted).FontSize(theme.FontSize - 1)
						})
						iconButton(c, "Close backup form", "Escape", closeIcon, false,
							func() { a.showBackupForm = false })
					})
					ui.Column(c).Gap(4).Children(func() {
						ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
							ui.Text(c, field).TextColor(theme.TextMuted).
								FontSize(theme.FontSize - 1)
							a.backupInfoBadge(c)
						})
						input := recordedField(ui.TextInput(c, &a.backupName)).
							Label(field).
							Placeholder(placeholder).
							AutoFocus()
						if input.Submitted() {
							a.beginBackupBranch()
						}
						if problem != "" {
							ui.Text(c, problem).TextColor(theme.Danger).FontSize(theme.FontSize - 1)
						}
					})
					ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
						ui.Box(c).Grow(1)
						if dialogSecondaryButton(c, tr("Cancel")).Clicked() {
							a.showBackupForm = false
						}
						if navPrimaryButton(c, action).
							Disabled(a.actionBusy || strings.TrimSpace(a.backupName) == "" || problem != "").
							Clicked() {
							a.beginBackupBranch()
						}
					})
				})
			if panel.PressedOutside() || back.OverlayShortcut(0, ui.KeyEscape) {
				a.showBackupForm = false
			}
		})
	})
}

// backupStashedModal tells the user a copy of their changes is in a stash, and where.
func (a *app) backupStashedModal(c *ui.Context) {
	notice := a.backupStashed
	if !notice.open {
		return
	}
	theme := c.Theme()
	close := func() { a.backupStashed = backupStashNotice{} }
	ui.Overlay(c, func() {
		back := ui.Row(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).
			Justify(ui.Center).AlignItems(ui.Center).
			Background(ui.RGBA(0, 0, 0, 0.35)).Modal()
		modalEnter(c, back)
		a.registerTerminalModalShortcuts(back)
		back.Children(func() {
			panel := ui.Column(c).Width(500).MaxWidthPercent(92).
				Padding(22).Gap(16).Background(theme.Background).
				Border(1, theme.Border).Radius(theme.Radius + 4).
				Role(ui.RoleDialog).Label(tr("Changes saved to a stash"))
			panel.Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
					ui.Box(c).Size(34, 34).Radius(9).Center().
						Background(theme.Accent.Alpha(0.14)).Children(func() {
						ui.Icon(c, branchIcon).FontSize(18).TextColor(theme.Accent)
					})
					ui.Column(c).Gap(2).Grow(1).Children(func() {
						ui.Text(c, tr("Changes saved to a stash")).FontSize(17).Bold()
						ui.Text(c, trf("%s was backed up to %s.", notice.branch, notice.backup)).
							TextColor(theme.TextMuted).FontSize(theme.FontSize - 1)
					})
				})
				ui.Text(c, trf("A copy of the changes on %s was saved in a stash. Your working tree is untouched. You will find the copy on the Stash page as:", notice.branch)).
					TextColor(theme.TextMuted)
				ui.Box(c).Padding(4, 8).Radius(theme.Radius).
					Background(theme.Accent.Alpha(0.12)).Border(1, theme.Accent.Alpha(0.3)).Children(func() {
					ui.Text(c, notice.name).Font(a.settings.BufferFont)
				})
				ui.Row(c).AlignItems(ui.Center).Gap(12).Justify(ui.End).Children(func() {
					if dialogSecondaryButton(c, tr("Close")).Clicked() {
						close()
					}
					if navPrimaryButton(c, tr("Open Stash")).Clicked() {
						close()
						a.setWorkspaceTab(sectionStash)
					}
				})
			})
			if panel.PressedOutside() || back.OverlayShortcut(0, ui.KeyEscape) {
				close()
			}
		})
	})
}

// selectStashNamed chooses the newest stash whose message holds name, so the
// Stash page opens on the stash a backup just made rather than on the old
// choice. A search or filter that hides it is cleared first.
func (a *app) selectStashNamed(name string) bool {
	source := -1
	for i, stash := range a.snapshot.Stashes {
		if strings.Contains(stash.Name, name) {
			source = i
			break
		}
	}
	if source < 0 {
		return false
	}
	row := slices.Index(a.visibleStashes(), source)
	if row < 0 {
		a.stashFilter = ""
		a.clearListFilter(&a.stashFilterState, a.stashFilterSpec())
		row = slices.Index(a.visibleStashes(), source)
	}
	if row < 0 {
		return false
	}
	a.selectStashRow(row)
	a.stashList.ScrollIntoView(row)
	return true
}

// backupInfoBadge holds what the dialog used to spell out under its field: it
// opens on hover instead of taking room.
func (a *app) backupInfoBadge(c *ui.Context) {
	theme := c.Theme()
	badge := ui.Box(c).Size(18, 18).Radius(9).Center().Background(theme.Accent.Alpha(0.10)).
		Role(ui.RoleImage).Label(tr("About this backup"))
	badge.Children(func() {
		ui.Icon(c, infoIcon).FontSize(12).TextColor(theme.Accent)
	})
	body := tr("The branch is copied where it stands. Nothing is checked out and you stay on your current branch.")
	title := tr("About this backup")
	if a.backupPlain {
		title = tr("About this branch")
		body = tr("The new branch starts at the commit you chose. Nothing is checked out and you stay on your current branch.")
	}
	if a.backupStashesChanges(a.backupSource) {
		body += "\n" + tr("The uncommitted changes on this branch are also copied to a stash. Your working tree stays as it is.")
	}
	richTooltip(c, badge, richTip{Title: title, Body: body})
}
