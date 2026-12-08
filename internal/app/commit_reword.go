package app

import (
	"context"
	"strings"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// openCommitRewordForm loads the full message in the background. History rows
// carry only subjects, and using one as the whole message would lose the body.
func (a *app) openCommitRewordForm(commit repository.Commit) {
	if a.actionBusy || a.session == nil {
		return
	}
	a.showCommitTagForm = false
	a.showCommitBranchForm = false
	a.showCommitRewordForm = true
	a.commitRewordCommit = commit
	a.commitRewordSummary = commit.Subject
	a.commitRewordBody = ""
	a.commitRewordError = ""
	a.commitRewordLoading = true
	a.commitRewordToken++
	token := a.commitRewordToken
	session := a.session
	ctx := a.repositoryWork.Context()
	go func() {
		message, err := requireHistorySession(session).CommitMessage(ctx, commit)
		a.update(func() {
			if token != a.commitRewordToken || !a.showCommitRewordForm {
				return
			}
			a.commitRewordLoading = false
			if err != nil {
				a.commitRewordError = safeError(err)
				return
			}
			a.commitRewordSummary = message.Summary
			a.commitRewordBody = message.Description
		})
	}()
}

func (a *app) closeCommitRewordForm() {
	a.showCommitRewordForm = false
	a.commitRewordLoading = false
	a.commitRewordError = ""
	a.commitRewordToken++
}

func (a *app) beginCommitReword() {
	if a.actionBusy || a.session == nil || a.commitRewordLoading || a.commitRewordError != "" {
		return
	}
	summary := strings.TrimSpace(a.commitRewordSummary)
	if summary == "" {
		return
	}
	commit := a.commitRewordCommit
	description := strings.TrimSpace(a.commitRewordBody)
	a.beginRepositoryActionMessage(trf("Reworded %s", commit.ShortHash), "",
		func(ctx context.Context, session repository.Session) error {
			return requireHistorySession(session).RewordCommit(ctx, commit, summary, description)
		}, a.closeCommitRewordForm)
}

func (a *app) rewordSelectedCommit() {
	if commit, ok := a.selectedVisibleCommit(); ok {
		a.openCommitRewordForm(commit)
	}
}

func (a *app) commitRewordModal() {
	// uiport: stub. Original: git show a64f6cf:internal/app/commit_reword.go
}
