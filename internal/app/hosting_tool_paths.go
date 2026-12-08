package app

import (
	"errors"
	"strings"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/legacy/ui"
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

func (a *app) hostingToolPathsModal(c *ui.Context) {
	state := &a.hostingToolPaths
	if !state.open {
		return
	}
	a.refreshHostingToolPathChecks()
	theme := c.Theme()
	a.repositoryFormModal(c, &state.open, 600, "gh and glab paths", "", folderIcon, func() {
		ui.Column(c).Gap(8).Children(func() {
			recordedField(ui.TextInput(c, &state.value)).Label(tr("gh and glab paths")).
				Placeholder(tr(`"/opt/Git Tools/gh", /usr/local/bin/glab`)).AutoFocus()
			if state.parseErr != nil {
				ui.Text(c, tr("Wrap each quoted path in a pair of double quotes.")).FontSize(theme.FontSize - 1).TextColor(theme.Danger)
			}
			for _, entry := range state.entries {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					if entry.err != nil {
						ui.Icon(c, closeIcon).FontSize(12).TextColor(theme.Danger)
						ui.Text(c, entry.path+" · "+hostingToolPathProblem(entry.err)).
							FontSize(theme.FontSize - 1).TextColor(theme.Danger).SingleLine().Tooltip(entry.path)
						return
					}
					ui.Icon(c, commandSuccessIcon).FontSize(12).TextColor(theme.Success)
					ui.Text(c, entry.path+" · "+strings.Join(entry.found, ", ")).
						FontSize(theme.FontSize - 1).TextColor(theme.TextMuted).SingleLine().Tooltip(entry.path)
				})
			}
			for index, program := range []string{"gh", "glab"} {
				where := state.resolved[index]
				if where == "" {
					ui.Text(c, program+": "+tr("not found")).FontSize(theme.FontSize - 1).TextColor(theme.Warning)
					continue
				}
				ui.Row(c).Children(func() {
					a.monoChip(c, program+": "+where, theme.Success).MinHeight(18).Tooltip(where)
				})
			}
		})
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			cacheInfoBadge(c, "gh and glab paths", "Enter executable or folder paths separated by commas. Use double quotes around paths containing commas. SSH workspaces use gh and glab on the remote machine.")
			ui.Spacer(c)
			if dialogSecondaryButton(c, tr("Cancel")).Clicked() {
				state.open = false
			}
			if navPrimaryButton(c, tr("Save and reload")).Clicked() {
				a.saveHostingToolPaths()
			}
		})
	})
}
