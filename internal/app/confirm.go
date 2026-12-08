package app

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// confirmRequest is a question an operation asks before it runs:
// what it is about to do, why, and the label of the button that does it.
type confirmRequest struct {
	title   string
	message string
	detail  string
	// badges are short facts shown as badges under the message, such as a
	// tool's version and location. They are already presentation-ready.
	badges       []confirmBadge
	confirmLabel string
	// disabled holds acceptance while the modal's read-only preflight runs.
	// It does not hide the question or present the preflight as repository work.
	disabled         bool
	alternativeLabel string
	alternative      func()
	destructive      bool
	run              func()
	// input, when set, adds a text area under the message, bound to it, that
	// run reads: the merge commit's message, for one. Enter then types a new
	// line, and Ctrl/Cmd+Enter confirms.
	input      *string
	inputLabel string
	// warning shows the dialog as a warning, in the warning color, for one that
	// stops the action rather than asking to confirm it.
	warning bool
}

// confirmBadge is one fact in a confirmation: a label, its value and the full
// text a tooltip shows when the value is long.
type confirmBadge struct {
	label, value string
}

// askConfirm opens the app's own confirmation dialog. It replaces the
// system's message box, so the question takes the window's theme and stays
// inside the app, as every other dialog does.
func (a *app) askConfirm(request confirmRequest) {
	if a.confirm != nil {
		return
	}
	if strings.TrimSpace(request.confirmLabel) == "" {
		request.confirmLabel = "Confirm"
	}
	request.title = tr(request.title)
	request.message = tr(request.message)
	request.detail = tr(request.detail)
	request.confirmLabel = tr(request.confirmLabel)
	run := request.run
	alternative := request.alternative
	generation, root, branch := a.generation, a.snapshot.Root, a.snapshot.Branch
	request.run = func() {
		if a.generation != generation || a.snapshot.Root != root || a.snapshot.Branch != branch {
			return
		}
		if run != nil {
			run()
		}
	}
	request.alternative = func() {
		if a.generation == generation && a.snapshot.Root == root && a.snapshot.Branch == branch && alternative != nil {
			alternative()
		}
	}
	request.alternativeLabel = tr(request.alternativeLabel)
	a.confirm = &request
}

func (a *app) cancelConfirm() {
	a.confirm = nil
}

// acceptConfirm clears the question before running it, so Enter and the
// button cannot run the same action twice during the following rebuild.
func (a *app) acceptConfirm() {
	request := a.confirm
	if request == nil || request.disabled {
		return
	}
	a.confirm = nil
	if request.run != nil {
		request.run()
	}
}

// confirmModal draws the pending question over the window. Escape and a
// press outside cancel it; Enter or the named button runs the action.
func (a *app) confirmModal() {
	// uiport: stub. Original: git show 6290ff7:internal/app/confirm.go
}

// confirmIcon picks the warning triangle for a destructive question and a
// question mark for one that only changes history.
func confirmIcon(theme *ui.Theme, destructive bool) (*ui.SVG, s.Color) {
	if destructive {
		return conflictIcon, theme.Danger
	}
	return questionIcon, theme.Accent
}
