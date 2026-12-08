package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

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

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// preferredCommitDescriptionHeight renders one completed message using the
// same raw/Markdown path as the visible pane, then measures its natural size.
// The previous frame's geometry is opt-in only: a new document has no useful
// measurement until the following build has laid it out.
func (a *app) preferredCommitDescriptionHeight(commit repository.Commit, state commitDetailViewState, scrollState *ui.ScrollState) commitDescriptionMeasurement {
	c := ui.Current()
	state.requestMessage(commit)
	message := state.message
	var measured commitDescriptionMeasurement
	switch {
	case message.showLoading:
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Spinner().Label(tr("Loading the full commit message…"))
			ui.Text(tr("Loading the full commit message…")).Style(s.TextColor(s.Palette.TextMuted))
		})
		return measured
	case message.loading:
		return measured
	case message.error != "":
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(message.error).Style(s.TextColor(s.Palette.Danger), s.SingleLine(true), s.Grow(1), s.MinWidth(0)).Tooltip(message.error)
			// TODO(mygo 1.0): this handler changes message.hash, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			navButton(tr("Retry")).OnClick(func() {
				message.hash = ""
				state.requestMessage(commit)
			})
		})
		return measured
	case message.message.Description == "":
		return measured
	}
	headerHeight, contentHeight, contentWidth := float32(0), float32(0), float32(0)
	fullscreen := scrollState == &a.diffFullscreenMessageScroll
	bodyColumn := ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(4))
	if fullscreen && a.diffFullscreenMessageHeight > 0 {
		// The outer metadata scroll does not give its children a height
		// limit. Give the Markdown view its own measured viewport instead,
		// so a long message keeps its established internal scrolling.
		// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
		bodyColumn.Height(a.diffFullscreenMessageHeight)
	}
	bodyColumn.Children(func() {
		header := ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(tr("Description")).Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted), s.Grow(1))
			label, icon := tr("Show raw commit message"), fileCodeIcon
			if message.raw {
				label, icon = tr("Show rendered commit message"), fileDocIcon
			}
			flatIconButton(label, label, icon, 14, 3, false, func() {
				message.raw = !message.raw
			})
		})
		headerHeight = header.Bounds().H
		mode := "markdown"
		if message.raw {
			mode = "raw"
		}
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		c.Key("commit-description:" + commit.Hash + "/" + mode)
		body := ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Label(tr("Commit message"))
		if scrollState != nil {
			body.TrackScroll(scrollState)
		}
		body.Children(func() {
			if message.raw {
				ui.Text(message.message.Description).Selectable().Style(s.Width(s.Fill))
				return
			}
			if message.markdown == nil {
				message.markdown = &markdown.Options{WrapCode: true}
			}
			document := markdown.View(message.message.Description, message.markdown)
			contentHeight = document.Bounds().H
		})
		contentWidth = body.Bounds().W
		if message.raw && contentWidth > 0 {
			// TODO(mygo 1.0): c.MeasureText is gone: lay the text out with ui.ShapeText, or its spans with ui.ShapeRichText, and read its Width and Height
			_, contentHeight = c.MeasureText(contentWidth, ui.Span{Text: message.message.Description, Style: s.FontSize(c.Theme().FontSize)})
		}
	})
	if headerHeight > 0 && contentHeight > 0 {
		measured.height = headerHeight + 4 + contentHeight + commitDetailsPaneGap/2
		measured.width = contentWidth
	}
	if fullscreen && measured.valid() {
		// The maximized details already scroll as a whole, so the message takes
		// the height it needs rather than the small cap of the narrow pane, which
		// would cut a long message short with room to spare below it. The bound
		// only keeps a message of many thousands of lines from one huge layout.
		desired := min(max(measured.height, commitMessageDefaultHeight), commitDescriptionFullscreenMaxHeight)
		if a.diffFullscreenMessageHeight != desired {
			a.diffFullscreenMessageHeight = desired
			// TODO(mygo 1.0): c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)
			c.Invalidate()
		}
	}
	return measured
}

// commitDescriptionSplit keeps manual height changes by commit identity while
// allowing an untouched commit to pick its initial comfortable message size.
func (a *app) commitDescriptionSplit(commit repository.Commit, state commitDetailViewState, filesAndDiff func()) ui.Element {
	c := ui.Current()
	message := state.message
	if override, ok := message.heightByCommit[commit.Hash]; ok {
		message.height = override
	}
	before := message.height
	var measured commitDescriptionMeasurement
	element := paneSplitVerticalReserve(&message.height, diffRegionMinHeight, commitDetailsPaneGap/2,
		func() {
			measured = a.preferredCommitDescriptionHeight(commit, state, &message.scroll)
		}, filesAndDiff)
	if message.height != before {
		if message.heightByCommit == nil {
			message.heightByCommit = make(map[string]float32)
		}
		message.heightByCommit[commit.Hash] = message.height
		return element
	}
	if custom := message.heightByCommit[commit.Hash]; custom > 0 {
		return element
	}
	if !measured.valid() {
		return element
	}
	desired := commitDescriptionAutomaticHeight(element, measured)
	if difference := desired - message.height; difference > 0.5 || difference < -0.5 {
		// Bounds belong to the previous frame; this frame is only valid after
		// a second layout. Refresh rather than replacing or storing Elements.
		message.height = desired
		// TODO(mygo 1.0): c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)
		c.Invalidate()
	}
	return element
}
