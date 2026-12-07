package app

import (
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// commitRefBadges draws the branches, remote branches, tags and HEAD that point
// at a commit, as small colored labels before its subject: the checked-out
// branch in green, other branches blue, remote ones purple, tags amber. A
// commit with more than three shows three and how many more.
func (a *app) commitRefBadges(theme *ui.Theme, commit repository.Commit, selected bool) {
	// uiport: stub. Original: git show a64f6cf:internal/app/commit_ref_badges.go
}
