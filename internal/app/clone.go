package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/egoist/mygo"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// repositoryCloner is deliberately optional. Existing opener fakes implement
// only repositoryOpener and continue to work; a real Opener also clones.
type repositoryCloner interface {
	Clone(context.Context, repository.CloneOptions, func(repository.CloneProgress)) error
}

// chooseCloneParent is the native directory chooser. Tests answer it without
// opening a desktop dialog.
var chooseCloneParent = func(options mygo.OpenDialogOptions) ([]string, error) {
	return mygo.Dialog.Open(options)
}

func cloneErrorMessage(err error) string {
	if err == nil {
		return ""
	}
	return tr(repository.RedactSecrets(err.Error()))
}

func (a *app) resetCloneValidation() {
	a.cloneValidationShown = false
	a.cloneURLError = ""
	a.cloneBranchError = ""
	a.cloneDestinationError = ""
	a.cloneDepthError = ""
	a.cloneSparseError = ""
}

// cloneModeLabels are the clone form's mode choices, in CloneMode order.
var cloneModeLabels = []string{
	"Full clone",
	"Blobless: full history, files on demand",
	"Treeless: commits only, fastest",
	"Shallow: recent commits only",
}

var cloneModeHints = []string{
	"Downloads every commit and file. Best for small and medium repositories.",
	"Recommended for large repositories. History, blame and log stay complete; file contents download when Git first needs them.",
	"For builds and one-off checkouts. Browsing old history downloads trees on demand and can be slow.",
	"Downloads only the newest commits. Older history, blame and merge bases are unavailable until you fetch more.",
}

func cloneModeOptions() []string {
	options := make([]string, len(cloneModeLabels))
	for index, label := range cloneModeLabels {
		options[index] = tr(label)
	}
	return options
}

// cloneMode maps the translated choice back to the repository mode. An
// unknown label, for example after a language change, is a full clone.
func (a *app) cloneMode() repository.CloneMode {
	for index, label := range cloneModeLabels {
		if a.cloneModeChoice == tr(label) {
			return repository.CloneMode(index)
		}
	}
	return repository.CloneFull
}

func (a *app) validateCloneDepthField() (int, bool) {
	a.cloneDepthError = ""
	if a.cloneMode() != repository.CloneShallow {
		return 0, true
	}
	raw := strings.TrimSpace(a.cloneDepth)
	if raw == "" {
		return 1, true
	}
	depth, err := strconv.Atoi(raw)
	if err != nil || depth <= 0 || depth > 1<<20 {
		a.cloneDepthError = tr("Enter a positive number of commits.")
		return 0, false
	}
	return depth, true
}

func (a *app) validateCloneSparseField() ([]string, bool) {
	paths, err := repository.ParseSparsePaths(a.cloneSparse)
	a.cloneSparseError = cloneErrorMessage(err)
	return paths, err == nil
}

func (a *app) validateCloneURLField() {
	if strings.TrimSpace(a.cloneURL) == "" {
		a.cloneURLError = tr("Remote repository URL is required.")
		return
	}
	a.cloneURLError = cloneErrorMessage(repository.ValidateCloneURL(a.cloneURL))
}

func (a *app) validateCloneDestinationField() {
	if strings.TrimSpace(a.cloneDestination) == "" {
		a.cloneDestinationError = tr("Destination folder is required.")
		return
	}
	a.cloneDestinationError = cloneErrorMessage(repository.ValidateCloneDestination(a.cloneDestination))
}

func (a *app) validateCloneBranchField() {
	a.cloneBranchError = cloneErrorMessage(repository.ValidateCloneBranch(a.cloneBranch))
}

func (a *app) validateCloneFields() bool {
	a.cloneValidationShown = true
	a.validateCloneURLField()
	a.validateCloneDestinationField()
	a.validateCloneBranchField()
	_, depthOK := a.validateCloneDepthField()
	_, sparseOK := a.validateCloneSparseField()
	return a.cloneURLError == "" && a.cloneDestinationError == "" && a.cloneBranchError == "" && depthOK && sparseOK
}

func (a *app) cloneFieldChanged() {
	a.cloneError = ""
	if a.cloneValidationShown {
		a.validateCloneFields()
	}
}

func (a *app) openCloneForm() {
	if a.state != stateEmpty && a.state != stateError {
		return
	}
	a.cloneGeneration++
	a.cloneOpen = true
	a.cloneURL = ""
	a.cloneBranch = ""
	a.cloneDestination = ""
	a.cloneDestinationManual = false
	a.cloneModeChoice = tr(cloneModeLabels[repository.CloneFull])
	a.cloneDepth = "1"
	a.cloneSingleBranch = false
	a.cloneSparse = ""
	a.resetCloneValidation()
	a.cloneError = ""
	a.cloneProgress = repository.CloneProgress{}
	a.offerInitPath = ""
	a.errMessage = ""
	if a.cloneParent == "" {
		a.cloneParent, _ = os.UserHomeDir()
	}
}

func (a *app) closeCloneForm() {
	a.cloneGeneration++
	a.cloneOpen = false
	a.resetCloneValidation()
	a.cloneError = ""
	a.cloneProgress = repository.CloneProgress{}
}

func (a *app) cancelCloneOperation() {
	if a.state != stateCloning {
		return
	}
	if a.cancelClone != nil {
		a.cancelClone()
		a.cancelClone = nil
	}
	a.cloneGeneration++
	a.state = stateEmpty
	a.cloneOpen = false
	a.resetCloneValidation()
	a.cloneError = ""
	a.cloneProgress = repository.CloneProgress{}
}

func (a *app) updateCloneDestination() {
	if a.cloneDestinationManual {
		return
	}
	name, err := repository.CloneRepositoryName(a.cloneURL)
	if err != nil {
		return
	}
	parent := a.cloneParent
	if parent == "" && a.cloneDestination != "" {
		parent = filepath.Dir(a.cloneDestination)
	}
	if parent == "" {
		a.cloneDestination = name
	} else {
		a.cloneDestination = filepath.Join(parent, name)
	}
}

// browseCloneParent chooses only the parent. The repository name remains
// derived from the remote unless the user edits the full destination field.
func (a *app) browseCloneParent() {
	if !a.cloneOpen || a.state != stateEmpty && a.state != stateError {
		return
	}
	a.cloneGeneration++
	generation := a.cloneGeneration
	repositoryGeneration := a.generation
	parentWindow := a.window
	defaultPath := a.cloneParent
	if a.cloneDestination != "" {
		defaultPath = filepath.Dir(a.cloneDestination)
	}
	remote := a.cloneURL
	go func() {
		defer a.recoverBackground()
		paths, err := chooseCloneParent(mygo.OpenDialogOptions{
			Parent:            parentWindow,
			Title:             tr("Choose clone parent folder"),
			DefaultPath:       defaultPath,
			ButtonLabel:       tr("Choose folder"),
			Directory:         true,
			CreateDirectories: true,
		})
		a.updateChanged(func() bool {
			if generation != a.cloneGeneration || repositoryGeneration != a.generation ||
				!a.cloneOpen || a.state == stateCloning {
				return false
			}
			if err != nil {
				a.cloneError = cloneErrorMessage(err)
				return true
			}
			if len(paths) == 0 {
				return false
			}
			name, nameErr := repository.CloneRepositoryName(remote)
			if nameErr != nil {
				a.cloneValidationShown = true
				a.cloneURLError = cloneErrorMessage(nameErr)
				a.cloneError = ""
				return true
			}
			a.cloneParent = paths[0]
			a.cloneDestinationManual = false
			a.cloneDestination = filepath.Join(paths[0], name)
			a.cloneFieldChanged()
			return true
		})
	}()
}

func (a *app) beginClone() {
	if !a.cloneOpen || a.state == stateCloning {
		return
	}
	a.cloneError = ""
	if !a.validateCloneFields() {
		return
	}
	depth, _ := a.validateCloneDepthField()
	sparse, _ := a.validateCloneSparseField()
	options, err := repository.NormalizeCloneOptions(repository.CloneOptions{
		URL: a.cloneURL, Destination: a.cloneDestination, Branch: a.cloneBranch,
		Mode: a.cloneMode(), Depth: depth, SingleBranch: a.cloneSingleBranch, SparsePaths: sparse,
	})
	if err != nil {
		a.cloneError = cloneErrorMessage(err)
		return
	}
	cloner, ok := a.opener.(repositoryCloner)
	if !ok {
		a.cloneError = tr("Cloning is unavailable in this window.")
		return
	}

	a.cloneGeneration++
	generation := a.cloneGeneration
	repositoryGeneration := a.generation
	ctx, cancel := context.WithCancel(context.Background())
	a.cancelClone = cancel
	a.cloneOpen = false
	a.cloneError = ""
	a.cloneProgress = repository.CloneProgress{}
	a.state = stateCloning
	go func() {
		defer a.recoverBackground()
		err := cloner.Clone(ctx, options, func(progress repository.CloneProgress) {
			a.updateChanged(func() bool {
				if generation != a.cloneGeneration || repositoryGeneration != a.generation || a.state != stateCloning {
					return false
				}
				progress.Detail = repository.RedactSecrets(progress.Detail)
				if a.cloneProgress == progress {
					return false
				}
				a.cloneProgress = progress
				return true
			})
		})
		a.updateChanged(func() bool {
			if generation != a.cloneGeneration || repositoryGeneration != a.generation || a.state != stateCloning {
				return false
			}
			a.cancelClone = nil
			if err != nil && errors.Is(err, repository.ErrCloneSparseCheckout) {
				// The repository exists; open it and keep the reason visible
				// rather than offering a retry that would hit a non-empty folder.
				a.state = stateEmpty
				a.path = options.Destination
				a.beginOpen()
				a.notify("warning", "Sparse checkout was not applied", repository.RedactSecrets(err.Error()))
				return true
			}
			if err != nil {
				a.state = stateEmpty
				a.cloneOpen = true
				a.cloneError = cloneErrorMessage(err)
				return true
			}
			// A clone only produces the path. The ordinary opener remains the
			// single owner of snapshots, recents, tabs and progressive loading.
			a.state = stateEmpty
			a.path = options.Destination
			a.beginOpen()
			return true
		})
	}()
}

// cloneModal is the editable preflight form. During the operation the Home
// page switches to cloneProgressView, whose Cancel controls real cancellation.
func (a *app) cloneModal() {
	// uiport: stub. Original: git show 6290ff7:internal/app/clone.go
}

// cloneProgressView shows only parsed Git progress, never synthetic counts or
// timer-based percentages. Unknown phases retain an indeterminate spinner.
func (a *app) cloneProgressView() {
	// uiport: stub. Original: git show 6290ff7:internal/app/clone.go
}

// cloneSpeedOptions chooses how much history and how many files the clone
// downloads. Each choice maps to one documented git clone option.
func (a *app) cloneSpeedOptions() {
	// uiport: stub. Original: git show 6290ff7:internal/app/clone.go
}

// cloneCancel is the clone form's Cancel button with a tooltip that names its
// shortcut and, while cloning, what Cancel leaves behind.
func cloneCancel(a *app, title, body, shortcut string) bool {
	// uiport: stub. Original: git show 6290ff7:internal/app/clone.go
	return *new(bool)
}
