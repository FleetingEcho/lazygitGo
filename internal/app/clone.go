package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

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
	c := ui.Current()
	if !a.cloneOpen || a.state == stateCloning {
		return
	}
	theme := c.Theme()
	ui.Overlay(func() {
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		c.Key("clone-remote-modal")
		back := ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.Justify(s.Center), s.Align(s.Center), s.Background(s.RGBA(0, 0, 0, 0.35))).Modal()
		modalEnter(back)
		back.Children(func() {
			panel := ui.Column().Style(s.Width(620), s.MaxWidth(s.Percent(94)), s.MaxHeight(s.Percent(94)), s.Padding(22), s.Gap(14), s.Background(s.Palette.
				Background), s.BorderWidth(1), s.BorderColor(s.Palette.
				Border), s.Radius(theme.Radius+4)).
				Role(ui.RoleDialog).Label(tr("Clone remote repository")).
				Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
						// TODO(mygo 1.0): .Background(s.Palette.Accent.Alpha(0.14)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(s.Width(34), s.Height(34), s.Radius(9), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.
							Accent.Alpha(0.14))).Children(func() {
							ui.Icon(downloadIcon).Style(s.FontSize(18), s.TextColor(s.Palette.Accent))
						})
						ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
							ui.Text(tr("Clone remote repository")).Style(s.FontSize(18), s.FontWeight(s.Bold))
							ui.Text(tr("Copy an HTTPS or SSH repository, then open it in lazygitGo.")).
								Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
						})
						iconButton("Close clone form", "Escape", closeIcon, false, a.closeCloneForm)
					})
					// The fields scroll so the actions stay reachable in short windows.
					ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
						ui.Column().Style(s.Gap(14), s.Width(s.Fill)).Children(func() {
							ui.Text(tr("Use HTTPS, SSH, or scp-like syntax. URLs containing credentials or tokens are rejected; Git uses your credential helper or SSH agent.")).
								Style(s.FontSize(theme.FontSize-1), s.TextColor(s.Palette.TextMuted))
							ui.Field(tr("Remote repository URL")+" *", func() {
								// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.cloneURL in a *ui.Signal and pass it
								remote := recordedField(ui.TextInput(&a.cloneURL)).
									Label(tr("Remote repository URL")).
									Placeholder(tr("https://example.com/owner/repository.git or git@example.com:owner/repository.git")).
									AutoFocus().Style(s.Width(s.Fill))
								// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
								if remote.Changed() {
									a.updateCloneDestination()
									a.cloneFieldChanged()
								}
								remote.OnSubmit(func() {
									a.beginClone()
								})
							}).Error(a.cloneURLError)
							ui.Field(tr("Branch (optional)"), func() {
								// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.cloneBranch in a *ui.Signal and pass it
								branch := recordedField(ui.TextInput(&a.cloneBranch)).
									Label(tr("Branch (optional)")).
									Placeholder(tr("Default branch")).Style(s.Width(s.Fill))
								// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
								if branch.Changed() {
									a.cloneFieldChanged()
								}
								branch.OnSubmit(func() {
									a.beginClone()
								})
							}).Error(a.cloneBranchError)
							a.cloneSpeedOptions()
							ui.Field(tr("Destination folder")+" *", func() {
								// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.cloneDestination in a *ui.Signal and pass it
								destination := recordedField(ui.TextInput(&a.cloneDestination)).
									Label(tr("Destination folder")).
									Placeholder(tr("Parent folder / repository name")).Style(s.Width(s.Fill))
								// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
								if destination.Changed() {
									a.cloneDestinationManual = true
									a.cloneFieldChanged()
								}
								destination.OnSubmit(func() {
									a.beginClone()
								})
							}).Error(a.cloneDestinationError)
							ui.Row().Style(s.Justify(s.End)).Children(func() {
								navButton(tr("Choose parent folder")).
									Tooltip(tr("Choose a parent folder; the repository name comes from the remote URL")).OnClick(func() {
									a.browseCloneParent()
								})
							})
							// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
							if a.cloneError != "" {
								// TODO(mygo 1.0): .Background(s.Palette.Danger.Alpha(0.1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Border(s.Palette.Danger.Alpha(0.45)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Column().Style(s.Gap(5), s.Padding(10), s.Background(s.Palette.Danger.Alpha(0.1)), s.BorderWidth(1), s.BorderColor(s.Palette.
									Danger.Alpha(0.45)), s.Radius(theme.Radius)).Children(func() {
									ui.Text(tr("Could not clone repository")).Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.Danger))
									ui.Text(a.cloneError).Selectable().Style(s.FontSize(theme.FontSize - 1))
								})
							}
							ui.Text(tr("Cancellation stops Git. lazygitGo never deletes the destination folder.")).
								Style(s.FontSize(theme.FontSize-1), s.TextColor(s.Palette.TextMuted))
						})
					})
					ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
						if cloneCancel(a, tr("Cancel"), "", "Esc") {
							a.closeCloneForm()
						}
						navPrimaryButton(tr("Clone and open")).Tooltip(tr("Clone and open (C opens this form)")).OnClick(func() {
							a.beginClone()
						})
					})
				})
			back.OverlayShortcut(0, ui.KeyF1, func() {
				a.openKeybindings()
			})
			if !c.FocusTakesText() && back.OverlayShortcut(ui.Shift, ui.KeySlash) {
				a.openCurrentKeybindings()
			}
			// TODO(mygo 1.0): PressedOutside() is gone: run the code in .OnPressOutside(func() { … })
			if panel.PressedOutside() || back.OverlayShortcut(0, ui.KeyEscape) {
				a.closeCloneForm()
			}
		})
	})
}

// cloneProgressView shows only parsed Git progress, never synthetic counts or
// timer-based percentages. Unknown phases retain an indeterminate spinner.
func (a *app) cloneProgressView() {
	ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background)).Children(func() {
		a.homeBackgroundView()
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(16), s.Padding(28)).Children(func() {
			// TODO(mygo 1.0): .Background(s.Palette.Accent.Alpha(0.16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(s.Width(64), s.Height(64), s.Radius(18), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.
				Accent.Alpha(0.16))).Children(func() {
				ui.Icon(downloadIcon).Style(s.FontSize(30), s.TextColor(s.Palette.Accent))
			})
			ui.Text(tr("Cloning repository")).Style(s.FontSize(22), s.FontWeight(s.Bold))
			redactedURL := repository.RedactSecrets(strings.TrimSpace(a.cloneURL))
			ui.Text(redactedURL).
				Style(s.TextColor(s.Palette.TextMuted), s.MaxWidth(660), s.TextAlign(s.Center), s.SingleLine(true)).Tooltip(redactedURL)
			ui.Text(a.cloneDestination).Style(s.TextColor(s.Palette.TextMuted), s.MaxWidth(660), s.TextAlign(s.Center), s.SingleLine(true)).Tooltip(a.cloneDestination)
			progress := a.cloneProgress
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if progress.Phase != "" {
				phase := tr(progress.Phase)
				if progress.Total > 0 {
					phase = trf("%s · %d/%d", phase, progress.Current, progress.Total)
				}
				ui.Text(phase).Style(s.FontWeight(s.Bold))
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if progress.Known {
				ui.ProgressBar(progress.Fraction).Label(tr("Clone progress")).Style(s.Width(440), s.MaxWidth(s.Percent(90)))
				ui.Text(trf("%d%%", progress.Percent)).Style(s.TextColor(s.Palette.TextMuted))
			} else {
				ui.Spinner().Label(tr("Cloning repository"))
				ui.Text(tr("Waiting for Git progress…")).Style(s.TextColor(s.Palette.TextMuted))
			}
			if cloneCancel(a, tr("Cancel cloning"), tr("The destination is not deleted."), "Esc") {
				a.cancelCloneOperation()
			}
		})
	})
}

// cloneSpeedOptions chooses how much history and how many files the clone
// downloads. Each choice maps to one documented git clone option.
func (a *app) cloneSpeedOptions() {
	c := ui.Current()
	theme := c.Theme()
	mode := a.cloneMode()
	ui.Row().Style(s.Align(s.End), s.Gap(12), s.Wrap(true)).Children(func() {
		before := a.cloneModeChoice
		ui.Field(tr("Clone mode"), func() {
			// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep a.cloneModeChoice in a *ui.Signal and pass it
			recordedInput(ui.Select(&a.cloneModeChoice, cloneModeOptions())).Label(tr("Clone mode")).Style(s.Width(330))
		})
		if before != a.cloneModeChoice {
			a.cloneFieldChanged()
			mode = a.cloneMode()
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if mode == repository.CloneShallow {
			ui.Field(tr("Commits to fetch"), func() {
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.cloneDepth in a *ui.Signal and pass it
				depth := recordedField(ui.TextInput(&a.cloneDepth)).Label(tr("Commits to fetch")).Placeholder("1").Style(s.Width(130))
				// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
				if depth.Changed() {
					a.cloneFieldChanged()
				}
				depth.OnSubmit(func() {
					a.beginClone()
				})
			}).Error(a.cloneDepthError)
		}
	})
	ui.Text(tr(cloneModeHints[mode])).Style(s.FontSize(theme.FontSize-1), s.TextColor(s.Palette.TextMuted))
	before := a.cloneSingleBranch
	// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep a.cloneSingleBranch in a *ui.Signal and pass it
	recordedInput(ui.Checkbox(&a.cloneSingleBranch, tr("Fetch only the cloned branch"))).
		Tooltip(tr("Skips other branches and their history (--single-branch)"))
	if before != a.cloneSingleBranch {
		a.cloneFieldChanged()
	}
	ui.Field(tr("Sparse checkout folders (optional)"), func() {
		// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.cloneSparse in a *ui.Signal and pass it
		sparse := recordedField(ui.TextInput(&a.cloneSparse)).Label(tr("Sparse checkout folders (optional)")).
			Placeholder(tr("app, docs/api — empty checks out everything")).Style(s.Width(s.Fill))
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if sparse.Changed() {
			a.cloneFieldChanged()
		}
		sparse.OnSubmit(func() {
			a.beginClone()
		})
	}).Error(a.cloneSparseError)
}

// cloneCancel is the clone form's Cancel button with a tooltip that names its
// shortcut and, while cloning, what Cancel leaves behind.
func cloneCancel(a *app, title, body, shortcut string) bool {
	button := dialogSecondaryButton(tr("Cancel"))
	richTooltip(button, richTip{Title: title, Body: body, Shortcut: shortcut})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	return button.Clicked()
}
