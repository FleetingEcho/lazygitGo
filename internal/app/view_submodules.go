package app

import (
	"context"
	"path/filepath"
	"strings"

	s "github.com/egoist/mygo/style"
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
	submodule, ok := sourceRow(a.visibleSubmodules(), a.snapshot.Submodules, row.Index)
	if !ok {
		return
	}
	m.Item(tr("Initialize / update")).Shortcut(a.menuKey("Submodules", 0, ui.KeyU)).Disabled(a.actionBusy).OnClick(func() {
		a.selectSubmoduleRow(row.Index)
		a.updateSelectedSubmodule()
	})
	m.Item(tr("Update recursively")).Disabled(a.actionBusy).OnClick(func() {
		a.updateSubmodules([]string{submodule.Path}, true, false)
	})
	m.Item(tr("Update to remote tracking branch")).Disabled(a.actionBusy).OnClick(func() {
		a.updateSubmodules([]string{submodule.Path}, false, true)
	})
	m.Item(tr("Sync URL from .gitmodules")).Disabled(a.actionBusy).OnClick(func() {
		a.syncSubmodules([]string{submodule.Path})
	})
	// TODO(mygo 1.0): this handler changes a.submoduleEditPath, a.submoduleEditURL, a.showSubmoduleEdit, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	m.Item(tr("Edit URL…")).Disabled(a.actionBusy).OnClick(func() {
		a.selectSubmoduleRow(row.Index)
		a.submoduleEditPath, a.submoduleEditURL = submodule.Path, submodule.URL
		a.showSubmoduleEdit = true
	})
	m.Item(tr("Deinitialize")).Disabled(a.actionBusy).OnClick(func() {
		a.confirmDeinitSubmodules(submodule.Path, submodule.Name)
	})
	m.Separator()
	m.Item(tr("Update all recursively")).Disabled(a.actionBusy).OnClick(func() {
		a.updateSubmodules(nil, true, false)
	})
	m.Item(tr("Sync all submodule URLs")).Disabled(a.actionBusy).OnClick(func() {
		a.syncSubmodules(nil)
	})
	m.Item(tr("Deinitialize all submodules")).Disabled(a.actionBusy).OnClick(func() {
		a.confirmDeinitSubmodules("", "")
	})
	m.Separator()
	m.Item(tr("Delete submodule")).Shortcut(a.menuKey("Submodules", 0, ui.KeyD)).Disabled(a.actionBusy).OnClick(func() {
		a.selectSubmoduleRow(row.Index)
		a.confirmDeleteSubmodule(submodule)
	})
}

func (a *app) submoduleFormModal() {
	a.repositoryFormModal(&a.showSubmoduleForm, 600, "Add Submodule",
		"Vendor another repository inside this one.", submodulesIcon, func() {
			ui.Row().Style(s.Gap(10)).Children(func() {
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.submoduleName in a *ui.Signal and pass it
				recordedField(ui.TextInput(&a.submoduleName)).Label(tr("Submodule name")).
					Placeholder(tr("library")).Style(s.Grow(1)).AutoFocus()
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.submodulePath in a *ui.Signal and pass it
				recordedField(ui.TextInput(&a.submodulePath)).Label(tr("Checkout path")).
					Placeholder(tr("vendor/library")).Style(s.Grow(1))
			})
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.submoduleURL in a *ui.Signal and pass it
			recordedField(ui.TextInput(&a.submoduleURL)).Label(tr("Repository URL")).
				Placeholder(tr("git@example.com:team/library.git"))
			ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
				// TODO(mygo 1.0): this handler changes a.showSubmoduleForm, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				dialogSecondaryButton(tr("Cancel")).Disabled(a.actionBusy).OnClick(func() {
					a.showSubmoduleForm = false
				})
				invalid := strings.TrimSpace(a.submoduleName) == "" ||
					strings.TrimSpace(a.submodulePath) == "" || strings.TrimSpace(a.submoduleURL) == ""
				navPrimaryButton(tr("Add submodule")).Disabled(a.actionBusy || invalid).OnClick(func() {
					a.beginAddSubmodule()
				})
			})
		})
}

func (a *app) submodulesView() {
	c := ui.Current()
	theme := c.Theme()
	ui.Column().Style(s.Grow(1), s.Gap(10)).Children(func() {
		a.collapsibleContentPaneSplit(&a.filePaneWidth, &a.workspacePaneCollapsed[sectionSubmodules],
			"Expand list pane", func() {
				islandCard(ui.Column().Style(s.Grow(1), s.Gap(8), s.Padding(12))).Children(func() {
					paneTitleAction(submodulesIcon, "Configured submodules",
						a.repositoryRefresh("Refresh submodules", "Read the submodules again (F5)"), "Add submodule",
						"Vendor another repository", a.actionBusy, func() { a.showSubmoduleForm = true }, func() {
							a.listFilterButton(&a.submoduleFilterState, a.submoduleFilterSpec())
						}, func() {
							paneCollapseButton(&a.workspacePaneCollapsed[sectionSubmodules], "Collapse list pane")
						})
					a.listFilterChip(&a.submoduleFilterState, a.submoduleFilterSpec())
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if len(a.snapshot.Submodules) == 0 {
						ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
							ui.Icon(submodulesIcon).Style(s.FontSize(22), s.TextColor(s.Palette.TextMuted))
							ui.Text(tr("No submodules")).Style(s.TextColor(s.Palette.TextMuted))
						})
						return
					}
					visible := a.visibleSubmodules()
					listSearchField(&a.sectionSearch[sectionSubmodules], &a.submoduleFilter,
						"Search submodules", "Filter by name, path, or URL",
						len(visible), len(a.snapshot.Submodules), func() { a.selectSubmoduleRow(0) })
					visible = a.visibleSubmodules()
					if len(visible) == 0 {
						listSearchEmpty("No submodules match this search")
						return
					}
					// TODO(mygo 1.0): .Rows is not in 1.0: see docs/ui/migration.md
					list := a.keyboardList(&a.submoduleList, len(visible)).Style(s.Grow(1)).Rows(func(row ui.ListRow) {
						submodule, _ := sourceRow(visible, a.snapshot.Submodules, row.Index)
						// A submodule row reads like a commit row: a mark at the left,
						// the name, and what tells it apart under it.
						ui.Row(row.Context).Style(s.Gap(10), s.Align(s.Center), s.Padding(8, 8+scrollbarGutter(theme), 8, 8)).Children(func() {
							tint, mark := s.Palette.Accent.Alpha(0.14), s.Palette.Accent
							if row.Selected() {
								tint, mark = s.Palette.AccentText.Alpha(0.2), s.Palette.AccentText
							}
							// TODO(mygo 1.0): .Background(tint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Box(row.Context).Style(s.Width(28), s.Height(28), s.Radius(7), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Background(tint)).Children(func() {
								ui.Icon(row.Context, submodulesIcon).Style(s.FontSize(15), s.TextColor(mark))
							})
							ui.Column(row.Context).Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
								ui.Text(row.Context, submodule.Name).Style(s.SingleLine(true), s.MinWidth(0)).Tooltip(submodule.Name)
								// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
								if subtitle := submoduleSubtitle(submodule); subtitle != "" {
									ui.Text(row.Context, subtitle).Style(s.TextColor(secondaryRowColor(theme, row)), s.SingleLine(true), s.MinWidth(0)).Tooltip(subtitle)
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
				islandCard(ui.Column().Style(s.Grow(1), s.Gap(14), s.Padding(16))).Children(func() {
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if a.selectedSubmodule < 0 || a.selectedSubmodule >= len(a.snapshot.Submodules) {
						a.emptyRegion("empty-submodule", tr("Select a submodule"), ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center))).Children(func() {
							ui.Text(tr("Select a submodule")).Style(s.TextColor(s.Palette.TextMuted))
						})
						return
					}
					a.submoduleDetail(a.snapshot.Submodules[a.selectedSubmodule])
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
func (a *app) submoduleDetail(submodule repository.Submodule) {
	c := ui.Current()
	theme := c.Theme()
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
		// TODO(mygo 1.0): .Background(s.Palette.Accent.Alpha(0.14)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(s.Width(34), s.Height(34), s.Radius(9), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.
			Accent.Alpha(0.14))).Children(func() {
			ui.Icon(submodulesIcon).Style(s.FontSize(18), s.TextColor(s.Palette.Accent))
		})
		ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
			title := ui.Text(submodule.Name).Style(s.FontSize(18), s.FontWeight(s.Bold), s.SingleLine(true), s.MinWidth(0)).Tooltip(submodule.Name)
			// The title is text worth taking: a double click copies it.
			// TODO(mygo 1.0): DoubleClicked() is gone: use .OnPointer and the event's click count
			if title.DoubleClicked() {
				// TODO(mygo 1.0): c.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
				a.notifyCopied(c.Services(), "title", submodule.Name)
			}
			ui.Text(tr("Submodule")).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
		})
	})
	ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
		iconTextButtonState("Initialize / update", "Check out the commit the superproject records", pullIcon,
			true, a.actionBusy, a.updateSelectedSubmodule)
		iconTextButtonState("Update to remote", "Move to the tip of the submodule's remote tracking branch", fetchIcon,
			false, a.actionBusy, func() { a.updateSubmodules([]string{submodule.Path}, false, true) })
		toolbarSeparator()
		iconButton("Update recursively", "Update this submodule and the submodules inside it", refreshIcon, a.actionBusy, func() {
			a.updateSubmodules([]string{submodule.Path}, true, false)
		})
		iconButton("Sync URL", "Copy this submodule's URL from .gitmodules into the repository's config", updateIcon, a.actionBusy, func() {
			a.syncSubmodules([]string{submodule.Path})
		})
		iconButton("Show in file manager", "Show the checkout in the file manager", folderOpenIcon,
			a.actionBusy || a.location.IsRemote(), func() {
				revealSavedFile(filepath.Join(a.snapshot.Root, filepath.FromSlash(submodule.Path)))
			})
		toolbarSeparator()
		iconButton("Delete", "Remove this submodule and stage the change", trashIcon, a.actionBusy, a.confirmDeleteSelectedSubmodule)
	})
	a.submoduleCard(func() {
		a.submoduleField("Path", submodule.Path, "submodule path")
		a.submoduleField("Repository URL", submodule.URL, "submodule URL")
	})
	a.submoduleCard(func() {
		ui.Text(tr("Every submodule")).Style(s.FontWeight(s.Bold), s.FontSize(theme.FontSize-1))
		ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
			iconTextButtonState("Update all recursively", "Update every submodule and the ones inside them", refreshIcon,
				false, a.actionBusy, func() { a.updateSubmodules(nil, true, false) })
			iconTextButtonState("Sync all URLs", "Copy every submodule's URL from .gitmodules into the config", updateIcon,
				false, a.actionBusy, func() { a.syncSubmodules(nil) })
		})
	})
	ui.Spacer().Style(s.Grow(1))
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.Icon(infoIcon).Style(s.FontSize(14), s.TextColor(s.Palette.TextMuted))
		ui.Text(tr("Submodule changes are committed in the superproject.")).
			Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1), s.Grow(1))
	})
}

// submoduleCard groups related facts or actions on a quiet raised surface.
func (a *app) submoduleCard(content func()) {
	c := ui.Current()
	theme := c.Theme()
	ui.Column().Style(s.Width(s.Fill), s.Gap(10), s.Padding(12), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.
		Border), s.Radius(theme.Radius+2)).Children(content)
}

// submoduleField is one labelled value with a button that copies it.
func (a *app) submoduleField(label, value, copyName string) {
	c := ui.Current()
	theme := c.Theme()
	ui.Column().Style(s.Width(s.Fill), s.Gap(3)).Children(func() {
		ui.Text(tr(label)).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(4)).Children(func() {
			ui.Text(value).Style(s.SingleLine(true), s.Grow(1), s.MinWidth(0)).Selectable().Tooltip(value)
			control := navButtonBase().Style(s.Padding(3), s.NoShrink(true)).Label(tr("Copy " + copyName)).
				Tooltip(tr("Copy " + copyName)).Disabled(value == "")
			control.Children(func() { ui.Icon(copyIcon).Style(s.FontSize(14), s.TextColor(s.Palette.TextMuted)) })
			control.OnClick(func() {
				// TODO(mygo 1.0): c.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
				a.notifyCopied(c.Services(), copyName, value)
			})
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

func (a *app) submoduleEditModal() {
	a.repositoryFormModal(&a.showSubmoduleEdit, 560, "Edit Submodule URL",
		"Point this submodule at another address.", submodulesIcon, func() {
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.submoduleEditURL in a *ui.Signal and pass it
			recordedField(ui.TextInput(&a.submoduleEditURL)).Label(tr("Repository URL")).
				Placeholder(tr("git@example.com:team/library.git")).AutoFocus()
			ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
				// TODO(mygo 1.0): this handler changes a.showSubmoduleEdit, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				dialogSecondaryButton(tr("Cancel")).Disabled(a.actionBusy).OnClick(func() {
					a.showSubmoduleEdit = false
				})
				url, path := strings.TrimSpace(a.submoduleEditURL), a.submoduleEditPath
				navPrimaryButton(tr("Save URL")).Disabled(a.actionBusy || url == "").OnClick(func() {
					a.beginRepositoryActionMessage(tr("Updated submodule URL"), "",
						func(ctx context.Context, session repository.Session) error {
							return session.SetSubmoduleURL(ctx, path, url)
						}, func() { a.showSubmoduleEdit = false })
				})
			})
		})
}
