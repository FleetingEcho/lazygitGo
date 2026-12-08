package app

import (
	"context"
	"strings"

	"github.com/egoist/mygo/legacy/ui"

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

// tagRowMenu is the right-click menu for a tag row.
func (a *app) tagRowMenu(m *ui.Menu, row ui.ListRow, services ui.Services) {
	rows := a.visibleTags()
	if row.Index < 0 || row.Index >= len(rows) {
		return
	}
	item := rows[row.Index]
	tag := item.tag
	detailsDisabled := a.actionBusy || a.session == nil
	if m.Item(tr("Compare with current branch")).Disabled(detailsDisabled).Chosen() {
		a.openTagAction(tag, tagActionCompare)
	}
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
	if m.Item(tr("Create branch from tag")).Disabled(detailsDisabled).Chosen() {
		a.openTagAction(tag, tagActionCreateBranch)
	}
	if m.Item(tr("Checkout tag")).Disabled(detailsDisabled).Chosen() {
		a.openTagAction(tag, tagActionCheckout)
	}
	if m.Item(tr("Show target in Graph")).Disabled(detailsDisabled || !a.sectionVisible(sectionGraph)).Chosen() {
		a.openTagAction(tag, tagActionShowInGraph)
	}
	m.Separator()
	if m.Item(tr("Push tag")).Shortcut(a.menuKey("Tags", ui.Shift, ui.KeyP)).Disabled(a.actionBusy || len(a.snapshot.Remotes) == 0).Chosen() {
		a.selectedTag, a.selectedTagRow = item.source, row.Index
		if a.tagRemote == "" && len(a.snapshot.Remotes) > 0 {
			a.tagRemote = a.snapshot.Remotes[0].Name
		}
		a.showTagPushForm = true
	}
	m.Separator()
	if m.Item(tr("Copy tag name")).Chosen() {
		a.notifyCopied(services, "tag name", tag.Name)
	}
	m.Separator()
	if m.Item(tr("Delete tag")).Shortcut(a.menuKey("Tags", 0, ui.KeyD)).Disabled(a.actionBusy).Chosen() {
		a.selectedTag, a.selectedTagRow = item.source, row.Index
		a.confirmDeleteTag(tag)
	}
	if m.Item(tr("Delete remote tag")).Disabled(a.actionBusy || len(a.snapshot.Remotes) == 0).Chosen() {
		a.openDeleteRemoteTag(tag)
	}
}

func (a *app) tagFormModal(c *ui.Context) {
	a.repositoryFormModal(c, &a.showTagForm, 560, "Create Tag",
		"Name a fixed point in repository history.", tagsIcon, func() {
			// Enter in any field creates the tag, as the button does.
			submitted := false
			ui.Row(c).Gap(10).AlignItems(ui.End).Children(func() {
				submitted = recordedField(ui.TextInput(c, &a.tagName)).Label(tr("Tag name")).
					Placeholder(tr("v1.0.0")).Grow(1).AutoFocus().Submitted() || submitted
				submitted = recordedField(ui.TextInput(c, &a.tagRef)).Label(tr("Target ref")).
					Placeholder(tr("HEAD")).Width(180).Submitted() || submitted
			})
			tagProblem := refNameProblem(a.tagName)
			if tagProblem != "" {
				ui.Text(c, tagProblem).TextColor(c.Theme().Danger).FontSize(c.Theme().FontSize - 1)
			}
			recordedInput(ui.Checkbox(c, &a.tagAnnotated, tr("Annotated tag")))
			if a.tagAnnotated {
				submitted = recordedField(ui.TextInput(c, &a.tagMessage)).Label(tr("Tag message")).
					Placeholder(tr("Describe this release")).Submitted() || submitted
			}
			ui.Row(c).Justify(ui.End).Gap(8).Children(func() {
				if dialogSecondaryButton(c, tr("Cancel")).Disabled(a.actionBusy).Clicked() {
					a.showTagForm = false
				}
				invalid := strings.TrimSpace(a.tagName) == "" || tagProblem != "" ||
					(a.tagAnnotated && strings.TrimSpace(a.tagMessage) == "")
				if navPrimaryButton(c, tr("Create tag")).Disabled(a.actionBusy || invalid).Clicked() || (submitted && !a.actionBusy && !invalid) {
					a.beginCreateTag()
				}
			})
		})
}

func (a *app) tagsView(c *ui.Context) {
	theme := c.Theme()
	ui.Column(c).Grow(1).Children(func() {
		a.collapsibleContentPaneSplit(c, &a.filePaneWidth, &a.workspacePaneCollapsed[sectionTags],
			"Expand list pane", func() {
				islandCard(c, ui.Column(c).Grow(1).Gap(8).Padding(12)).Children(func() {
					paneTitleAction(c, tagsIcon, "Repository tags",
						a.repositoryRefresh("Refresh tags", "Read the tags again (F5)"), "Create tag", "Tag a commit",
						a.actionBusy, func() {
							a.showTagForm = true
							a.tagRef = "HEAD"
						}, func() {
							a.listFilterButton(c, &a.tagFilterState, a.tagFilterSpec())
						}, func() {
							paneCollapseButton(c, &a.workspacePaneCollapsed[sectionTags], "Collapse list pane")
						})
					a.listFilterChip(c, &a.tagFilterState, a.tagFilterSpec())
					if len(a.snapshot.Tags) == 0 {
						ui.Column(c).Grow(1).Center().Children(func() {
							ui.Text(c, tr("No tags")).TextColor(theme.TextMuted)
						})
						return
					}
					visible := a.visibleTags()
					listSearchField(c, &a.sectionSearch[sectionTags], &a.tagFilter,
						"Search repository tags", "Filter by tag name or message",
						len(visible), len(a.snapshot.Tags), func() {
							a.selectTagRow(0)
							a.showTagPushForm = false
						})
					visible = a.visibleTags()
					if len(visible) == 0 {
						listSearchEmpty(c, "No repository tags match this search")
						return
					}
					list := a.keyboardList(c, &a.tagList, len(visible)).Grow(1).Rows(func(row ui.ListRow) {
						tag := visible[row.Index].tag
						services := row.Context.Services()
						ui.Column(row.Context).Gap(2).
							Padding(7, 8+scrollbarGutter(theme), 7, 8).Children(func() {
							ui.Text(row.Context, tag.Name)
							if tag.Message != "" {
								ui.Text(row.Context, tag.Message).TextColor(secondaryRowColor(theme, row))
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
				islandCard(c, ui.Column(c).Grow(1).Gap(10).Padding(16)).Children(func() {
					if a.selectedTag < 0 || a.selectedTag >= len(a.snapshot.Tags) {
						a.emptyRegion(c, "empty-tag", tr("Select a tag"), ui.Column(c).Grow(1).Center()).Children(func() {
							ui.Text(c, tr("Select a tag")).TextColor(theme.TextMuted)
						})
						return
					}
					tag := a.snapshot.Tags[a.selectedTag]
					a.requestTagDetails(tag)
					ui.Text(c, tag.Name).FontSize(18).Bold()
					if tag.Message != "" {
						ui.Text(c, tag.Message).TextColor(theme.TextMuted)
					}
					ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
						detail, detailReady := a.selectedTagDetail(tag)
						compareDisabled := a.actionBusy || !detailReady || detail.HeadHash == ""
						iconTextButtonState(c, "Compare", "Compare this tag with the current branch", compareIcon,
							false, compareDisabled, func() { a.runTagAction(tag, detail, tagActionCompare) })
						mergeReason := ""
						if detailReady {
							mergeReason = a.tagMergeBlockedReason(detail)
						}
						mergeTooltip := "Merge this tag into the current branch"
						if mergeReason != "" {
							mergeTooltip = mergeReason
						}
						iconTextButtonState(c, "Merge tag", mergeTooltip, mergeIcon,
							true, !detailReady || mergeReason != "", func() { a.runTagAction(tag, detail, tagActionMerge) })
						iconTextButtonState(c, "Create branch", "Create and check out a branch at this tag", branchIcon,
							false, a.actionBusy || !detailReady, func() { a.runTagAction(tag, detail, tagActionCreateBranch) })
						iconButton(c, "Show target in Graph", "Show this tag's target commit in Graph", graphIcon,
							a.actionBusy || !detailReady || !a.sectionVisible(sectionGraph), func() {
								a.runTagAction(tag, detail, tagActionShowInGraph)
							})
						toolbarSeparator(c)
						iconButton(c, "Push tag", "Push tag", pushIcon, a.actionBusy || len(a.snapshot.Remotes) == 0, func() {
							a.showTagPushForm = true
							if a.tagRemote == "" && len(a.snapshot.Remotes) > 0 {
								a.tagRemote = a.snapshot.Remotes[0].Name
							}
						})
						iconButton(c, "Delete tag", "Delete tag", trashIcon, a.actionBusy, func() {
							a.confirmDeleteSelectedTag()
						})
						iconButton(c, "Delete remote tag", "Delete remote tag", deleteRemoteTagIcon, a.actionBusy || len(a.snapshot.Remotes) == 0, func() {
							a.openDeleteRemoteTag(tag)
						})
						iconButton(c, "Push all tags", "Push all tags", pushAllTagsIcon, a.actionBusy || len(a.snapshot.Remotes) == 0, func() {
							a.beginPushAllTags()
						})
					})
					if a.showTagPushForm {
						ui.Row(c).Gap(8).AlignItems(ui.End).Children(func() {
							recordedField(ui.TextInput(c, &a.tagRemote)).Label(tr("Remote name")).Grow(1)
							if navButton(c, tr("Cancel push")).Disabled(a.actionBusy).Clicked() {
								a.showTagPushForm = false
							}
							if navPrimaryButton(c, tr("Push selected tag")).Disabled(a.actionBusy || strings.TrimSpace(a.tagRemote) == "").Clicked() {
								a.beginPushTag()
							}
						})
					}
					if a.showTagRemoteDeleteForm {
						ui.Row(c).Gap(8).AlignItems(ui.End).Children(func() {
							recordedField(ui.TextInput(c, &a.tagRemote)).Label(tr("Remote name")).Grow(1)
							if navButton(c, tr("Cancel delete")).Disabled(a.actionBusy).Clicked() {
								a.showTagRemoteDeleteForm = false
							}
							if navPrimaryButton(c, tr("Delete remote tag")).Disabled(a.actionBusy || strings.TrimSpace(a.tagRemote) == "").Clicked() {
								a.confirmDeleteRemoteTag()
							}
						})
					}
					switch {
					case a.tagDetails.loading && a.tagDetails.detail.Name == "":
						loadingPane(c, "Loading tag details", "Reading this tag's target and its relationship to HEAD…")
					case a.tagDetails.err != "":
						ui.Column(c).Grow(1).Center().Gap(8).Padding(20).Children(func() {
							ui.Text(c, tr("Could not load tag details")).Bold().TextColor(theme.Danger)
							ui.Text(c, a.tagDetails.err).TextColor(theme.TextMuted).TextAlign(ui.Center)
							if navButton(c, tr("Retry")).Clicked() {
								a.tagDetails.key = ""
							}
						})
					default:
						detail, ready := a.selectedTagDetail(tag)
						if !ready {
							a.emptyRegion(c, "empty-tag", tr("Select a tag"), ui.Column(c).Grow(1).Center()).Children(func() {
								ui.Text(c, tr("Select a tag")).TextColor(theme.TextMuted)
							})
							return
						}
						a.tagMetadata(c, detail)
						a.tagRelationCard(c, detail)
						ui.Divider(c).FillWidth()
						ui.Row(c).AlignItems(ui.Center).Gap(7).Children(func() {
							ui.Icon(c, commitIcon).FontSize(13).TextColor(theme.Accent)
							ui.Text(c, tr("Target commit")).Bold()
						})
						a.commitDetailBody(c, &detail.Commit, "This tag does not point to a commit.", nil,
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
