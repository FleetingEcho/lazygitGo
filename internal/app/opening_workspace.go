package app

import (
	"context"
	"path/filepath"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Keep the session private until status has identified conflicts and any
// interrupted operation. Navigation is safe without a writable snapshot.
type openingWorkspace struct {
	root    string
	choice  int
	commits []repository.Commit
}

func (a *app) showOpeningWorkspace(ctx context.Context, generation uint64, root string, page func(context.Context) []repository.Commit) {
	preview := &openingWorkspace{root: root}
	a.update(func() {
		if a.generation == generation && a.state == stateLoading && ctx.Err() == nil {
			a.openingPreview = preview
		}
	})
	go func() {
		defer a.recoverBackground()
		commits := page(ctx)
		if len(commits) == 0 {
			return
		}
		a.update(func() {
			if a.generation == generation && a.openingPreview == preview && a.state == stateLoading {
				preview.commits = commits
			}
		})
	}()
}

func (a *app) openingWorkspaceView(preview *openingWorkspace) {
	ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background)).Children(func() {
		ui.ScrollView().Style(s.Width(navPaneDefault), s.Height(s.Fill)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(12), s.Gap(4)).Children(func() {
				ui.Text(filepath.Base(preview.root)).Style(s.FontWeight(s.Bold), s.SingleLine(true), s.Padding(8))
				for _, section := range a.visibleSections() {
					label := tr(a.sectionLabel(section))
					navButtonBase().Label(label).Style(s.Width(s.Fill), s.Padding(8), s.Gap(8), s.Align(s.Center), s.Hover(s.Background(s.Palette.SurfaceHover))).OnClick(handler(func() {
						if a.openingPreview == preview {
							preview.choice = section + 1
						}
					})).Children(func() {
						ui.Icon(workspaceSectionGlyph(section)).Style(s.FontSize(16))
						ui.Text(label).Style(s.SingleLine(true))
					})
				}
			})
		})
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Padding(20), s.Gap(12)).Children(func() {
			ui.Text(live(func() string {
				if preview.choice > 0 {
					return tr(a.sectionLabel(preview.choice - 1))
				}
				return preview.root
			})).Style(s.FontWeight(s.Bold), s.SingleLine(true))
			ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
				ui.Spinner().Label(tr("Opening repository"))
				ui.Text(tr("Reading branches, changes and history…")).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true))
				navButton(tr("Cancel")).OnClick(handler(a.cancelLoading))
			})
			ui.DynamicOn(func() int { trackUI(); return len(preview.commits) }, func(n int) {
				if n == 0 {
					return
				}
				ui.Text(tr("Recent commits")).Style(s.FontWeight(s.Bold))
				ui.ScrollView().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
						for _, c := range preview.commits {
							ui.Text(c.ShortHash + "   " + c.Subject).Style(s.SingleLine(true))
						}
					})
				})
			})
		})
	})
}
