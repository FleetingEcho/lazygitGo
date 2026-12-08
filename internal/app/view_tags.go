package app

import (
	"context"
	"strings"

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

// tagRowMenu is the right-click menu for a tag row.
func (a *app) tagRowMenu(m *ui.Menu, row ui.ListRow, services uiServices) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_tags.go
}

func (a *app) tagFormModal() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_tags.go
}

func (a *app) tagsView() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_tags.go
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
