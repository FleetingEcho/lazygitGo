package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// openExportPatchForm prepares one mailbox patch per selected commit. It
// writes normal files to a local folder rather than inventing a second patch
// transport for SSH workspaces.
func (a *app) openExportPatchForm(commits []repository.Commit) {
	if a.actionBusy || a.session == nil || len(commits) == 0 {
		return
	}
	if a.location.IsRemote() {
		a.notify("warning", tr("Export to a local folder"), tr("Mailbox patch export is available for local repositories; SSH workspaces can apply patches."))
		return
	}
	a.exportPatchCommits = append([]repository.Commit(nil), commits...)
	a.exportPatchDir = filepath.Join(a.snapshot.Root, "patches")
	a.showExportPatchForm = true
}

func (a *app) chooseExportPatchFolder() {
	options := mygo.OpenDialogOptions{
		Parent:      a.window,
		Title:       tr("Choose patch export folder"),
		DefaultPath: a.exportPatchDir,
		Directory:   true,
		ButtonLabel: tr("Choose"),
	}
	go func() {
		defer a.recoverBackground()
		paths, err := chooseRepositoryFolder(options)
		a.update(func() {
			if err != nil || len(paths) == 0 || !a.showExportPatchForm {
				return
			}
			a.exportPatchDir = paths[0]
		})
	}()
}

func (a *app) beginExportPatches() {
	directory := strings.TrimSpace(a.exportPatchDir)
	commits := append([]repository.Commit(nil), a.exportPatchCommits...)
	if directory == "" || a.actionBusy || a.session == nil {
		return
	}
	a.showExportPatchForm = false
	var paths []string
	// The success callback reports the count and where the files went, so the
	// action's own generic message would only stack a second toast on top.
	a.beginRepositoryActionMessage("", "",
		func(ctx context.Context, session repository.Session) error {
			var err error
			paths, err = requireHistorySession(session).ExportPatches(ctx, commits, directory)
			return err
		}, func() {
			if len(paths) > 0 {
				a.notifySaved(trf("Exported %d patch%s", len(paths), pluralS(len(paths))), paths[0])
			}
			a.exportPatchCommits = nil
		})
}

func (a *app) exportPatchFormModal() {
	// uiport: stub. Original: git show 6290ff7:internal/app/mailbox_patch.go
}

// beginMailboxPatchImport picks a mailbox-format series produced by tools
// such as git format-patch. Plain one-file diffs without mail headers belong
// to the existing .patch/.diff preview workflow.
func (a *app) beginMailboxPatchImport() {
	if a.actionBusy || a.session == nil {
		return
	}
	options := mygo.OpenDialogOptions{
		Parent:      a.window,
		Title:       tr("Apply mailbox patch"),
		DefaultPath: a.patchDialogDefaultPath(""),
		ButtonLabel: tr("Apply"),
		Filters: []mygo.FileFilter{
			{Name: tr("Mailbox patches"), Extensions: []string{"patch", "mbox"}},
		},
	}
	go func() {
		defer a.recoverBackground()
		paths, err := choosePatchPath(options)
		if err != nil || len(paths) == 0 {
			a.update(func() {
				if err != nil {
					a.notifyError(err)
				}
			})
			return
		}
		content, err := os.ReadFile(paths[0])
		name := filepath.Base(paths[0])
		a.update(func() {
			if err != nil {
				a.notifyError(err)
				return
			}
			a.confirmMailboxPatchImport(name, content)
		})
	}()
}

func (a *app) confirmMailboxPatchImport(name string, content []byte) {
	if a.actionBusy || a.session == nil || len(content) == 0 {
		return
	}
	a.askConfirm(confirmRequest{
		title:        "Apply Mailbox Patch",
		message:      trf("Apply %s to the current branch?", name),
		detail:       tr("Creates commits with original authors and messages, like git am --3way. A three-way fallback handles context drift; conflicts can be resolved and continued."),
		confirmLabel: "Apply patch",
		run: func() {
			a.beginRepositoryActionMessage(trf("Applied %s", name), "",
				func(ctx context.Context, session repository.Session) error {
					return requireHistorySession(session).AmPatch(ctx, name, content)
				}, nil)
		},
	})
}

// mailboxPatchToolbarButton exposes mailbox import from Changes, next to
// the ordinary .patch/.diff workflow.
func (a *app) mailboxPatchToolbarButton() {
	// uiport: stub. Original: git show 6290ff7:internal/app/mailbox_patch.go
}
