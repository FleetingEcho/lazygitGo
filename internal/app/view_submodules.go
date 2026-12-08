package app

import (
	"context"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func (a *app) beginAddSubmodule() {
	name := strings.TrimSpace(a.submoduleName)
	path := strings.TrimSpace(a.submodulePath)
	url := strings.TrimSpace(a.submoduleURL)
	a.beginRepositoryActionMessage(trf("Added submodule %s", name), "",
		func(ctx context.Context, session repository.Session) error {
			return session.AddSubmodule(ctx, name, path, url)
		}, func() {
			a.selectedSubmodule = selectedSubmoduleIndex(a.snapshot.Submodules, path)
			a.syncSubmoduleRow()
			a.submoduleName = ""
			a.submodulePath = ""
			a.submoduleURL = ""
			a.showSubmoduleForm = false
		})
}

func (a *app) confirmDeleteSelectedSubmodule() {
	if a.selectedSubmodule < 0 || a.selectedSubmodule >= len(a.snapshot.Submodules) {
		return
	}
	a.confirmDeleteSubmodule(a.snapshot.Submodules[a.selectedSubmodule])
}

func (a *app) confirmDeleteSubmodule(submodule repository.Submodule) {
	if a.actionBusy || a.session == nil {
		return
	}
	a.askConfirm(confirmRequest{
		title:        "Delete Submodule",
		message:      trf("Delete submodule %s?", submodule.Name),
		detail:       "The checkout and Git metadata will be removed, and the superproject changes will be staged.",
		confirmLabel: "Delete",
		destructive:  true,
		run: func() {
			a.beginRepositoryActionMessage(trf("Deleted submodule %s", submodule.Name), "",
				func(ctx context.Context, session repository.Session) error {
					return session.DeleteSubmodule(ctx, submodule.Path)
				}, nil)
		},
	})
}

func (a *app) visibleSubmodules() []int {
	rows := filteredSourceRows(len(a.snapshot.Submodules), a.submoduleFilter, func(source int) string {
		submodule := a.snapshot.Submodules[source]
		return strings.Join([]string{submodule.Name, submodule.Path, submodule.URL}, "\x00")
	})
	if !a.submoduleFilterState.applied.active() {
		return rows
	}
	return slicesKeep(rows, func(source int) bool {
		return submodulePasses(a.snapshot.Submodules[source], a.submoduleFilterState.applied)
	})
}

func (a *app) selectSubmoduleRow(row int) {
	selectFilteredRow(a.visibleSubmodules(), row, &a.selectedSubmoduleRow, &a.selectedSubmodule)
}

func (a *app) syncSubmoduleRow() {
	syncFilteredRow(a.visibleSubmodules(), &a.selectedSubmoduleRow, &a.selectedSubmodule)
}

// submoduleRowMenu is the right-click menu for a submodule row.
func (a *app) submoduleRowMenu(m *ui.Menu, row ui.ListRow) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_submodules.go
}

func (a *app) submoduleFormModal() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_submodules.go
}

func (a *app) submodulesView() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_submodules.go
}

// submoduleSubtitle is the line under a submodule's name: its path when that
// is not the name already, else where it is cloned from.
func submoduleSubtitle(submodule repository.Submodule) string {
	if submodule.Path != "" && submodule.Path != submodule.Name {
		return submodule.Path
	}
	return submodule.URL
}

// submoduleDetail is the right-hand card: what the submodule is, the actions on
// it, and the ones that reach every submodule.
func (a *app) submoduleDetail(submodule repository.Submodule) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_submodules.go
}

// submoduleCard groups related facts or actions on a quiet raised surface.
func (a *app) submoduleCard(content func()) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_submodules.go
}

// submoduleField is one labelled value with a button that copies it.
func (a *app) submoduleField(label, value, copyName string) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_submodules.go
}

func (a *app) updateSubmodules(paths []string, recursive, remote bool) {
	if a.actionBusy || a.session == nil {
		return
	}
	message := tr("Updated submodules")
	if remote {
		message = tr("Updated submodules to their remote tracking branches")
	}
	a.beginRepositoryActionMessage(message, "",
		func(ctx context.Context, session repository.Session) error {
			return session.UpdateSubmodules(ctx, paths, recursive, remote)
		}, nil)
}

func (a *app) syncSubmodules(paths []string) {
	if a.actionBusy || a.session == nil {
		return
	}
	a.beginRepositoryActionMessage(tr("Synchronized submodule URLs"), "",
		func(ctx context.Context, session repository.Session) error {
			return session.SyncSubmodules(ctx, paths)
		}, nil)
}

// confirmDeinitSubmodules empties one submodule's checkout (path "") or every
// one's. Work inside a checkout that was never pushed is lost, so it asks.
func (a *app) confirmDeinitSubmodules(path, name string) {
	if a.actionBusy || a.session == nil {
		return
	}
	message, done := tr("Deinitialize all submodules?"), tr("Deinitialized all submodules")
	var paths []string
	if path != "" {
		message, done = trf("Deinitialize submodule %s?", name), trf("Deinitialized submodule %s", name)
		paths = []string{path}
	}
	a.askConfirm(confirmRequest{
		title:        "Deinitialize",
		message:      message,
		detail:       "The checkout is emptied and changes in it that were never committed are lost. The submodule stays configured and can be initialized again.",
		confirmLabel: "Deinitialize",
		destructive:  true,
		run: func() {
			a.beginRepositoryActionMessage(done, "",
				func(ctx context.Context, session repository.Session) error {
					return session.DeinitSubmodules(ctx, paths)
				}, nil)
		},
	})
}

func (a *app) submoduleEditModal() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_submodules.go
}
