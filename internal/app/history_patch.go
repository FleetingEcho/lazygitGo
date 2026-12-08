package app

import (
	"context"
	"crypto/sha256"
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// customPatchHistoryState owns only the review form. The authoritative history
// operation is repository.HistoryPatchState in the durable journal.
type customPatchHistoryState struct {
	open        bool
	kind        repository.HistoryPatchKind
	summary     string
	description string
}

func historyPatchKindLabel(kind repository.HistoryPatchKind) string {
	switch kind {
	case repository.HistoryPatchRemove:
		return tr("Remove from original commit")
	case repository.HistoryPatchMoveIndex:
		return tr("Move out into index")
	case repository.HistoryPatchMoveCommit:
		return tr("Move to selected commit")
	case repository.HistoryPatchNewBefore:
		return tr("New commit before original")
	case repository.HistoryPatchNewAfter:
		return tr("New commit after original")
	default:
		return tr("Custom Patch history action")
	}
}

func (a *app) customPatchSourceCommit() (repository.Commit, error) {
	if len(a.customPatch.entries) == 0 {
		return repository.Commit{}, fmt.Errorf("Custom Patch is empty")
	}
	source := a.customPatch.entries[0].commit
	for _, entry := range a.customPatch.entries[1:] {
		if entry.commit.Hash != source.Hash {
			return repository.Commit{}, fmt.Errorf("history edits require one source commit; apply different sources separately instead of mixing them into one commit")
		}
	}
	if len(source.Parents) > 1 {
		return repository.Commit{}, fmt.Errorf("merge commits cannot be a Custom Patch source")
	}
	return source, nil
}

func (a *app) customPatchHistoryDisabled(kind repository.HistoryPatchKind) string {
	if a.actionBusy {
		return tr("Another repository action is in progress")
	}
	if a.snapshot.Operation != "" || a.snapshot.OperationState != nil {
		return tr("Finish or abort the active Git operation first")
	}
	source, err := a.customPatchSourceCommit()
	if err != nil {
		return err.Error()
	}
	if _, ok := a.session.(repository.HistoryPatchSession); !ok {
		return tr("This session does not support resumable Custom Patch history edits")
	}
	if len(a.customPatch.entries) == 0 {
		return tr("Add at least one changed file, hunk, or line first")
	}
	if kind == repository.HistoryPatchNewBefore && len(source.Parents) == 0 {
		return tr("New-before a root commit is not supported")
	}
	if kind == repository.HistoryPatchMoveCommit {
		destination, ok := a.selectedVisibleCommit()
		if !ok {
			return tr("Select a destination commit in the current history first")
		}
		if destination.Hash == source.Hash {
			return tr("Select a destination other than the source commit")
		}
		if len(destination.Parents) > 1 {
			return tr("Merge commits cannot be a Custom Patch destination")
		}
	}
	return ""
}

func (a *app) customPatchHistoryMenu(m *ui.Menu) {
	source, sourceErr := a.customPatchSourceCommit()
	items := []struct {
		kind repository.HistoryPatchKind
		show bool
	}{
		{repository.HistoryPatchRemove, true},
		{repository.HistoryPatchMoveIndex, true},
		{repository.HistoryPatchMoveCommit, sourceErr == nil && func() bool {
			destination, ok := a.selectedVisibleCommit()
			return ok && destination.Hash != source.Hash
		}()},
		{repository.HistoryPatchNewBefore, true},
		{repository.HistoryPatchNewAfter, true},
	}
	m.Item(tr("History rewrite · one source commit")).Disabled(true)
	for _, item := range items {
		if !item.show {
			continue
		}
		kind := item.kind
		reason := a.customPatchHistoryDisabled(kind)
		label := historyPatchKindLabel(kind)
		if reason == "" && sourceErr == nil && kind == repository.HistoryPatchMoveCommit {
			if destination, ok := a.selectedVisibleCommit(); ok {
				label += " " + destination.ShortHash
			}
		}
		item := m.Item(label).Disabled(reason != "")
		if reason != "" {
			item.Tooltip(tr("Disabled") + ": " + reason)
		} else {
			item.Tooltip(tr("Review the exact source, destination and patch before rewriting history"))
		}
		if item.Chosen() {
			a.openCustomPatchHistoryReview(kind)
		}
	}
}

func (a *app) openCustomPatchHistoryReview(kind repository.HistoryPatchKind) {
	if reason := a.customPatchHistoryDisabled(kind); reason != "" {
		a.notify("", tr("Custom Patch history action unavailable"), reason)
		return
	}
	source, err := a.customPatchSourceCommit()
	if err != nil {
		a.notifyError(err)
		return
	}
	a.customPatch.history = customPatchHistoryState{open: true, kind: kind}
	if kind == repository.HistoryPatchNewBefore || kind == repository.HistoryPatchNewAfter {
		a.customPatch.history.summary = "Custom patch from " + source.ShortHash
	}
}

func (a *app) closeCustomPatchHistoryReview() {
	if a.actionBusy {
		return
	}
	a.customPatch.history.open = false
	a.customPatch.history.description = ""
}

func (a *app) beginCustomPatchHistoryApply() {
	if a.actionBusy || a.session == nil {
		return
	}
	history := a.customPatch.history
	if reason := a.customPatchHistoryDisabled(history.kind); reason != "" {
		a.notify("", tr("Custom Patch history action unavailable"), reason)
		return
	}
	source, err := a.customPatchSourceCommit()
	if err != nil {
		a.notifyError(err)
		return
	}
	text, err := customPatchText(a.customPatch.entries)
	if err != nil {
		a.notifyError(err)
		return
	}
	request := repository.HistoryPatchRequest{
		Kind: history.kind, Patch: text, SourceSHA: source.Hash,
		Summary: strings.TrimSpace(history.summary), Description: history.description,
		ExpectedHeadSHA: a.snapshot.HeadHash, ExpectedHeadRef: "refs/heads/" + a.snapshot.Branch,
	}
	if history.kind == repository.HistoryPatchMoveCommit {
		destination, ok := a.selectedVisibleCommit()
		if !ok {
			a.notify("", tr("Custom Patch history action unavailable"), tr("Select a destination commit first"))
			return
		}
		request.DestinationSHA = destination.Hash
	}
	historyPatches, ok := a.session.(repository.HistoryPatchSession)
	if !ok {
		return
	}
	// Close the proposal as Git starts. Conflicts are then owned by the live
	// Operation card, and a successful continued operation clears the basket.
	a.customPatch.history.open = false
	a.beginRepositoryActionMessage(historyPatchKindLabel(history.kind), "", func(ctx context.Context, _ repository.Session) error {
		return historyPatches.ApplyHistoryPatch(ctx, request)
	}, a.clearCustomPatch)
}

func (a *app) customPatchHistoryModal() {
	c := ui.Current()
	if !a.customPatch.open || !a.customPatch.history.open {
		return
	}
	theme := c.Theme()
	history := a.customPatch.history
	source, sourceErr := a.customPatchSourceCommit()
	destination := repository.Commit{}
	if history.kind == repository.HistoryPatchMoveCommit {
		destination, _ = a.selectedVisibleCommit()
	}
	text, textErr := customPatchText(a.customPatch.entries)
	reason := a.customPatchHistoryDisabled(history.kind)
	if sourceErr != nil {
		reason = sourceErr.Error()
	}
	if textErr != nil {
		reason = textErr.Error()
	}
	ui.Overlay(func() {
		back := ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.Justify(s.Center), s.Align(s.Center), s.Background(s.RGBA(0, 0, 0, 0.45))).Modal()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		back.Children(func() {
			panel := ui.Column().Style(s.Width(840), s.Height(650), s.MaxWidth(s.Percent(94)), s.MaxHeight(s.Percent(92)), s.Padding(22), s.Gap(12), s.Background(s.Palette.
				Background), s.BorderWidth(1), s.BorderColor(s.Palette.
				Border), s.Radius(theme.Radius+4)).Role(ui.RoleDialog).Label(tr("Review Custom Patch history edit"))
			panel.Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Column().Style(s.Grow(1), s.Gap(3)).Children(func() {
						ui.Text(historyPatchKindLabel(history.kind)).Style(s.FontSize(18), s.FontWeight(s.Bold))
						ui.Text(tr("Persistent replay · full hashes and patch digest are journaled before Git starts")).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
					})
					iconButton("Close Custom Patch history review", "Escape", closeIcon, a.actionBusy, a.closeCustomPatchHistoryReview)
				})
				ui.Divider()
				ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(9)).Children(func() {
						ui.Text(tr("Source") + ": " + source.Hash).Selectable()
						ui.Text(source.Subject).Style(s.TextColor(s.Palette.TextMuted))
						if destination.Hash != "" {
							ui.Text(tr("Destination") + ": " + destination.Hash).Selectable()
							ui.Text(destination.Subject).Style(s.TextColor(s.Palette.TextMuted))
						}
						ui.Text(tr("Expected HEAD") + ": " + a.snapshot.HeadHash + " (refs/heads/" + a.snapshot.Branch + ")").Selectable()
						ui.Text(tr("Patch SHA-256") + ": " + fmt.Sprintf("%x", sha256Summary(text))).Style(s.TextColor(s.Palette.TextMuted))
						// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
						if history.kind == repository.HistoryPatchNewBefore || history.kind == repository.HistoryPatchNewAfter {
							// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.customPatch.history.summary in a *ui.Signal and pass it
							recordedField(ui.TextInput(&a.customPatch.history.summary)).Label(tr("New commit summary")).Disabled(a.actionBusy)
							// TODO(mygo 1.0): ui.TextArea takes a signal in 1.0, not a pointer: keep a.customPatch.history.description in a *ui.Signal and pass it
							ui.TextArea(&a.customPatch.history.description).Label(tr("Description")).Style(s.Height(90)).Disabled(a.actionBusy)
						}
						// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
						if reason != "" {
							ui.Text(tr("Disabled") + ": " + reason).Style(s.TextColor(s.Palette.Danger)).Selectable()
						}
						ui.Text(tr("Patch preview")).Style(s.FontWeight(s.Bold))
						ui.Text(text).Selectable().Style(s.FontSize(theme.FontSize - 1))
					})
				})
				ui.Divider()
				ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
					dialogSecondaryButton(tr("Cancel")).Disabled(a.actionBusy).OnClick(func() {
						a.closeCustomPatchHistoryReview()
					})
					navPrimaryButton(tr("Rewrite history")).Disabled(a.actionBusy || reason != "" || (history.kind == repository.HistoryPatchNewBefore || history.kind == repository.HistoryPatchNewAfter) && strings.TrimSpace(a.customPatch.history.summary) == "").OnClick(func() {
						a.beginCustomPatchHistoryApply()
					})
				})
			})
			// TODO(mygo 1.0): PressedOutside() is gone: run the code in .OnPressOutside(func() { … })
			if panel.PressedOutside() || back.OverlayShortcut(0, ui.KeyEscape) {
				a.closeCustomPatchHistoryReview()
			}
		})
	})
}

// sha256Summary is kept tiny so the UI package does not expose the journal's
// byte storage. It returns a byte slice suitable for the existing %x formatter.
func sha256Summary(text string) []byte {
	digest := sha256.Sum256([]byte(text))
	return digest[:]
}
