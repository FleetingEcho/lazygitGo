package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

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
func (a *app) backupBranchModal() {
	c := ui.Current()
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
	ui.Overlay(func() {
		back := ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.Justify(s.Center), s.Align(s.Center), s.Background(s.RGBA(0, 0, 0, 0.35))).Modal()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		back.Children(func() {
			panel := ui.Column().Style(s.Width(500), s.MaxWidth(s.Percent(92)), s.Padding(22), s.Gap(16), s.Background(s.Palette.
				Background), s.BorderWidth(1), s.BorderColor(s.Palette.
				Border), s.Radius(theme.Radius+4)).
				Role(ui.RoleDialog).Label(title).
				Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
						// TODO(mygo 1.0): .Background(s.Palette.Accent.Alpha(0.14)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(s.Width(34), s.Height(34), s.Radius(9), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.
							Accent.Alpha(0.14))).Children(func() {
							ui.Icon(branchIcon).Style(s.FontSize(18), s.TextColor(s.Palette.Accent))
						})
						ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
							ui.Text(title).Style(s.FontSize(17), s.FontWeight(s.Bold))
							ui.Text(subtitle).Style(s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.TextColor(s.Palette.
								TextMuted), s.FontSize(theme.FontSize-1)).Tooltip(subtitle)

						})
						iconButton("Close backup form", "Escape", closeIcon, false,
							func() { a.showBackupForm = false })
					})
					ui.Column().Style(s.Gap(4)).Children(func() {
						ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
							ui.Text(field).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
							a.backupInfoBadge()
						})
						// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.backupName in a *ui.Signal and pass it
						input := recordedField(ui.TextInput(&a.backupName)).
							Label(field).
							Placeholder(placeholder).
							AutoFocus()
						input.OnSubmit(func() {
							a.beginBackupBranch()
						})
						// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
						if problem != "" {
							ui.Text(problem).Style(s.TextColor(s.Palette.Danger), s.FontSize(theme.FontSize-1))
						}
					})
					ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
						ui.Box().Style(s.Grow(1))
						// TODO(mygo 1.0): this handler changes a.showBackupForm, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
						dialogSecondaryButton(tr("Cancel")).OnClick(func() {
							a.showBackupForm = false
						})
						navPrimaryButton(action).
							Disabled(a.actionBusy || strings.TrimSpace(a.backupName) == "" || problem != "").
							OnClick(func() {
								a.beginBackupBranch()
							})
					})
				})
			// TODO(mygo 1.0): PressedOutside() is gone: run the code in .OnPressOutside(func() { … })
			if panel.PressedOutside() || back.OverlayShortcut(0, ui.KeyEscape) {
				a.showBackupForm = false
			}
		})
	})
}

// backupStashedModal tells the user a copy of their changes is in a stash, and where.
func (a *app) backupStashedModal() {
	c := ui.Current()
	notice := a.backupStashed
	if !notice.open {
		return
	}
	theme := c.Theme()
	close := func() { a.backupStashed = backupStashNotice{} }
	ui.Overlay(func() {
		back := ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.Justify(s.Center), s.Align(s.Center), s.Background(s.RGBA(0, 0, 0, 0.35))).Modal()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		back.Children(func() {
			panel := ui.Column().Style(s.Width(500), s.MaxWidth(s.Percent(92)), s.Padding(22), s.Gap(16), s.Background(s.Palette.
				Background), s.BorderWidth(1), s.BorderColor(s.Palette.
				Border), s.Radius(theme.Radius+4)).
				Role(ui.RoleDialog).Label(tr("Changes saved to a stash"))
			panel.Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
					// TODO(mygo 1.0): .Background(s.Palette.Accent.Alpha(0.14)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(s.Width(34), s.Height(34), s.Radius(9), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.
						Accent.Alpha(0.14))).Children(func() {
						ui.Icon(branchIcon).Style(s.FontSize(18), s.TextColor(s.Palette.Accent))
					})
					ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
						ui.Text(tr("Changes saved to a stash")).Style(s.FontSize(17), s.FontWeight(s.Bold))
						ui.Text(trf("%s was backed up to %s.", notice.branch, notice.backup)).
							Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
					})
				})
				ui.Text(trf("A copy of the changes on %s was saved in a stash. Your working tree is untouched. You will find the copy on the Stash page as:", notice.branch)).
					Style(s.TextColor(s.Palette.TextMuted))
				// TODO(mygo 1.0): .Background(s.Palette.Accent.Alpha(0.12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Border(s.Palette.Accent.Alpha(0.3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(s.Padding(4, 8), s.Radius(theme.Radius), s.Background(s.Palette.
					Accent.Alpha(0.12)), s.BorderWidth(1), s.BorderColor(s.Palette.
					Accent.Alpha(0.3))).Children(func() {
					// TODO(mygo 1.0): .Font(a.settings.BufferFont) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(notice.name).Style(s.Font(a.settings.BufferFont))
				})
				ui.Row().Style(s.Align(s.Center), s.Gap(12), s.Justify(s.End)).Children(func() {
					dialogSecondaryButton(tr("Close")).OnClick(func() {
						close()
					})
					navPrimaryButton(tr("Open Stash")).OnClick(func() {
						close()
						a.setWorkspaceTab(sectionStash)
					})
				})
			})
			// TODO(mygo 1.0): PressedOutside() is gone: run the code in .OnPressOutside(func() { … })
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
func (a *app) backupInfoBadge() {
	// TODO(mygo 1.0): .Background(s.Palette.Accent.Alpha(0.10)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	badge := ui.Box().Style(s.Width(18), s.Height(18), s.Radius(9), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.Accent.Alpha(0.10))).
		Role(ui.RoleImage).Label(tr("About this backup"))
	badge.Children(func() {
		ui.Icon(infoIcon).Style(s.FontSize(12), s.TextColor(s.Palette.Accent))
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
	richTooltip(badge, richTip{Title: title, Body: body})
}
