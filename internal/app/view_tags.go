package app

import (
	"context"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

type visibleTagRow struct {
	source int
	tag    repository.Tag
}

// visibleTags searches both the tag name and its annotation. Each visible
// row keeps its source index so actions still address snapshot.Tags.
func (a *app) visibleTags() []visibleTagRow {
	query := strings.ToLower(strings.TrimSpace(a.tagFilter))
	rows := make([]visibleTagRow, 0, len(a.snapshot.Tags))
	for i, tag := range a.snapshot.Tags {
		if (query == "" || strings.Contains(strings.ToLower(tag.Name), query) ||
			strings.Contains(strings.ToLower(tag.Message), query)) &&
			(!a.tagFilterState.applied.active() || tagPasses(tag, a.tagFilterState.applied)) {
			rows = append(rows, visibleTagRow{source: i, tag: tag})
		}
	}
	return rows
}

func (a *app) tagAt(row int) (repository.Tag, bool) {
	rows := a.visibleTags()
	if row < 0 || row >= len(rows) {
		return repository.Tag{}, false
	}
	return rows[row].tag, true
}

func (a *app) selectTagRow(row int) {
	previous := a.selectedTag
	a.selectedTagRow = row
	a.selectedTag = -1
	rows := a.visibleTags()
	if row >= 0 && row < len(rows) {
		a.selectedTag = rows[row].source
	}
	if a.selectedTag != previous {
		a.resetTagDetails()
	}
}

func (a *app) syncTagRow() {
	rows := a.visibleTags()
	for row, tag := range rows {
		if tag.source == a.selectedTag {
			a.selectedTagRow = row
			return
		}
	}
	a.selectTagRow(0)
}

func (a *app) beginCreateTag() {
	name := strings.TrimSpace(a.tagName)
	ref := strings.TrimSpace(a.tagRef)
	message := strings.TrimSpace(a.tagMessage)
	annotated := a.tagAnnotated
	// The form is the decision, and a tag is removed with one click, so it is
	// created without a second dialog.
	a.beginRepositoryActionMessage(trf("Tagged %s as %s", ref, name), "",
		func(ctx context.Context, session repository.Session) error {
			return session.CreateTag(ctx, name, ref, message, annotated)
		}, func() {
			a.selectedTag = selectedTagIndex(a.snapshot.Tags, name)
			a.syncTagRow()
			a.tagName = ""
			a.tagRef = ""
			a.tagMessage = ""
			a.tagAnnotated = false
			a.showTagForm = false
		})
}

func (a *app) beginPushTag() {
	if a.selectedTag < 0 || a.selectedTag >= len(a.snapshot.Tags) {
		return
	}
	name := a.snapshot.Tags[a.selectedTag].Name
	remote := strings.TrimSpace(a.tagRemote)
	a.confirmAttention("Push tag", name+" → "+remote, "This publishes a tag to the selected remote. Other users may rely on this published reference.", func() {
		a.beginRepositoryActionMessage(trf("Pushed tag %s to %s", name, remote), "",
			func(ctx context.Context, session repository.Session) error {
				return session.PushTag(ctx, remote, name)
			}, func() {
				a.showTagPushForm = false
			})
	})
}

func (a *app) confirmDeleteSelectedTag() {
	if a.selectedTag < 0 || a.selectedTag >= len(a.snapshot.Tags) {
		return
	}
	a.confirmDeleteTag(a.snapshot.Tags[a.selectedTag])
}

func (a *app) confirmDeleteTag(tag repository.Tag) {
	if a.actionBusy || a.session == nil {
		return
	}
	a.askConfirm(confirmRequest{
		title:        "Delete Tag",
		message:      trf("Delete local tag %s?", tag.Name),
		detail:       "A tag already published to a remote is not removed from that remote.",
		confirmLabel: "Delete",
		destructive:  true,
		run: func() {
			a.beginRepositoryActionMessage(trf("Deleted tag %s", tag.Name), "",
				func(ctx context.Context, session repository.Session) error {
					return session.DeleteTag(ctx, tag.Name)
				}, nil)
		},
	})
}

// TODO(mygo 1.0): ui.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
// tagRowMenu is the right-click menu for a tag row.
func (a *app) tagRowMenu(m *ui.Menu, row ui.ListRow, services ui.Services) {
	rows := a.visibleTags()
	if row.Index < 0 || row.Index >= len(rows) {
		return
	}
	item := rows[row.Index]
	tag := item.tag
	detailsDisabled := a.actionBusy || a.session == nil
	m.Item(tr("Compare with current branch")).Disabled(detailsDisabled).OnClick(func() {
		a.openTagAction(tag, tagActionCompare)
	})
	mergeReason := ""
	if detail, ready := a.selectedTagDetail(tag); ready {
		mergeReason = a.tagMergeBlockedReason(detail)
	} else if a.snapshot.Branch == "" {
		mergeReason = tr("HEAD is detached. Check out a branch first.")
	} else if a.snapshot.Operation != "" {
		mergeReason = trf("Finish or abort the %s operation first.", a.snapshot.Operation)
	}
	mergeItem := m.Item(tr("Merge into current branch")).Disabled(detailsDisabled || mergeReason != "")
	if mergeReason != "" {
		mergeItem.Tooltip(mergeReason)
	}
	if mergeItem.Chosen() {
		a.openTagAction(tag, tagActionMerge)
	}
	m.Item(tr("Create branch from tag")).Disabled(detailsDisabled).OnClick(func() {
		a.openTagAction(tag, tagActionCreateBranch)
	})
	m.Item(tr("Checkout tag")).Disabled(detailsDisabled).OnClick(func() {
		a.openTagAction(tag, tagActionCheckout)
	})
	m.Item(tr("Show target in Graph")).Disabled(detailsDisabled || !a.sectionVisible(sectionGraph)).OnClick(func() {
		a.openTagAction(tag, tagActionShowInGraph)
	})
	m.Separator()
	// TODO(mygo 1.0): this handler changes a.selectedTag, a.selectedTagRow, a.tagRemote, a.showTagPushForm, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	m.Item(tr("Push tag")).Shortcut(a.menuKey("Tags", ui.Shift, ui.KeyP)).Disabled(a.actionBusy || len(a.snapshot.Remotes) == 0).OnClick(func() {
		a.selectedTag, a.selectedTagRow = item.source, row.Index
		if a.tagRemote == "" && len(a.snapshot.Remotes) > 0 {
			a.tagRemote = a.snapshot.Remotes[0].Name
		}
		a.showTagPushForm = true
	})
	m.Separator()
	m.Item(tr("Copy tag name")).OnClick(func() {
		a.notifyCopied(services, "tag name", tag.Name)
	})
	m.Separator()
	m.Item(tr("Delete tag")).Shortcut(a.menuKey("Tags", 0, ui.KeyD)).Disabled(a.actionBusy).OnClick(func() {
		a.selectedTag, a.selectedTagRow = item.source, row.Index
		a.confirmDeleteTag(tag)
	})
	m.Item(tr("Delete remote tag")).Disabled(a.actionBusy || len(a.snapshot.Remotes) == 0).OnClick(func() {
		a.openDeleteRemoteTag(tag)
	})
}

func (a *app) tagFormModal() {
	c := ui.Current()
	a.repositoryFormModal(&a.showTagForm, 560, "Create Tag",
		"Name a fixed point in repository history.", tagsIcon, func() {
			// Enter in any field creates the tag, as the button does.
			submitted := false
			ui.Row().Style(s.Gap(10), s.Align(s.End)).Children(func() {
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.tagName in a *ui.Signal and pass it
				// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
				submitted = recordedField(ui.TextInput(&a.tagName)).Label(tr("Tag name")).
					Placeholder(tr("v1.0.0")).Style(s.Grow(1)).AutoFocus().Submitted() || submitted
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.tagRef in a *ui.Signal and pass it
				// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
				submitted = recordedField(ui.TextInput(&a.tagRef)).Label(tr("Target ref")).
					Placeholder(tr("HEAD")).Style(s.Width(180)).Submitted() || submitted
			})
			tagProblem := refNameProblem(a.tagName)
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if tagProblem != "" {
				// TODO(mygo 1.0): .FontSize(c.Theme().FontSize - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(tagProblem).Style(s.TextColor(s.Palette.Danger), s.FontSize(c.Theme().FontSize-1))
			}
			// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep a.tagAnnotated in a *ui.Signal and pass it
			recordedInput(ui.Checkbox(&a.tagAnnotated, tr("Annotated tag")))
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if a.tagAnnotated {
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.tagMessage in a *ui.Signal and pass it
				// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
				submitted = recordedField(ui.TextInput(&a.tagMessage)).Label(tr("Tag message")).
					Placeholder(tr("Describe this release")).Submitted() || submitted
			}
			ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
				// TODO(mygo 1.0): this handler changes a.showTagForm, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				dialogSecondaryButton(tr("Cancel")).Disabled(a.actionBusy).OnClick(func() {
					a.showTagForm = false
				})
				invalid := strings.TrimSpace(a.tagName) == "" || tagProblem != "" ||
					(a.tagAnnotated && strings.TrimSpace(a.tagMessage) == "")
				// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
				if navPrimaryButton(tr("Create tag")).Disabled(a.actionBusy || invalid).Clicked() || (submitted && !a.actionBusy && !invalid) {
					a.beginCreateTag()
				}
			})
		})
}

func (a *app) tagsView() {
	c := ui.Current()
	theme := c.Theme()
	ui.Column().Style(s.Grow(1)).Children(func() {
		a.collapsibleContentPaneSplit(&a.filePaneWidth, &a.workspacePaneCollapsed[sectionTags],
			"Expand list pane", func() {
				islandCard(ui.Column().Style(s.Grow(1), s.Gap(8), s.Padding(12))).Children(func() {
					paneTitleAction(tagsIcon, "Repository tags",
						a.repositoryRefresh("Refresh tags", "Read the tags again (F5)"), "Create tag", "Tag a commit",
						a.actionBusy, func() {
							a.showTagForm = true
							a.tagRef = "HEAD"
						}, func() {
							a.listFilterButton(&a.tagFilterState, a.tagFilterSpec())
						}, func() {
							paneCollapseButton(&a.workspacePaneCollapsed[sectionTags], "Collapse list pane")
						})
					a.listFilterChip(&a.tagFilterState, a.tagFilterSpec())
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if len(a.snapshot.Tags) == 0 {
						ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
							ui.Text(tr("No tags")).Style(s.TextColor(s.Palette.TextMuted))
						})
						return
					}
					visible := a.visibleTags()
					listSearchField(&a.sectionSearch[sectionTags], &a.tagFilter,
						"Search repository tags", "Filter by tag name or message",
						len(visible), len(a.snapshot.Tags), func() {
							a.selectTagRow(0)
							a.showTagPushForm = false
						})
					visible = a.visibleTags()
					if len(visible) == 0 {
						listSearchEmpty("No repository tags match this search")
						return
					}
					// TODO(mygo 1.0): .Rows is not in 1.0: see docs/ui/migration.md
					list := a.keyboardList(&a.tagList, len(visible)).Style(s.Grow(1)).Rows(func(row ui.ListRow) {
						tag := visible[row.Index].tag
						services := row.Context.Services()
						ui.Column(row.Context).Style(s.Gap(2), s.Padding(7, 8+scrollbarGutter(theme), 7, 8)).Children(func() {
							ui.Text(row.Context, tag.Name)
							// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
							if tag.Message != "" {
								ui.Text(row.Context, tag.Message).Style(s.TextColor(secondaryRowColor(theme, row)))
							}
						}).ObserveInput(a.rightClickChooses(func() {
							if a.selectedTagRow != row.Index {
								a.selectTagRow(row.Index)
							}
						})).PopoverMenu(func(m *ui.Menu) { a.tagRowMenu(m, row, services) })
					})
					if a.keyboardListChanged(&a.tagList, list) {
						a.selectTagRow(a.selectedTagRow)
						a.showTagPushForm = false
					}
					if len(visible) > 0 && a.selectedTagRow < 0 {
						a.selectTagRow(0)
					}
				})
			}, func() {
				islandCard(ui.Column().Style(s.Grow(1), s.Gap(10), s.Padding(16))).Children(func() {
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if a.selectedTag < 0 || a.selectedTag >= len(a.snapshot.Tags) {
						a.emptyRegion("empty-tag", tr("Select a tag"), ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center))).Children(func() {
							ui.Text(tr("Select a tag")).Style(s.TextColor(s.Palette.TextMuted))
						})
						return
					}
					tag := a.snapshot.Tags[a.selectedTag]
					a.requestTagDetails(tag)
					ui.Text(tag.Name).Style(s.FontSize(18), s.FontWeight(s.Bold))
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if tag.Message != "" {
						ui.Text(tag.Message).Style(s.TextColor(s.Palette.TextMuted))
					}
					ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
						detail, detailReady := a.selectedTagDetail(tag)
						compareDisabled := a.actionBusy || !detailReady || detail.HeadHash == ""
						iconTextButtonState("Compare", "Compare this tag with the current branch", compareIcon,
							false, compareDisabled, func() { a.runTagAction(tag, detail, tagActionCompare) })
						mergeReason := ""
						if detailReady {
							mergeReason = a.tagMergeBlockedReason(detail)
						}
						mergeTooltip := "Merge this tag into the current branch"
						if mergeReason != "" {
							mergeTooltip = mergeReason
						}
						iconTextButtonState("Merge tag", mergeTooltip, mergeIcon,
							true, !detailReady || mergeReason != "", func() { a.runTagAction(tag, detail, tagActionMerge) })
						iconTextButtonState("Create branch", "Create and check out a branch at this tag", branchIcon,
							false, a.actionBusy || !detailReady, func() { a.runTagAction(tag, detail, tagActionCreateBranch) })
						iconButton("Show target in Graph", "Show this tag's target commit in Graph", graphIcon,
							a.actionBusy || !detailReady || !a.sectionVisible(sectionGraph), func() {
								a.runTagAction(tag, detail, tagActionShowInGraph)
							})
						toolbarSeparator()
						iconButton("Push tag", "Push tag", pushIcon, a.actionBusy || len(a.snapshot.Remotes) == 0, func() {
							a.showTagPushForm = true
							if a.tagRemote == "" && len(a.snapshot.Remotes) > 0 {
								a.tagRemote = a.snapshot.Remotes[0].Name
							}
						})
						iconButton("Delete tag", "Delete tag", trashIcon, a.actionBusy, func() {
							a.confirmDeleteSelectedTag()
						})
						iconButton("Delete remote tag", "Delete remote tag", deleteRemoteTagIcon, a.actionBusy || len(a.snapshot.Remotes) == 0, func() {
							a.openDeleteRemoteTag(tag)
						})
						iconButton("Push all tags", "Push all tags", pushAllTagsIcon, a.actionBusy || len(a.snapshot.Remotes) == 0, func() {
							a.beginPushAllTags()
						})
					})
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if a.showTagPushForm {
						ui.Row().Style(s.Gap(8), s.Align(s.End)).Children(func() {
							// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.tagRemote in a *ui.Signal and pass it
							recordedField(ui.TextInput(&a.tagRemote)).Label(tr("Remote name")).Style(s.Grow(1))
							// TODO(mygo 1.0): this handler changes a.showTagPushForm, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
							navButton(tr("Cancel push")).Disabled(a.actionBusy).OnClick(func() {
								a.showTagPushForm = false
							})
							navPrimaryButton(tr("Push selected tag")).Disabled(a.actionBusy || strings.TrimSpace(a.tagRemote) == "").OnClick(func() {
								a.beginPushTag()
							})
						})
					}
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if a.showTagRemoteDeleteForm {
						ui.Row().Style(s.Gap(8), s.Align(s.End)).Children(func() {
							// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.tagRemote in a *ui.Signal and pass it
							recordedField(ui.TextInput(&a.tagRemote)).Label(tr("Remote name")).Style(s.Grow(1))
							// TODO(mygo 1.0): this handler changes a.showTagRemoteDeleteForm, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
							navButton(tr("Cancel delete")).Disabled(a.actionBusy).OnClick(func() {
								a.showTagRemoteDeleteForm = false
							})
							navPrimaryButton(tr("Delete remote tag")).Disabled(a.actionBusy || strings.TrimSpace(a.tagRemote) == "").OnClick(func() {
								a.confirmDeleteRemoteTag()
							})
						})
					}
					// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					switch {
					case a.tagDetails.loading && a.tagDetails.detail.Name == "":
						loadingPane("Loading tag details", "Reading this tag's target and its relationship to HEAD…")
					case a.tagDetails.err != "":
						ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.Padding(20)).Children(func() {
							ui.Text(tr("Could not load tag details")).Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.Danger))
							ui.Text(a.tagDetails.err).Style(s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center))
							// TODO(mygo 1.0): this handler changes a.tagDetails.key, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
							navButton(tr("Retry")).OnClick(func() {
								a.tagDetails.key = ""
							})
						})
					default:
						detail, ready := a.selectedTagDetail(tag)
						if !ready {
							a.emptyRegion("empty-tag", tr("Select a tag"), ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center))).Children(func() {
								ui.Text(tr("Select a tag")).Style(s.TextColor(s.Palette.TextMuted))
							})
							return
						}
						a.tagMetadata(detail)
						a.tagRelationCard(detail)
						ui.Divider().Style(s.Width(s.Fill))
						ui.Row().Style(s.Align(s.Center), s.Gap(7)).Children(func() {
							ui.Icon(commitIcon).Style(s.FontSize(13), s.TextColor(s.Palette.Accent))
							ui.Text(tr("Target commit")).Style(s.FontWeight(s.Bold))
						})
						a.commitDetailBody(&detail.Commit, "This tag does not point to a commit.", nil,
							a.historyCommitDetailViewState())
					}
				})
			})
	})
}

// beginPushAllTags publishes every local tag to the current branch's push
// remote. The confirmation spells out that the set is broader than the
// selected tag, because this is the bulk action.
func (a *app) beginPushAllTags() {
	a.confirmAttention("Push All Tags", a.snapshot.Branch,
		"This publishes every local tag to the remote. Tags are immutable references other users may already depend on.", func() {
			a.beginRepositoryActionMessage(tr("Pushed all tags"), "",
				func(ctx context.Context, session repository.Session) error {
					return requireBranchRemoteSession(session).PushAllTags(ctx)
				}, nil)
		})
}

// openDeleteRemoteTag shows the same remote field the push form uses, but for
// deleting the advertised remote reference only.
func (a *app) openDeleteRemoteTag(tag repository.Tag) {
	a.selectedTag = selectedTagIndex(a.snapshot.Tags, tag.Name)
	a.syncTagRow()
	if a.tagRemote == "" && len(a.snapshot.Remotes) > 0 {
		a.tagRemote = a.snapshot.Remotes[0].Name
	}
	a.showTagRemoteDeleteForm = true
}

func (a *app) confirmDeleteRemoteTag() {
	if a.selectedTag < 0 || a.selectedTag >= len(a.snapshot.Tags) {
		return
	}
	tag := a.snapshot.Tags[a.selectedTag]
	remote := strings.TrimSpace(a.tagRemote)
	if remote == "" || a.actionBusy || a.session == nil {
		return
	}
	a.askConfirm(confirmRequest{
		title:        "Delete Remote Tag",
		message:      trf("Delete tag %s from %s?", tag.Name, remote),
		detail:       tr("The tag is deleted only on the remote. Your local tag remains."),
		confirmLabel: "Delete remote tag",
		destructive:  true,
		run: func() {
			a.beginRepositoryActionMessage(trf("Deleted tag %s from %s", tag.Name, remote), "",
				func(ctx context.Context, session repository.Session) error {
					return session.DeleteRemoteTag(ctx, remote, tag.Name)
				}, func() {
					a.showTagRemoteDeleteForm = false
				})
		},
	})
}
