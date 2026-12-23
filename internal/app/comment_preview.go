package app

import (
	"context"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mdeditor"
)

// commentPreview is one writing box's Preview tab: the draft as the block
// editor shows it, read only.
type commentPreview struct {
	// source is the draft doc was made of; a draft that has since changed, as
	// one that was posted, is being written again.
	source string
	doc    *mdeditor.Document
	images *markdownImages
}

func (p *commentPreview) shows(draft string) bool { return p.doc != nil && p.source == draft }

// showCommentPreview makes the preview of draft. page places the pictures, as
// the address of the issue or request written on.
func (a *app) showCommentPreview(p *commentPreview, draft, page string) {
	ctx := context.Background()
	if a.session != nil {
		ctx = a.repositoryWork.Context()
	}
	loader := a.commentImages(ctx, page, nil)
	images := newMarkdownImages()
	images.fetch = func(_, address string) ([]byte, error) {
		ctx, cancel := context.WithTimeout(loader.ctx, commentImageTimeout)
		defer cancel()
		return loader.read(ctx, address)
	}
	doc := mdeditor.NewDocument(htmlImagesToMarkdown(draft))
	images.pump(currentServices(), doc, "")
	p.source, p.doc, p.images = draft, doc, images
}

// commentPreviewHeight is the least room a preview has, which scrolls past it.
const commentPreviewHeight = 220

// writingBox is a Markdown draft with Write and Preview tabs. write builds the
// input.
func (a *app) writingBox(id string, draft *string, page func() string, height float32, write func()) {
	if a.commentPreviews == nil {
		a.commentPreviews = map[string]*commentPreview{}
	}
	preview := a.commentPreviews[id]
	if preview == nil {
		preview = &commentPreview{}
		a.commentPreviews[id] = preview
	}
	previewing := func() bool { return preview.shows(*draft) }
	tab := func(label string, on func() bool, choose func()) {
		button := navButtonBase().Label(tr(label)).OnClick(handler(choose))
		button.Style(s.Padding(3, 10), cornerRadius(6), s.NoShrink(true), s.Dynamic(func() s.Attr {
			trackUI()
			if on() {
				return s.Of(s.TextColor(s.Palette.Text), s.FontWeight(s.Bold), s.Background(s.Palette.Surface))
			}
			return s.TextColor(s.Palette.TextMuted)
		}), s.Hover(s.TextColor(s.Palette.Text)))
		button.Children(func() { ui.Text(tr(label)).Style(s.SingleLine(true)) })
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.NoShrink(true)).Children(func() {
		ui.Row().Style(s.Gap(4), s.NoShrink(true)).Children(func() {
			tab("Write", func() bool { return !previewing() }, func() { preview.doc = nil })
			tab("Preview", previewing, func() { a.showCommentPreview(preview, *draft, page()) })
		})
		ui.DynamicOn(live(func() *mdeditor.Document {
			if previewing() {
				return preview.doc
			}
			return nil
		}), func(doc *mdeditor.Document) {
			if doc == nil {
				write()
				return
			}
			// The line box is a row of the diff, whose height is set.
			room := height
			if id != "line" {
				room = max(room, commentPreviewHeight)
			}
			ui.Column().Style(s.Width(s.Fill), s.Height(room), s.NoShrink(true), s.Overflow(s.Clip), s.BorderWidth(1),
				s.BorderColor(s.Palette.Border), cornerRadius(6)).Children(func() {
				if strings.TrimSpace(preview.source) == "" {
					ui.Text(tr("Nothing to preview")).Style(s.TextColor(s.Palette.TextMuted), s.Padding(10))
					return
				}
				images, services := preview.images, currentServices()
				ui.Watch(func() int { return images.revision.Get() }, func(_, _ int) { images.pump(services, doc, "") })
				view := mdeditor.Editor(doc, mdeditor.Options{
					Preset:     mdeditor.Simple,
					ReadOnly:   true,
					Toolbar:    &mdeditor.ToolbarOptions{},
					NoFind:     true,
					Label:      tr("Markdown preview"),
					FontSize:   a.markdownFontSize(),
					LineHeight: a.markdownLineHeight(),
					Messages:   markdownEditorMessages(),
				})
				// The editor pads its page for a whole window; a box this
				// small takes most of that back.
				view.Root.Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Margin(-20, -14, 0, -14))
			})
		})
	})
}
