package app

import (
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

const commitDescriptionMaxAutoHeight = float32(320)

// commitDescriptionFullscreenMaxHeight bounds the message in the maximized view.
const commitDescriptionFullscreenMaxHeight = float32(6000)

// commitDescriptionMeasurement is the natural height of one real commit
// message render. No Element is retained beyond the build that produced it.
type commitDescriptionMeasurement struct {
	height float32
	width  float32
}

func (m commitDescriptionMeasurement) valid() bool {
	return m.height > 0 && m.width > 0
}

func commitDescriptionAutomaticHeight(container ui.Element, measured commitDescriptionMeasurement) float32 {
	maximum := commitDescriptionMaxAutoHeight
	if height := container.Bounds().H; height > 0 {
		maximum = min(maximum, max(40, height*0.4))
	}
	minimum := min(commitMessageDefaultHeight, maximum)
	return min(max(measured.height, minimum), maximum)
}

// preferredCommitDescriptionHeight renders one completed message using the
// same raw/Markdown path as the visible pane, then measures its natural size.
// The previous frame's geometry is opt-in only: a new document has no useful
// measurement until the following build has laid it out.
func (a *app) preferredCommitDescriptionHeight(commit repository.Commit, state commitDetailViewState, scrollState *ui.ScrollState) commitDescriptionMeasurement {
	// uiport: stub. Original: git show a64f6cf:internal/app/commit_description_height.go
	return *new(commitDescriptionMeasurement)
}

// commitDescriptionSplit keeps manual height changes by commit identity while
// allowing an untouched commit to pick its initial comfortable message size.
func (a *app) commitDescriptionSplit(commit repository.Commit, state commitDetailViewState, filesAndDiff func()) ui.Element {
	// uiport: stub. Original: git show a64f6cf:internal/app/commit_description_height.go
	return *new(ui.Element)
}
