package app

import (
	"errors"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// askIgnoredLost names the ignored files that an action deletes, and goes on
// with it once the user agrees. It reports whether it could ask.
func (a *app) askIgnoredLost(lost *repository.IgnoredLostError) bool {
	if a.confirm != nil || lost.Again == nil {
		return false
	}
	a.askConfirm(confirmRequest{
		title:        "Ignored files would be deleted",
		message:      tr("Git ignores these files and has no copy of them. Nothing was changed yet.") + "\n\n" + branchNameList(lost.Files),
		detail:       "Copy what you still need, such as local settings, before you go on. This cannot be undone.",
		confirmLabel: "Delete them",
		destructive:  true,
		run:          lost.Again,
	})
	return true
}

// onIgnoredLost has an action that stopped before ignored files repeat with
// again.
func onIgnoredLost(err error, again func()) error {
	var lost *repository.IgnoredLostError
	if errors.As(err, &lost) {
		lost.Again = again
	}
	return err
}
