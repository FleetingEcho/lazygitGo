package app

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/legacy/ui"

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
	submodule, ok := sourceRow(a.visibleSubmodules(), a.snapshot.Submodules, row.Index)
	if !ok {
		return
	}
	if m.Item(tr("Initialize / update")).Shortcut(a.menuKey("Submodules", 0, ui.KeyU)).Disabled(a.actionBusy).Chosen() {
		a.selectSubmoduleRow(row.Index)
		a.updateSelectedSubmodule()
	}
	if m.Item(tr("Update recursively")).Disabled(a.actionBusy).Chosen() {
		a.updateSubmodules([]string{submodule.Path}, true, false)
	}
	if m.Item(tr("Update to remote tracking branch")).Disabled(a.actionBusy).Chosen() {
		a.updateSubmodules([]string{submodule.Path}, false, true)
	}
	if m.Item(tr("Sync URL from .gitmodules")).Disabled(a.actionBusy).Chosen() {
		a.syncSubmodules([]string{submodule.Path})
	}
	if m.Item(tr("Edit URL…")).Disabled(a.actionBusy).Chosen() {
		a.selectSubmoduleRow(row.Index)
		a.submoduleEditPath, a.submoduleEditURL = submodule.Path, submodule.URL
		a.showSubmoduleEdit = true
	}
	if m.Item(tr("Deinitialize")).Disabled(a.actionBusy).Chosen() {
		a.confirmDeinitSubmodules(submodule.Path, submodule.Name)
	}
	m.Separator()
	if m.Item(tr("Update all recursively")).Disabled(a.actionBusy).Chosen() {
		a.updateSubmodules(nil, true, false)
	}
	if m.Item(tr("Sync all submodule URLs")).Disabled(a.actionBusy).Chosen() {
		a.syncSubmodules(nil)
	}
	if m.Item(tr("Deinitialize all submodules")).Disabled(a.actionBusy).Chosen() {
		a.confirmDeinitSubmodules("", "")
	}
	m.Separator()
	if m.Item(tr("Delete submodule")).Shortcut(a.menuKey("Submodules", 0, ui.KeyD)).Disabled(a.actionBusy).Chosen() {
		a.selectSubmoduleRow(row.Index)
		a.confirmDeleteSubmodule(submodule)
	}
}

func (a *app) submoduleFormModal(c *ui.Context) {
	a.repositoryFormModal(c, &a.showSubmoduleForm, 600, "Add Submodule",
		"Vendor another repository inside this one.", submodulesIcon, func() {
			ui.Row(c).Gap(10).Children(func() {
				recordedField(ui.TextInput(c, &a.submoduleName)).Label(tr("Submodule name")).
					Placeholder(tr("library")).Grow(1).AutoFocus()
				recordedField(ui.TextInput(c, &a.submodulePath)).Label(tr("Checkout path")).
					Placeholder(tr("vendor/library")).Grow(1)
			})
			recordedField(ui.TextInput(c, &a.submoduleURL)).Label(tr("Repository URL")).
				Placeholder(tr("git@example.com:team/library.git"))
			ui.Row(c).Justify(ui.End).Gap(8).Children(func() {
				if dialogSecondaryButton(c, tr("Cancel")).Disabled(a.actionBusy).Clicked() {
					a.showSubmoduleForm = false
				}
				invalid := strings.TrimSpace(a.submoduleName) == "" ||
					strings.TrimSpace(a.submodulePath) == "" || strings.TrimSpace(a.submoduleURL) == ""
				if navPrimaryButton(c, tr("Add submodule")).Disabled(a.actionBusy || invalid).Clicked() {
					a.beginAddSubmodule()
				}
			})
		})
}

func (a *app) submodulesView(c *ui.Context) {
	theme := c.Theme()
	ui.Column(c).Grow(1).Gap(10).Children(func() {
		a.collapsibleContentPaneSplit(c, &a.filePaneWidth, &a.workspacePaneCollapsed[sectionSubmodules],
			"Expand list pane", func() {
				islandCard(c, ui.Column(c).Grow(1).Gap(8).Padding(12)).Children(func() {
					paneTitleAction(c, submodulesIcon, "Configured submodules",
						a.repositoryRefresh("Refresh submodules", "Read the submodules again (F5)"), "Add submodule",
						"Vendor another repository", a.actionBusy, func() { a.showSubmoduleForm = true }, func() {
							a.listFilterButton(c, &a.submoduleFilterState, a.submoduleFilterSpec())
						}, func() {
							paneCollapseButton(c, &a.workspacePaneCollapsed[sectionSubmodules], "Collapse list pane")
						})
					a.listFilterChip(c, &a.submoduleFilterState, a.submoduleFilterSpec())
					if len(a.snapshot.Submodules) == 0 {
						ui.Column(c).Grow(1).Center().Gap(8).Children(func() {
							ui.Icon(c, submodulesIcon).FontSize(22).TextColor(theme.TextMuted)
							ui.Text(c, tr("No submodules")).TextColor(theme.TextMuted)
						})
						return
					}
					visible := a.visibleSubmodules()
					listSearchField(c, &a.sectionSearch[sectionSubmodules], &a.submoduleFilter,
						"Search submodules", "Filter by name, path, or URL",
						len(visible), len(a.snapshot.Submodules), func() { a.selectSubmoduleRow(0) })
					visible = a.visibleSubmodules()
					if len(visible) == 0 {
						listSearchEmpty(c, "No submodules match this search")
						return
					}
					list := a.keyboardList(c, &a.submoduleList, len(visible)).Grow(1).Rows(func(row ui.ListRow) {
						submodule, _ := sourceRow(visible, a.snapshot.Submodules, row.Index)
						// A submodule row reads like a commit row: a mark at the left,
						// the name, and what tells it apart under it.
						ui.Row(row.Context).Gap(10).AlignItems(ui.Center).
							Padding(8, 8+scrollbarGutter(theme), 8, 8).Children(func() {
							tint, mark := theme.Accent.Alpha(0.14), theme.Accent
							if row.Selected() {
								tint, mark = theme.AccentText.Alpha(0.2), theme.AccentText
							}
							ui.Box(row.Context).Size(28, 28).Radius(7).Shrink(0).Center().
								Background(tint).Children(func() {
								ui.Icon(row.Context, submodulesIcon).FontSize(15).TextColor(mark)
							})
							ui.Column(row.Context).Gap(2).Grow(1).MinWidth(0).Children(func() {
								ui.Text(row.Context, submodule.Name).SingleLine().MinWidth(0).Tooltip(submodule.Name)
								if subtitle := submoduleSubtitle(submodule); subtitle != "" {
									ui.Text(row.Context, subtitle).TextColor(secondaryRowColor(theme, row)).
										SingleLine().MinWidth(0).Tooltip(subtitle)
								}
							})
						}).ObserveInput(a.rightClickChooses(func() {
							if a.selectedSubmoduleRow != row.Index {
								a.selectSubmoduleRow(row.Index)
							}
						})).PopoverMenu(func(m *ui.Menu) { a.submoduleRowMenu(m, row) })
					})
					if a.keyboardListChanged(&a.submoduleList, list) {
						a.selectSubmoduleRow(a.selectedSubmoduleRow)
					}
					normalizeFilteredRow(visible, &a.selectedSubmoduleRow, &a.selectedSubmodule)
				})
			}, func() {
				islandCard(c, ui.Column(c).Grow(1).Gap(14).Padding(16)).Children(func() {
					if a.selectedSubmodule < 0 || a.selectedSubmodule >= len(a.snapshot.Submodules) {
						a.emptyRegion(c, "empty-submodule", tr("Select a submodule"), ui.Column(c).Grow(1).Center()).Children(func() {
							ui.Text(c, tr("Select a submodule")).TextColor(theme.TextMuted)
						})
						return
					}
					a.submoduleDetail(c, a.snapshot.Submodules[a.selectedSubmodule])
				})
			})
	})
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
func (a *app) submoduleDetail(c *ui.Context, submodule repository.Submodule) {
	theme := c.Theme()
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
		ui.Box(c).Size(34, 34).Radius(9).Shrink(0).Center().
			Background(theme.Accent.Alpha(0.14)).Children(func() {
			ui.Icon(c, submodulesIcon).FontSize(18).TextColor(theme.Accent)
		})
		ui.Column(c).Gap(2).Grow(1).MinWidth(0).Children(func() {
			title := ui.Text(c, submodule.Name).FontSize(18).Bold().SingleLine().MinWidth(0).Tooltip(submodule.Name)
			// The title is text worth taking: a double click copies it.
			if title.DoubleClicked() {
				a.notifyCopied(c.Services(), "title", submodule.Name)
			}
			ui.Text(c, tr("Submodule")).TextColor(theme.TextMuted).FontSize(theme.FontSize - 1)
		})
	})
	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
		iconTextButtonState(c, "Initialize / update", "Check out the commit the superproject records", pullIcon,
			true, a.actionBusy, a.updateSelectedSubmodule)
		iconTextButtonState(c, "Update to remote", "Move to the tip of the submodule's remote tracking branch", fetchIcon,
			false, a.actionBusy, func() { a.updateSubmodules([]string{submodule.Path}, false, true) })
		toolbarSeparator(c)
		iconButton(c, "Update recursively", "Update this submodule and the submodules inside it", refreshIcon, a.actionBusy, func() {
			a.updateSubmodules([]string{submodule.Path}, true, false)
		})
		iconButton(c, "Sync URL", "Copy this submodule's URL from .gitmodules into the repository's config", updateIcon, a.actionBusy, func() {
			a.syncSubmodules([]string{submodule.Path})
		})
		iconButton(c, "Show in file manager", "Show the checkout in the file manager", folderOpenIcon,
			a.actionBusy || a.location.IsRemote(), func() {
				revealSavedFile(filepath.Join(a.snapshot.Root, filepath.FromSlash(submodule.Path)))
			})
		toolbarSeparator(c)
		iconButton(c, "Delete", "Remove this submodule and stage the change", trashIcon, a.actionBusy, a.confirmDeleteSelectedSubmodule)
	})
	a.submoduleCard(c, func() {
		a.submoduleField(c, "Path", submodule.Path, "submodule path")
		a.submoduleField(c, "Repository URL", submodule.URL, "submodule URL")
	})
	a.submoduleCard(c, func() {
		ui.Text(c, tr("Every submodule")).Bold().FontSize(theme.FontSize - 1)
		ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			iconTextButtonState(c, "Update all recursively", "Update every submodule and the ones inside them", refreshIcon,
				false, a.actionBusy, func() { a.updateSubmodules(nil, true, false) })
			iconTextButtonState(c, "Sync all URLs", "Copy every submodule's URL from .gitmodules into the config", updateIcon,
				false, a.actionBusy, func() { a.syncSubmodules(nil) })
		})
	})
	ui.Spacer(c).Grow(1)
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
		ui.Icon(c, infoIcon).FontSize(14).TextColor(theme.TextMuted)
		ui.Text(c, tr("Submodule changes are committed in the superproject.")).
			TextColor(theme.TextMuted).FontSize(theme.FontSize - 1).Grow(1)
	})
}

// submoduleCard groups related facts or actions on a quiet raised surface.
func (a *app) submoduleCard(c *ui.Context, content func()) {
	theme := c.Theme()
	ui.Column(c).FillWidth().Gap(10).Padding(12).Background(theme.Surface).
		Border(1, theme.Border).Radius(theme.Radius + 2).Children(content)
}

// submoduleField is one labelled value with a button that copies it.
func (a *app) submoduleField(c *ui.Context, label, value, copyName string) {
	theme := c.Theme()
	ui.Column(c).FillWidth().Gap(3).Children(func() {
		ui.Text(c, tr(label)).TextColor(theme.TextMuted).FontSize(theme.FontSize - 1)
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(4).Children(func() {
			ui.Text(c, value).SingleLine().Selectable().Grow(1).MinWidth(0).Tooltip(value)
			control := navButtonBase(c).Padding(3).Shrink(0).Label(tr("Copy " + copyName)).
				Tooltip(tr("Copy " + copyName)).Disabled(value == "")
			control.Children(func() { ui.Icon(c, copyIcon).FontSize(14).TextColor(theme.TextMuted) })
			if control.Clicked() {
				a.notifyCopied(c.Services(), copyName, value)
			}
		})
	})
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

func (a *app) submoduleEditModal(c *ui.Context) {
	a.repositoryFormModal(c, &a.showSubmoduleEdit, 560, "Edit Submodule URL",
		"Point this submodule at another address.", submodulesIcon, func() {
			recordedField(ui.TextInput(c, &a.submoduleEditURL)).Label(tr("Repository URL")).
				Placeholder(tr("git@example.com:team/library.git")).AutoFocus()
			ui.Row(c).Justify(ui.End).Gap(8).Children(func() {
				if dialogSecondaryButton(c, tr("Cancel")).Disabled(a.actionBusy).Clicked() {
					a.showSubmoduleEdit = false
				}
				url, path := strings.TrimSpace(a.submoduleEditURL), a.submoduleEditPath
				if navPrimaryButton(c, tr("Save URL")).Disabled(a.actionBusy || url == "").Clicked() {
					a.beginRepositoryActionMessage(tr("Updated submodule URL"), "",
						func(ctx context.Context, session repository.Session) error {
							return session.SetSubmoduleURL(ctx, path, url)
						}, func() { a.showSubmoduleEdit = false })
				}
			})
		})
}
