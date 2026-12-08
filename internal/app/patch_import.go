package app

import (
	"context"
	"os"

	"github.com/egoist/mygo"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// choosePatchPath is the native, single-file patch picker. Keeping the dialog
// behind a variable lets tests answer it without driving the desktop.
var choosePatchPath = func(opts mygo.OpenDialogOptions) ([]string, error) {
	return mygo.Dialog.Open(opts)
}

// beginPatchImport picks and validates a patch away from the UI goroutine.
// Validation is read-only; only beginPatchApply is allowed to change Git.
func (a *app) beginPatchImport() {
	if a.actionBusy || a.session == nil {
		return
	}
	a.patchPreviewToken++
	token := a.patchPreviewToken
	generation := a.generation
	remote := a.location.IsRemote()
	session := a.session
	ctx := a.repositoryWork.Context()
	parent := a.window
	options := mygo.OpenDialogOptions{
		Parent:      parent,
		Title:       tr("Open patch"),
		DefaultPath: a.patchDialogDefaultPath(""),
		ButtonLabel: tr("Preview patch"),
		Filters: []mygo.FileFilter{
			{Name: tr("Patch files"), Extensions: []string{"patch", "diff"}},
		},
	}
	a.patchPreviewOpen = true
	a.patchPreviewLoading = true
	a.patchPreview = nil
	a.patchPreviewError = ""

	go func() {
		defer a.recoverBackground()
		paths, err := choosePatchPath(options)
		if err != nil || len(paths) == 0 {
			a.update(func() {
				if token != a.patchPreviewToken || generation != a.generation {
					return
				}
				a.patchPreviewLoading = false
				if err != nil {
					a.patchPreviewError = safeError(err)
					return
				}
				a.closePatchPreview()
			})
			return
		}

		var preview repository.PatchPreview
		var previewErr error
		if remote {
			var data []byte
			data, previewErr = os.ReadFile(paths[0])
			if previewErr == nil {
				preview, previewErr = requireChangesSession(session).PreviewPatchText(ctx, string(data))
			}
		} else {
			preview, previewErr = requireChangesSession(session).PreviewPatch(ctx, paths[0])
		}
		a.update(func() {
			if token != a.patchPreviewToken || generation != a.generation {
				return
			}
			a.patchPreviewLoading = false
			if previewErr != nil {
				a.patchPreviewError = safeError(previewErr)
				return
			}
			a.patchPreview = &preview
		})
	}()
}

// closePatchPreview discards only the in-memory preview. The picked file is
// external input and is never removed or rewritten by this workflow.
func (a *app) closePatchPreview() {
	a.patchPreviewToken++
	a.patchPreviewOpen = false
	a.patchPreviewLoading = false
	a.patchPreview = nil
	a.patchPreviewError = ""
}

func (a *app) discardPatchPreview() {
	// Do not let Escape race an Apply click in the following rebuild. Closing
	// during Apply is harmless to Git, but keeping the dialog makes its busy
	// state and eventual result unambiguous.
	if a.actionBusy {
		return
	}
	a.closePatchPreview()
}

// beginPatchApply passes back the exact preview, including its private Git
// validation token. The repository checks the file and worktree again before
// applying anything, so repository changes while this dialog is open stop it.
func (a *app) beginPatchApply() {
	if a.actionBusy || a.session == nil || a.patchPreview == nil || !a.patchPreview.Clean {
		return
	}
	preview := *a.patchPreview
	a.beginRepositoryActionMessage(tr("Applied patch to the working tree"), "",
		func(ctx context.Context, session repository.Session) error {
			return requireChangesSession(session).ApplyPatch(ctx, preview)
		}, a.closePatchPreview)
}

func patchFileLabel(file repository.PatchFile) string {
	if file.OldPath != "" && file.OldPath != file.Path {
		return file.OldPath + " → " + file.Path
	}
	return file.Path
}

// patchPreviewModal gives the user the complete decision before mutation:
// affected files, diagnostics and patch text in a scrollable body, with only
// safe dismissal available when Git reports a conflict or an invalid patch.
func (a *app) patchPreviewModal() {
	// uiport: stub. Original: git show 6290ff7:internal/app/patch_import.go
}

func (a *app) patchPreviewBody() {
	// uiport: stub. Original: git show 6290ff7:internal/app/patch_import.go
}

func (a *app) patchPreviewFooter() {
	// uiport: stub. Original: git show 6290ff7:internal/app/patch_import.go
}
