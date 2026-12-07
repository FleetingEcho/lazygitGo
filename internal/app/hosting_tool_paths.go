package app

import (
	"errors"
	"strings"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// hostingToolPathsUIState is the dialog where the user says where gh and glab
// are, for when the app cannot find them on its own.
type hostingToolPathsUIState struct {
	open  bool
	value string
	// checkedFor is the value the entries and resolved paths were computed
	// for, so the file system is read once per edit rather than every frame.
	checkedFor string
	checked    bool
	parseErr   error
	entries    []hostingToolPathEntry
	resolved   [2]string // gh, glab: where each would run from; "" when not found
}

type hostingToolPathEntry struct {
	path  string
	found []string
	err   error
}

// applyHostingToolPaths gives the hosting CLI lookup the saved locations.
func applyHostingToolPaths(settings appSettings) {
	paths, _ := repository.ParseHostingToolPaths(settings.HostingToolPaths)
	repository.SetHostingToolPaths(paths)
}

func (a *app) openHostingToolPaths() {
	a.hostingToolPaths = hostingToolPathsUIState{open: true, value: a.settings.HostingToolPaths}
}

// refreshHostingToolPathChecks re-reads the entries after an edit.
func (a *app) refreshHostingToolPathChecks() {
	state := &a.hostingToolPaths
	if state.checked && state.checkedFor == state.value {
		return
	}
	state.checked, state.checkedFor = true, state.value
	paths, err := repository.ParseHostingToolPaths(state.value)
	state.parseErr = err
	state.entries = state.entries[:0]
	for _, path := range paths {
		found, err := repository.CheckHostingToolPath(path)
		state.entries = append(state.entries, hostingToolPathEntry{path: path, found: found, err: err})
	}
	for index, program := range []string{"gh", "glab"} {
		state.resolved[index], _ = repository.ResolveHostingProgramWith(program, paths)
	}
}

// hostingToolPathProblem is the translated reason an entry cannot be used.
func hostingToolPathProblem(err error) string {
	switch {
	case errors.Is(err, repository.ErrToolPathMissing):
		return tr("Not found")
	case errors.Is(err, repository.ErrToolPathEmptyFolder):
		return tr("This folder contains neither gh nor glab")
	case errors.Is(err, repository.ErrToolPathWrongName):
		return tr("The file is not named gh or glab")
	case errors.Is(err, repository.ErrToolPathNotExecutable):
		return tr("The file is not executable")
	}
	return tr("Cannot be used")
}

func (a *app) saveHostingToolPaths() {
	state := &a.hostingToolPaths
	state.checked = false // check what is on disk now
	a.refreshHostingToolPathChecks()
	if state.parseErr != nil {
		return
	}
	for _, entry := range state.entries {
		if entry.err != nil {
			return
		}
	}
	a.settings.HostingToolPaths = strings.TrimSpace(state.value)
	applyHostingToolPaths(a.settings)
	a.saveSettings()
	state.open = false
	a.notifyTranslated("success", "gh and glab paths saved", "Pull requests are reloading with the new paths.")
	a.notifyHostingAccessChanged()
	a.reloadChangeRequestsAfterAccessChange()
}

func (a *app) hostingToolPathsModal() {
	c := ui.Current()
	state := &a.hostingToolPaths
	if !state.open {
		return
	}
	a.refreshHostingToolPathChecks()
	theme := c.Theme()
	a.repositoryFormModal(&state.open, 600, "gh and glab paths", "", folderIcon, func() {
		ui.Column().Style(s.Gap(8)).Children(func() {
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep state.value in a *ui.Signal and pass it
			recordedField(ui.TextInput(&state.value)).Label(tr("gh and glab paths")).
				Placeholder(tr(`"/opt/Git Tools/gh", /usr/local/bin/glab`)).AutoFocus()
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if state.parseErr != nil {
				ui.Text(tr("Wrap each quoted path in a pair of double quotes.")).Style(s.FontSize(theme.FontSize-1), s.TextColor(s.Palette.Danger))
			}
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for _, entry := range state.entries {
				ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					if entry.err != nil {
						ui.Icon(closeIcon).Style(s.FontSize(12), s.TextColor(s.Palette.Danger))
						ui.Text(entry.path+" · "+hostingToolPathProblem(entry.err)).
							Style(s.FontSize(theme.FontSize-1), s.TextColor(s.Palette.Danger), s.SingleLine(true)).Tooltip(entry.path)
						return
					}
					ui.Icon(commandSuccessIcon).Style(s.FontSize(12), s.TextColor(s.Palette.Success))
					ui.Text(entry.path+" · "+strings.Join(entry.found, ", ")).
						Style(s.FontSize(theme.FontSize-1), s.TextColor(s.Palette.TextMuted), s.SingleLine(true)).Tooltip(entry.path)
				})
			}
			for index, program := range []string{"gh", "glab"} {
				where := state.resolved[index]
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if where == "" {
					ui.Text(program+": "+tr("not found")).Style(s.FontSize(theme.FontSize-1), s.TextColor(s.Palette.Warning))
					continue
				}
				ui.Row().Children(func() {
					a.monoChip(program+": "+where, s.Palette.Success).Style(s.MinHeight(18)).Tooltip(where)
				})
			}
		})
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			cacheInfoBadge("gh and glab paths", "Enter executable or folder paths separated by commas. Use double quotes around paths containing commas. SSH workspaces use gh and glab on the remote machine.")
			ui.Spacer()
			// TODO(mygo 1.0): this handler changes state.open, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			dialogSecondaryButton(tr("Cancel")).OnClick(func() {
				state.open = false
			})
			navPrimaryButton(tr("Save and reload")).OnClick(func() {
				a.saveHostingToolPaths()
			})
		})
	})
}
