package app

import (
	"errors"
	"strings"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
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
	// uiport: stub. Original: git show a64f6cf:internal/app/hosting_tool_paths.go
}
