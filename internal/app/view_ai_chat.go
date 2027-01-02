package app

import (
	"cmp"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/aichat"
)

// The window of the AI chats. It floats over every tab and is no dialog: the
// page below stays in use. Closing it stops nothing.

const (
	aiChatWidth, aiChatHeight float32 = 430, 620
	aiChatLeastW, aiChatLowH  float32 = 340, 320
	aiChatRight, aiChatBelow  float32 = 18, 44
	// The list beside the chat, which is never dragged narrower than that.
	aiChatListW, aiChatListLeast float32 = 240, 180
	// aiChatStripW is what stays of the list when it is folded.
	aiChatStripW float32 = 52
	// aiChatHeadH is the height of what is above the list and above the chat.
	aiChatHeadH float32 = 54
	aiChatEdge  float32 = 8
	// aiRowsShown is how much of a long chat is drawn before it is asked for.
	aiRowsShown = 60
)

type aiChatView struct {
	open, mini bool
	// folded leaves a strip of the list beside the chat.
	folded bool
	// slide is how the list comes and goes, while the window is shown.
	slide *aiListSlide
	// searching shows the field that narrows the list down to query.
	searching bool
	query     string
	// renaming is the ID of the chat whose name is being written.
	renaming, name string
	// focus changes when the field should take the keyboard.
	focus int
	// field is where the question is written.
	field   ui.Element
	earlier bool
	// guide shows all that a chat can do, and tried is the question that was last
	// taken from there, or from a new chat.
	guide bool
	// guideQuery is what the user looks for in it.
	guideQuery string
	tried      string
	// steps are the runs of look-ups that the user unfolded, by their entry.
	steps map[int]bool

	placed bool
	// width is that of the chat; the list, when it is shown, adds its own.
	right, below, width, height, list float32
	// moved changes as the window is dragged. Only its place follows, and not all
	// that is shown, as after redraw.
	moved *ui.Signal[int]
}

// follow has a binding follow the window as it is dragged.
func (v *aiChatView) follow() {
	if v.moved != nil {
		v.moved.Get()
	}
}

func (v *aiChatView) move() {
	if v.moved != nil {
		v.moved.Set(v.moved.Peek() + 1)
	}
}

func (v *aiChatView) shown() bool { return v.open && !v.mini }

// writing says that the keyboard is in the question.
func (v *aiChatView) writing() bool { return v.shown() && v.field.Valid() && v.field.FocusWithin() }

// writesInChat says that the user is writing in the AI chat of this window.
func (a *app) writesInChat() bool { return a.chatHasKeyboard != nil && a.chatHasKeyboard() }

// aiLayout are the places of the window that layout.json keeps.
func (v *aiChatView) fields() map[string]*float32 {
	return map[string]*float32{"ai.right": &v.right, "ai.below": &v.below, "ai.width": &v.width, "ai.height": &v.height, "ai.list": &v.list}
}

func (sh *shell) placeAIChat() {
	v := &sh.ai.view
	if v.placed {
		return
	}
	v.placed = true
	v.right, v.below, v.width, v.height, v.list = aiChatRight, aiChatBelow, aiChatWidth, aiChatHeight, aiChatListW
	for key, field := range v.fields() {
		if data, ok := sh.layout[key]; ok {
			layoutField{size: field, most: layoutMaxSize}.decode(data)
		}
	}
	if data, ok := sh.layout["ai.folded"]; ok {
		layoutField{flag: &v.folded}.decode(data)
	}
	// An older version kept the width with the list, which was shown when wide.
	if data, ok := sh.layout["ai.wide"]; ok {
		wide := false
		layoutField{flag: &wide}.decode(data)
		if wide {
			v.width = max(v.width, 760) - 226
		}
	}
}

func (sh *shell) keepAIChatPlace() {
	if sh.layout == nil {
		sh.layout = map[string]json.RawMessage{}
	}
	v := &sh.ai.view
	for key, field := range v.fields() {
		sh.layout[key] = layoutField{size: field}.encode()
	}
	sh.layout["ai.folded"] = layoutField{flag: &v.folded}.encode()
	delete(sh.layout, "ai.wide")
	sh.layoutDirty = true
	sh.scheduleLayoutSave()
}

func (sh *shell) openAIChat() {
	if sh.currentSettings().AIOff {
		return
	}
	sh.placeAIChat()
	sh.loadAIChats()
	v := &sh.ai.view
	v.open, v.mini = true, false
	v.focus++
	if chat := sh.ai.current; chat != nil {
		chat.unread = false
		if len(chat.Entries) == 0 && chat.draft == "" && !(chat.chosen && (chat.Repo == "" || sh.aiRepoOpen(chat.Repo))) {
			chat.Repo = sh.aiRepoShown()
		}
	}
	sh.invalidate()
}

func (sh *shell) toggleAIChat() {
	if sh.ai.view.shown() {
		sh.ai.view.open = false
		sh.invalidate()
		return
	}
	sh.openAIChat()
}

// aiNews is how many chats are at work, and how many have an answer that the
// user has not seen.
func (d *aiDesk) aiNews() (working, unread int) {
	for _, chat := range d.chats {
		if chat.busy() {
			working++
		} else if chat.unread {
			unread++
		}
	}
	return working, unread
}

func aiChatTip() string { return tr("AI chat") + " (" + cmdShortcutChord() + "+Shift+I)" }

// toggleAIChat shows or hides the chats, from the foot of a page.
func (a *app) toggleAIChat() {
	if sh := a.shell(); sh != nil {
		sh.toggleAIChat()
		return
	}
	a.openAIChat()
}

// aiChatSpark is the sparkle of a button that opens the chats, lit while they
// are open, with a dot while one is at work or has an answer not seen yet.
func aiChatSpark(size float32, color func(t *ui.Theme) s.Color, shell func() *shell) {
	news := func() (open bool, working, unread int) {
		if sh := shell(); sh != nil {
			working, unread = sh.ai.aiNews()
			open = sh.ai.view.open
		}
		return open, working, unread
	}
	ui.Box().Style(s.Width(size), s.Height(size), s.NoShrink(true)).Children(func() {
		ui.Icon(sparkIcon).Style(s.FontSize(size), restyled(func(t *ui.Theme) s.Attr {
			if open, _, _ := news(); open {
				return s.TextColor(t.Accent)
			}
			return s.TextColor(color(t))
		}))
		ui.Box().Style(s.Position(s.Absolute), s.Right(-3), s.Top(-3), s.Width(7), s.Height(7), s.Radius(chromeRadius(4)), restyled(func(t *ui.Theme) s.Attr {
			if _, _, unread := news(); unread > 0 {
				return s.Background(t.Warning)
			}
			return s.Background(t.Accent)
		})).Hidden(liveBool(func() bool { _, working, unread := news(); return working+unread == 0 }))
	})
}

// aiButtonView opens the chats from the title bar, on a page that has no button
// for it at its foot.
func (sh *shell) aiButtonView() {
	ui.Show(liveBool(func() bool { a := sh.activeApp(); return a != nil && !a.settings.AIOff && !a.aiChatAtFoot() }), func() {
		button := chromeButton().Style(s.Height(tabPillHeight), s.Padding(5), restyled(func(t *ui.Theme) s.Attr {
			if sh.ai.view.open {
				return s.Background(t.Accent.Alpha(0.14))
			}
			return s.Of(s.Background(s.Transparent), s.Hover(s.Background(t.SurfaceHover)))
		})).Label(tr("AI chat")).Tooltip(aiChatTip()).OnClick(handler(sh.toggleAIChat))
		button.Children(func() {
			aiChatSpark(15, func(t *ui.Theme) s.Color { return t.TextMuted }, func() *shell { return sh })
		})
	})
}

// aiChatAtFoot says the page has a button for the chats itself: at its foot, or
// in the bar of the Terminals. The Timeline has none.
func (a *app) aiChatAtFoot() bool { return a.pageKind() != 2 }

// terminalsListAIButton is the button for the chats in the list of the Terminals,
// while the bar that has it is not on show.
func (st *terminalsState) terminalsListAIButton() {
	ui.Show(live(func() bool { return st.target == nil || st.card.hidesTerminals() }), st.terminalsAIButton)
}

// terminalsAIButton opens the chats from the bar of the Terminals.
func (st *terminalsState) terminalsAIButton() {
	ui.Show(liveBool(func() bool { return !st.shell.currentSettings().AIOff }), func() {
		button := quietButton(5).Label(tr("AI chat")).Tooltip(aiChatTip()).OnClick(handler(st.shell.toggleAIChat))
		button.Children(func() {
			aiChatSpark(15, func(t *ui.Theme) s.Color { return t.Text }, func() *shell { return st.shell })
		})
	})
}

// aiChatStatusButton opens the chats from the status bar.
func (a *app) aiChatStatusButton(named func() bool) {
	button := navButtonBase().Style(s.Align(s.Center), s.Gap(5), s.Padding(2, 7), s.Height(iconButtonHeight),
		themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }), classicFrame(), classicBevel(true), s.Hover(s.Background(s.Palette.SurfaceHover))).
		Label(tr("AI chat")).Tooltip(aiChatTip()).OnClick(handler(a.toggleAIChat))
	button.Children(func() {
		aiChatSpark(14, func(t *ui.Theme) s.Color { return t.Text }, a.shell)
		ui.Show(named, func() {
			ui.Text(tr("AI chat")).Style(s.SingleLine(true), themed(func(t *ui.Theme) s.Attr { return s.FontSize(t.FontSize - 1) }))
		})
	})
}

func (sh *shell) aiChatView() {
	const (
		away = iota
		pill
		panel
	)
	ui.DynamicOn(live(func() int {
		switch v := &sh.ai.view; {
		case !v.open || !sh.isFront() || sh.currentSettings().AIOff:
			return away
		case v.mini:
			return pill
		}
		return panel
	}), func(now int) {
		switch now {
		case pill:
			sh.aiChatPill()
		case panel:
			sh.aiChatPanel()
		}
	})
}

func (sh *shell) aiChatPill() {
	button := navButtonBase().Label(tr("Open the AI chat")).OnClick(handler(sh.openAIChat))
	button.Style(s.Position(s.Absolute), s.Right(aiChatRight), s.Bottom(aiChatBelow), s.Align(s.Center), s.Gap(8), s.Padding(9, 14), cornerRadius(999),
		s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Hover(s.Background(s.Palette.SurfaceHover)),
		s.Shadow(s.BoxShadow{Y: 6, Blur: 20, Color: s.RGBA(0, 0, 0, 0.28)}))
	button.Children(func() {
		ui.Icon(sparkIcon).Style(s.FontSize(15), s.TextColor(s.Palette.Accent))
		ui.Text(tr("AI chat")).Style(s.SingleLine(true))
		ui.DynamicOn(live(func() [2]int { working, unread := sh.ai.aiNews(); return [2]int{working, unread} }), func(news [2]int) {
			if news[0] > 0 {
				cockpitChip(trf("%d answering", news[0]), s.Palette.Accent, nil)
			}
			if news[1] > 0 {
				cockpitChip(trf("%d answered", news[1]), s.Palette.Warning, nil)
			}
		})
	})
}

// aiChatBox is where the window is, inside the app's.
func (v *aiChatView) box(window ui.Size) (right, below, width, height float32) {
	v.follow()
	width, height = max(v.width, aiChatLeastW), max(v.height, aiChatLowH)
	most := max(window.Width-2*aiChatEdge, 1)
	alone, both := min(width+aiChatStripW, most), v.openWidth(window)
	width = alone + (both-alone)*v.listPart()
	height = min(height, max(window.Height-2*aiChatEdge-float32(titleBarHeight), 1))
	right = min(max(v.right, aiChatEdge), max(window.Width-width-aiChatEdge, aiChatEdge))
	below = min(max(v.below, aiChatEdge), max(window.Height-height-aiChatEdge-float32(titleBarHeight), aiChatEdge))
	return right, below, width, height
}

// openWidth is how wide it is with the list.
func (v *aiChatView) openWidth(window ui.Size) float32 {
	v.follow()
	return min(max(v.width, aiChatLeastW)+max(v.list, aiChatListLeast), max(window.Width-2*aiChatEdge, 1))
}

// listRoom is how wide the list is in a window of that width: the chat keeps
// its least.
func (v *aiChatView) listRoom(width float32) float32 {
	return max(min(v.list, width-aiChatLeastW), aiChatListLeast)
}

// sideWidth is how wide the list is now, or the strip that stays of it.
func (v *aiChatView) sideWidth(window ui.Size) float32 {
	return aiChatStripW + (v.listRoom(v.openWidth(window))-aiChatStripW)*v.listPart()
}

// aiListSlide has the window grow and shrink by its list.
type aiListSlide struct {
	pos    *ui.Animated
	moving *ui.Signal[bool]
	end    func()
}

func (v *aiChatView) sliding() bool { return v.slide != nil && v.slide.moving.Get() }

// listPart is how much of the list is in, from 0 to 1.
func (v *aiChatView) listPart() float32 {
	switch {
	case v.sliding():
		return min(max(v.slide.pos.Get(), 0), 1)
	case v.folded:
		return 0
	}
	return 1
}

// watchListSlide readies the slide for as long as the window is shown.
func (v *aiChatView) watchListSlide() {
	slide := &aiListSlide{pos: ui.NewAnimated(0, aiListAnimation()), moving: ui.NewSignal(false)}
	v.slide = slide
	slide.end = func() {
		if slide.moving.Peek() {
			slide.moving.Set(false)
			paneSlideEnded()
		}
	}
	ui.Watch(func() bool { return slide.pos.Settled() }, func(settled, _ bool) {
		if settled {
			slide.end()
		}
	})
	ui.OnCleanup(safeEvent0(func() {
		// A window that is closed on the way must not keep the others waiting.
		slide.end()
		if v.slide == slide {
			v.slide = nil
		}
	}))
}

func aiListAnimation() ui.Animation {
	return ui.Animation{Duration: paneCollapseDuration, Ease: ui.EaseInOut}
}

func (sh *shell) foldAIChats(folded bool) {
	v := &sh.ai.view
	if slide := v.slide; slide != nil && folded != v.folded && paneCollapseDuration > 0 {
		// From where it is, also in the middle of a slide.
		from, to := v.listPart(), float32(1)
		if folded {
			to = 0
		}
		slide.pos.Jump(from)
		if from == to {
			slide.end() // turned around before it moved
		} else {
			if !slide.moving.Peek() {
				paneSlideStarted()
				slide.moving.Set(true)
			}
			slide.pos.Animate(to, aiListAnimation())
		}
	}
	v.folded = folded
	if folded {
		v.searching, v.query = false, ""
	}
	sh.keepAIChatPlace()
}

func (sh *shell) aiChatPanel() {
	v := &sh.ai.view
	v.watchListSlide()
	v.moved = ui.NewSignal(0)
	size := ui.Current().Size()
	box := ui.Row().Role(ui.RoleGroup).Label(tr("AI chat"))
	box.Style(s.Position(s.Absolute), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border), cockpitRadius(4), s.Overflow(s.Clip),
		s.Shadow(s.BoxShadow{Y: 10, Blur: 34, Color: s.RGBA(0, 0, 0, 0.32)}), s.Dynamic(func() s.Attr {
			trackUI()
			right, below, width, height := v.box(size.Get())
			return s.Of(s.Right(right), s.Bottom(below), s.Width(width), s.Height(height))
		}))
	// What is pressed here is not for the page below.
	box.OnPointer(func(ui.PointerEvent) {})
	box.OnKey(safeEventBool(func(event ui.KeyEvent) bool {
		if event.Key != ui.KeyEscape || event.Mods != 0 || v.renaming != "" {
			return false
		}
		v.open = false
		redraw()
		return true
	}))
	box.Children(func() {
		ui.DynamicOn(live(func() bool { return v.folded && !v.sliding() }), func(strip bool) {
			if strip {
				sh.aiChatStrip()
				return
			}
			// The list keeps its width and its place beside the chat: the edge of
			// the window moves over it.
			ui.Box().Style(s.NoShrink(true), s.Height(s.Fill), s.Overflow(s.Clip), s.Dynamic(func() s.Attr {
				trackUI()
				return s.Width(v.sideWidth(size.Get()))
			})).Children(func() {
				ui.Column().Role(ui.RoleGroup).Label(tr("Chats")).Style(s.Position(s.Absolute), s.Right(0), s.Top(0), s.Bottom(0), s.Background(s.Palette.Surface.Alpha(0.5)), s.Dynamic(func() s.Attr {
					trackUI()
					return s.Width(v.listRoom(v.openWidth(size.Get())))
				})).Children(sh.aiChatList)
			})
			sh.aiChatDivider(size)
		})
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill)).Children(func() {
			ui.DynamicOn(live(func() *aiChat { return sh.ai.current }), func(chat *aiChat) {
				if chat == nil {
					sh.aiChatHead(nil)
					ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Width(s.Fill)).Children(func() { ui.Spinner().Label(tr("Loading")) })
					return
				}
				sh.aiChatHead(chat)
				sh.aiConversation(chat)
				ui.Divider()
				sh.aiComposer(chat)
			})
		})
		sh.aiChatGrips(size)
	})
}

// aiChatDivider is the line between the list and the chat. Dragged, it gives to
// the one what it takes from the other.
func (sh *shell) aiChatDivider(size ui.Reader[ui.Size]) {
	v := &sh.ai.view
	var from, list, width float32
	held := false
	line := ui.Box().Group().Style(s.Width(1), s.Height(s.Fill), s.NoShrink(true), s.ZIndex(2), s.Background(s.Palette.Border))
	line.Children(func() {
		grip := ui.Box().Label(tr("Resize the list of chats")).Style(s.Position(s.Absolute), s.Left(-3), s.Top(0), s.Bottom(0), s.Width(7), s.Cursor(s.CursorResizeEW))
		grip.Children(func() {
			ui.Box().Style(s.Position(s.Absolute), s.Left(2), s.Top(0), s.Bottom(0), s.Width(3), restyled(func(t *ui.Theme) s.Attr {
				if held {
					return s.Background(t.Accent)
				}
				return s.Of(s.Background(s.Transparent), s.GroupHover(s.Background(t.Accent.Alpha(0.6))))
			}))
		})
		grip.OnPointer(safeEvent(func(event ui.PointerEvent) {
			switch event.Kind {
			case ui.PointerPress:
				if event.Button == 0 && !v.sliding() {
					_, _, width, _ = v.box(size.Peek())
					held, from, list = true, event.Window.X, v.listRoom(width)
					redraw()
				}
			case ui.PointerMove:
				if held {
					v.list = max(min(list+event.Window.X-from, width-aiChatLeastW), aiChatListLeast)
					v.width = width - v.list
					v.move()
				}
			case ui.PointerRelease, ui.PointerCancel:
				if held {
					held = false
					sh.keepAIChatPlace()
					redraw()
				}
			}
		}))
	})
}

// aiChatGrips are the edges that change the size: the corner of the window that
// is not where it stands.
func (sh *shell) aiChatGrips(size ui.Reader[ui.Size]) {
	v := &sh.ai.view
	grip := func(across, up bool, place ...s.Attr) {
		var from ui.Point
		var width, height, list float32
		held := false
		edge := ui.Box().Style(append(place, s.Position(s.Absolute), s.ZIndex(3))...)
		edge.OnPointer(safeEvent(func(event ui.PointerEvent) {
			switch event.Kind {
			case ui.PointerPress:
				if event.Button == 0 && !v.sliding() {
					held, from = true, event.Window
					v.right, v.below, width, height = v.box(size.Peek())
					if list = aiChatStripW; !v.folded {
						list = v.listRoom(width)
					}
				}
			case ui.PointerMove:
				if !held {
					return
				}
				window := size.Peek()
				if across {
					v.width = max(min(width+from.X-event.Window.X, window.Width-v.right-aiChatEdge)-list, aiChatLeastW)
				}
				if up {
					v.height = min(max(height+from.Y-event.Window.Y, aiChatLowH), window.Height-v.below-aiChatEdge-float32(titleBarHeight))
				}
				v.move()
			case ui.PointerRelease, ui.PointerCancel:
				if held {
					held = false
					sh.keepAIChatPlace()
				}
			}
		}))
	}
	grip(true, false, s.Left(0), s.Top(12), s.Bottom(0), s.Width(5), s.Cursor(s.CursorResizeEW))
	grip(false, true, s.Left(12), s.Right(0), s.Top(0), s.Height(5), s.Cursor(s.CursorResizeNS))
	grip(true, true, s.Left(0), s.Top(0), s.Width(12), s.Height(12), s.Cursor(s.CursorResizeNWSE))
}

// aiDrag has the window follow the pointer on its header.
func (sh *shell) aiDrag(head ui.Element) {
	v := &sh.ai.view
	size := ui.Current().Size()
	var from ui.Point
	var right, below float32
	held := false
	head.OnPointer(safeEvent(func(event ui.PointerEvent) {
		switch event.Kind {
		case ui.PointerPress:
			if event.Button == 0 {
				held, from = true, event.Window
				right, below, _, _ = v.box(size.Peek())
			}
		case ui.PointerMove:
			if held && event.Window != from {
				v.right, v.below = right+from.X-event.Window.X, below+from.Y-event.Window.Y
				v.right, v.below, _, _ = v.box(size.Peek())
				v.move()
			}
		case ui.PointerRelease, ui.PointerCancel:
			if held {
				held = false
				sh.keepAIChatPlace()
			}
		}
	}))
}

func (sh *shell) aiChatHead(chat *aiChat) {
	v := &sh.ai.view
	head := ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Gap(8), s.Padding(0, 10, 0, 14), s.Height(aiChatHeadH), s.Cursor(s.CursorGrab))
	sh.aiDrag(head)
	head.Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
			if chat == nil {
				ui.Text(tr("AI chat")).Style(s.FontWeight(s.Bold))
				return
			}
			ui.DynamicOn(live(func() bool { return v.renaming == chat.ID }), func(naming bool) {
				if naming {
					input := textInput(bind(&v.name))
					input.OnSubmit(handler(func() { sh.renameAIChat(chat, v.name) }))
					input.Element.AutoFocus()
					input.Element.OnKey(safeEventBool(func(event ui.KeyEvent) bool {
						if event.Key != ui.KeyEscape {
							return false
						}
						v.renaming = ""
						redraw()
						return true
					}))
					input.Element.OnFocusLeave(handler(func() {
						if v.renaming == chat.ID {
							sh.renameAIChat(chat, v.name)
						}
					}))
					recordedField(input.Element).Label(tr("Name of the chat")).Style(s.Width(s.Fill), s.Height(26))
					return
				}
				ui.Text(live(func() string { return cmp.Or(chat.Name, tr("New chat")) })).Style(s.FontWeight(s.Bold), s.SingleLine(true))
				ui.Text(live(func() string {
					about := tr("General")
					if chat.Repo != "" {
						about = repoName(chat.Repo)
					}
					if used := chat.Input + chat.Output; used > 0 {
						about += " · " + trf("%s tokens used", aiCount(used-chat.Cached))
					}
					return about
				})).Tooltip(live(func() string {
					if chat.Input+chat.Output == 0 {
						return chat.Repo
					}
					used := trf("%s read, %s written", aiCount(chat.Input-chat.Cached), aiCount(chat.Output))
					if chat.Cached > 0 {
						// Each look-up sends the whole chat again.
						used += "\n" + trf("%s more read again from the cache of the service", aiCount(chat.Cached))
					}
					return strings.TrimSpace(chat.Repo + "\n" + used)
				})).Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
			})
		})
		if chat != nil {
			ui.Show(liveBool(func() bool { return len(chat.Entries) > 0 }), func() {
				sh.aiChatMenu(chat, compactIconButton(navButtonBase()).Label(tr("More for this chat")))
			})
			iconButton("What it can do", "Everything it can do", hintIcon, nil, sh.openAIGuide)
		}
		iconButton("Minimize the AI chat", "Minimize", chevronDownIcon, nil, func() { v.mini = true })
		iconButton("Close the AI chat", "Close. An answer goes on, and the chats stay.", closeIcon, nil, func() { v.open = false })
	})
	ui.Divider()
}

// aiChatMenu makes a button of what can be done with a chat.
func (sh *shell) aiChatMenu(chat *aiChat, button ui.Element) {
	button.PopoverMenuButton(safeEvent(func(m *ui.Menu) { sh.aiChatItems(m, chat) }))
	button.Children(func() { ui.Icon(moreIcon).Style(s.FontSize(14), s.TextColor(s.Palette.Text)) })
}

func (sh *shell) aiChatItems(m *ui.Menu, chat *aiChat) {
	if len(chat.Entries) == 0 {
		toolbarMenuItem(m, "Delete", trashIcon, func() { sh.askDeleteAIChat(chat) })
		return
	}
	toolbarMenuItem(m, "Rename", editIcon, func() {
		sh.showAIChat(chat)
		sh.ai.view.renaming, sh.ai.view.name = chat.ID, chat.Name
	})
	toolbarMenuItem(m, "Copy the chat", copyIcon, func() {
		if a := sh.activeApp(); a != nil {
			a.notifyCopied(currentServices(), "text", chat.markdown())
		}
	})
	m.Separator()
	toolbarMenuItem(m, "Delete", trashIcon, func() { sh.askDeleteAIChat(chat) })
}

// markdown is the chat to take elsewhere, without what the tools read.
func (c *aiChat) markdown() string {
	parts := []string{"# " + c.Name}
	for _, entry := range c.Entries {
		switch {
		case entry.Text == "":
		case entry.Assistant:
			parts = append(parts, entry.Text)
		default:
			parts = append(parts, "> "+strings.ReplaceAll(entry.Text, "\n", "\n> "))
		}
	}
	return strings.Join(parts, "\n\n") + "\n"
}

func aiCount(tokens int) string {
	switch {
	case tokens >= 1_000_000:
		return fmt.Sprintf("%.1fM", float64(tokens)/1_000_000)
	case tokens >= 1000:
		return fmt.Sprintf("%.1fK", float64(tokens)/1000)
	}
	return fmt.Sprint(tokens)
}

// --- the list ---

type aiListRow struct {
	chat *aiChat
	// head begins the chats of a repository.
	head string
	// What of the chat the row shows, so that it is made anew when it changes.
	name, when string
	state      int
	unread, on bool
	// empty is a chat with no question yet, and drafted one with words in its field.
	empty, drafted bool
}

// emptyRow is the row of a chat that has no question yet. One that the user left
// shows what they wrote.
func (d *aiDesk) emptyRow(chat *aiChat) aiListRow {
	draft := strings.Join(strings.Fields(chat.draft), " ")
	row := aiListRow{chat: chat, name: tr("New chat"), when: tr("General"), on: d.current == chat, empty: true, drafted: draft != ""}
	switch {
	case !row.on && row.drafted:
		row.when = shorten(draft, 80)
	case chat.Repo != "":
		row.when = repoName(chat.Repo)
	}
	return row
}

// rows are the chats by repository, that of the last used chat first and
// the general ones last. Those without a question are above them all, and are
// not searched.
func (d *aiDesk) rows() []aiListRow {
	var repos []string
	by := map[string][]*aiChat{}
	for _, chat := range d.kept() {
		if !chat.matches(d.view.query) {
			continue
		}
		if by[chat.Repo] == nil && chat.Repo != "" {
			repos = append(repos, chat.Repo)
		}
		by[chat.Repo] = append(by[chat.Repo], chat)
	}
	if by[""] != nil {
		repos = append(repos, "")
	}
	var rows []aiListRow
	for _, chat := range d.chats {
		if len(chat.Entries) == 0 && strings.TrimSpace(d.view.query) == "" {
			rows = append(rows, d.emptyRow(chat))
		}
	}
	for _, repo := range repos {
		head := tr("General")
		if repo != "" {
			head = repoName(repo)
		}
		rows = append(rows, aiListRow{head: head, name: repo})
		for _, chat := range by[repo] {
			rows = append(rows, aiListRow{chat: chat, name: chat.Name, when: relativeTime(chat.Changed), state: chat.state, unread: chat.unread, on: d.current == chat})
		}
	}
	return rows
}

// matches says whether the words of query are in the chat: its name, its
// repository, or what was asked and answered. The list asks each time it is
// drawn, so the answer is kept until the query or the chat changes.
func (c *aiChat) matches(query string) bool {
	query = strings.TrimSpace(query)
	if query == "" {
		return true
	}
	if found := &c.found; found.query != query || found.name != c.Name || found.entries != len(c.Entries) {
		text := []string{c.Name, repoName(c.Repo)}
		for _, entry := range c.Entries {
			text = append(text, entry.Text)
		}
		*found = aiFound{query: query, name: c.Name, entries: len(c.Entries), yes: containsWords(strings.Join(text, "\n"), query)}
	}
	return c.found.yes
}

// aiChatListHead is the top of the list, in the way of the other lists.
func (sh *shell) aiChatListHead() {
	d := &sh.ai
	v := &d.view
	head := ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Height(aiChatHeadH), s.Align(s.Center), s.Gap(2), s.Padding(0, 0, 0, 14), s.Cursor(s.CursorGrab))
	sh.aiDrag(head)
	head.Children(func() {
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(7)).Children(func() {
			ui.Text(tr("Chats")).Style(s.FontWeight(s.Bold), s.SingleLine(true), s.MinWidth(0))
			pillBadge(live(func() string { return fmt.Sprint(len(d.kept())) })).Tooltip(live(func() string {
				return trf("%d of %d chats", len(d.kept()), aiChatLimit(*sh.currentSettings())) + "\n" + tr("Change this in Settings > AI")
			}))
		})
		flatIconButton("Begin a new chat", "New chat", plusIcon, 15, 4, nil, func() { sh.newAIChat("") })
		flatToggleIconButton("Search chats", "Search chats", searchIcon, 15, 4, func() bool { return v.searching }, func() {
			v.searching, v.query = !v.searching, ""
		})
		ui.Show(liveBool(func() bool { return len(d.kept()) > 0 }), func() {
			flatIconButton("Delete all chats", "Delete all chats", trashIcon, 15, 4, nil, sh.askDeleteAIChats)
		})
		// In the middle of where the strip will be, so that the button stays under
		// the pointer as the list folds and unfolds.
		ui.Row().Style(s.Width(aiChatStripW), s.NoShrink(true), s.Justify(s.Center), s.Margin(0, 0, 0, -12)).Children(func() {
			flatIconButton("Hide the list of chats", "Hide the list of chats", paneExpandedIcon, 15, 4, nil, func() { sh.foldAIChats(true) })
		})
	})
	ui.Divider()
}

// aiChatStrip is the list folded to the edge: a tile for each chat, in the color
// of its repository, as the Terminals page has its workspaces.
func (sh *shell) aiChatStrip() {
	d := &sh.ai
	ui.Column().Role(ui.RoleGroup).Label(tr("Folded list of chats")).Style(s.Width(aiChatStripW), s.NoShrink(true), s.Height(s.Fill), s.Background(s.Palette.Surface.Alpha(0.5))).Children(func() {
		head := ui.Row().Style(s.Width(s.Fill), s.Height(aiChatHeadH), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorGrab))
		sh.aiDrag(head)
		head.Children(func() {
			flatIconButton("Show the list of chats", "Show the list of chats", paneCollapsedIcon, 15, 4, nil, func() { sh.foldAIChats(false) })
		})
		ui.Divider()
		ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Align(s.Center), s.Gap(6), s.Padding(8, 0)).Children(func() {
			flatIconButton("New chat", "New chat", plusIcon, 15, 4, nil, func() { sh.newAIChat("") })
			flatIconButton("Search chats", "Search chats", searchIcon, 15, 4, nil, func() {
				d.view.searching, d.view.query = true, ""
				sh.foldAIChats(false)
			})
			ui.ScrollView().Style(s.Grow(1), s.Basis(0), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(4), s.NoShrink(true)).Children(func() {
					ui.For(live(func() []aiListRow {
						return slices.DeleteFunc(d.rows(), func(row aiListRow) bool { return row.chat == nil })
					}), func(row aiListRow) string { return row.chat.ID }, sh.aiChatTile)
				})
			})
		})
	})
	ui.Box().Style(s.Width(1), s.Height(s.Fill), s.NoShrink(true), s.Background(s.Palette.Border))
}

func (sh *shell) aiChatTile(row aiListRow) {
	chat, place := row.chat, tr("General")
	color := s.Palette.Accent
	if chat.Repo != "" {
		place, color = repoName(chat.Repo), overviewRepoColor(chat.Repo)
	}
	dot, state := row.mark()
	if row.empty && !row.drafted {
		state = tr("No questions yet")
	}
	label := row.name
	if row.empty {
		label = joinWords(row.name, place) // the button above is called the same
	}
	tile := navButtonBase().Label(label).Tooltip(joinWords(row.name, place) + "\n" + state).OnClick(handler(func() { sh.showAIChat(chat) }))
	tile.Style(s.Width(36), s.Height(36), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), cornerRadius(8), s.Hover(s.Background(s.Palette.SurfaceHover)))
	if row.on {
		tile.Style(s.Background(s.Palette.Accent.Alpha(0.18)))
	}
	if !row.empty || row.drafted {
		tile.PopoverMenu(safeEvent(func(m *ui.Menu) { sh.aiChatItems(m, chat) }))
	}
	tile.Children(func() {
		ui.Row().Style(s.Width(24), s.Height(24), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), cornerRadius(6), s.Background(color)).Children(func() {
			if letter := initialOf(row.name); letter != "" && !row.empty {
				ui.Text(letter).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(s.RGBA(255, 255, 255, 1)))
			} else {
				ui.Icon(discussionIcon).Style(s.FontSize(13), s.TextColor(s.RGBA(255, 255, 255, 1)))
			}
		})
		if row.state == aiQueued || row.state == aiAnswering || row.unread {
			ui.Box().PassThrough(true).Style(s.Position(s.Absolute), s.Right(3), s.Bottom(3), s.Width(9), s.Height(9), cornerRadius(5), s.BorderWidth(1), s.BorderColor(s.Palette.Background), s.Background(dot))
		}
	})
}

// mark is the color of a chat's dot, and how it stands in words.
func (row aiListRow) mark() (s.Color, string) {
	switch {
	case row.state == aiQueued:
		return s.Palette.Accent.Alpha(0.5), tr("Waits")
	case row.state == aiAnswering:
		return s.Palette.Accent, tr("Answers")
	case row.unread:
		return s.Palette.Warning, tr("Answered")
	}
	return s.Palette.TextMuted.Alpha(0.35), row.when
}

// aiChatSearch is the field that narrows the list. Enter opens the first chat
// it found, Escape ends the search.
func (sh *shell) aiChatSearch() {
	v := &sh.ai.view
	input := searchField(bind(&v.query)).Placeholder(tr("Names and messages"))
	input.AutoFocus()
	input.OnSubmit(handler(func() {
		for _, row := range sh.ai.rows() {
			if row.chat != nil && strings.TrimSpace(v.query) != "" {
				sh.showAIChat(row.chat)
				return
			}
		}
	}))
	input.Element.OnKey(safeEventBool(func(event ui.KeyEvent) bool {
		if event.Key != ui.KeyEscape || event.Mods != 0 {
			return false
		}
		v.searching, v.query = false, ""
		redraw()
		return true
	}))
	recordedField(input.Element).Label(tr("Search the chats")).Style(s.Width(s.Fill), s.NoShrink(true))
}

func (sh *shell) aiChatList() {
	d := &sh.ai
	sh.aiChatListHead()
	ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(8, 8), s.Gap(6)).Children(func() {
		ui.Show(liveBool(func() bool { return d.view.searching }), sh.aiChatSearch)
		ui.Show(liveBool(func() bool { return len(d.rows()) == 0 }), func() {
			ui.DynamicOn(live(func() bool { return len(d.kept()) > 0 }), func(some bool) {
				if some {
					listSearchEmpty("No chats match")
					return
				}
				ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() { mutedNote(tr("No chats yet")) })
			})
		})
		ui.ScrollView().Hidden(liveBool(func() bool { return len(d.rows()) == 0 })).Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(2), s.NoShrink(true)).Children(func() {
				ui.For(live(d.rows), func(row aiListRow) string {
					if row.chat == nil {
						return "repo " + row.name
					}
					return row.chat.ID
				}, sh.aiChatRow)
			})
		})
		ui.Show(liveBool(func() bool { return d.unread > 0 }), func() {
			ui.Text(live(func() string {
				return trf("%d of %d chats · %d could not be read", len(d.kept()), aiChatLimit(*sh.currentSettings()), d.unread)
			})).Tooltip(live(func() string { return trf("Their files were left as they are in %s", d.saver.dir) })).
				Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.Padding(4, 8), s.NoShrink(true))
		})
	})
}

func (sh *shell) aiChatRow(row aiListRow) {
	if row.chat == nil {
		ui.Text(row.head).Tooltip(row.name).Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.Padding(8, 8, 3), s.SingleLine(true))
		return
	}
	chat := row.chat
	line := ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(2), cockpitRadius(0), s.Hover(s.Background(s.Palette.SurfaceHover)))
	if row.on {
		line.Style(s.Background(s.Palette.Accent.Alpha(0.18)))
	}
	// There is nothing to do with a chat that has nothing in it.
	bare := row.empty && !row.drafted
	if !bare {
		line.PopoverMenu(safeEvent(func(m *ui.Menu) { sh.aiChatItems(m, chat) }))
	}
	line.Children(func() {
		open := navButtonBase().Label(row.name).OnClick(handler(func() { sh.showAIChat(chat) }))
		open.Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(8), s.Padding(7, 0, 7, 8), s.Justify(s.Start))
		open.Children(func() {
			color, state := row.mark()
			ui.Box().Style(s.Width(7), s.Height(7), s.NoShrink(true), cornerRadius(4), s.Background(color))
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Text(row.name).Style(s.SingleLine(true))
				agentMuted(state).Style(s.SingleLine(true))
			})
		})
		if bare {
			return
		}
		more := navButtonBase().Label(trf("More for %s", row.name))
		more.Style(s.Padding(5), s.Margin(0, 6, 0, 0), s.NoShrink(true), cockpitRadius(0), s.Hover(s.Background(s.Palette.SurfaceHover)))
		sh.aiChatMenu(chat, more)
	})
}

// --- the conversation ---

const (
	aiRowMine = iota
	aiRowText
	aiRowStep
	aiRowOffer
	aiRowSteps
)

// aiRow is a line of the conversation. It names an entry, and has what of it can
// still change.
type aiRow struct {
	kind, entry, call int
	done, failed      bool
	count             int
}

// aiRows are what a chat shows. Long runs of look-ups are folded into one line.
func (c *aiChat) rows(open map[int]bool) []aiRow {
	var rows []aiRow
	run := 0
	fold := func() {
		if run <= 3 {
			run = 0
			return
		}
		at := len(rows) - run
		steps := aiRow{kind: aiRowSteps, entry: rows[at].entry, call: rows[at].call, count: run, done: open[rows[at].entry]}
		if !steps.done {
			rows = rows[:at]
		}
		rows = slices.Insert(rows, at, steps)
		run = 0
	}
	for i, entry := range c.Entries {
		if entry.Text != "" {
			fold()
			kind := aiRowMine
			if entry.Assistant {
				kind = aiRowText
			}
			rows = append(rows, aiRow{kind: kind, entry: i})
		}
		for at, call := range entry.Calls {
			results := c.results
			if i+1 < len(c.Entries) {
				results = c.Entries[i+1].Results
			}
			found := slices.IndexFunc(results, func(result aichat.Result) bool { return result.ID == call.ID })
			row := aiRow{kind: aiRowStep, entry: i, call: at, done: found >= 0, failed: found >= 0 && results[found].Failed}
			if row.done && aiIsOffer(results[found]) {
				fold()
				row.kind = aiRowOffer
				rows = append(rows, row)
				continue
			}
			rows = append(rows, row)
			run++
		}
	}
	fold()
	if strings.TrimSpace(c.partial) != "" {
		// The row of the answer on its way is that of the entry it becomes, so that
		// it stays as it is, selection and all, when it ends.
		rows = append(rows, aiRow{kind: aiRowText, entry: len(c.Entries)})
	}
	return rows
}

func (sh *shell) aiConversation(chat *aiChat) {
	v := &sh.ai.view
	scroll := ui.NewScrollState()
	if len(chat.Entries) > 0 {
		scroll.ScrollTo(0, math.MaxFloat32)
	}
	following := true
	type mark struct {
		entries, written, state, results int
		y, end                           float32
	}
	ui.Watch(live(func() mark {
		return mark{len(chat.Entries), len(chat.partial), chat.state, len(chat.results), scroll.Y(), scroll.MaxY()}
	}), func(now, before mark) {
		// It follows the answer unless the user scrolled up to read; their own
		// question is always shown.
		if now.entries == 0 {
			return // a new chat is read from its top
		}
		switch {
		case now.entries > before.entries && !chat.Entries[now.entries-1].Assistant && chat.Entries[now.entries-1].Text != "":
			following = true
		case scroll.WheelingUp() || now.y < before.y && now.end >= before.end:
			following = false // at the first step up, or it would be pulled back
		case now.y > before.y && now.y >= now.end-aiNearEnd:
			following = true
		}
		// The words of an answer show a little after they came.
		grown := before
		if grown.y, grown.end = now.y, now.end; grown == now && !chat.busy() && time.Since(chat.Changed) > aiFollow {
			return
		}
		if following && now.y < now.end {
			scroll.ScrollTo(0, math.MaxFloat32)
		}
	})
	ui.ScrollView().TrackScroll(scroll).OnScroll(func(event ui.ScrollEvent) bool {
		following = following && event.DY >= 0
		return false
	}).Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.MinHeight(s.Percent(100)), s.Padding(14, 16), s.Gap(11), s.NoShrink(true)).Children(func() {
			ui.Show(liveBool(func() bool { return len(chat.Entries) == 0 }), func() { sh.aiBeginning(chat) })
			rows := func() []aiRow { trackUI(); return chat.rows(v.steps) }
			ui.Show(liveBool(func() bool { return !v.earlier && len(chat.rows(v.steps)) > aiRowsShown }), func() {
				ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center)).Children(func() {
					navButton(tr("Show what came before")).OnClick(handler(func() { v.earlier = true }))
				})
			})
			ui.Show(liveBool(func() bool { return chat.Since > 0 }), func() {
				mutedNote(tr("The model no longer sees the oldest part of this chat: it is too long for it.")).Style(s.Width(s.Fill))
			})
			ui.For(func() []aiRow {
				all := rows()
				if !v.earlier && len(all) > aiRowsShown {
					all = all[len(all)-aiRowsShown:]
				}
				return all
			}, func(row aiRow) [3]int {
				kind := row.kind
				if kind == aiRowOffer {
					kind = aiRowStep
				}
				return [3]int{row.entry, kind, row.call}
			}, func(row aiRow) { sh.aiRowView(chat, row) })
			ui.Show(liveBool(func() bool { return chat.state == aiQueued || chat.state == aiAnswering && chat.thinks }), func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Spinner().Style(s.Width(13), s.Height(13)).Label(tr("Working"))
					ui.Text(live(func() string {
						if chat.state == aiQueued {
							return tr("Waits until another chat has its answer…")
						}
						return tr("Thinking…")
					})).Style(smallText(1), s.TextColor(s.Palette.TextMuted))
				})
			})
			ui.DynamicOn(live(func() string { return chat.err }), func(text string) {
				if text != "" {
					sh.aiFailure(chat, text)
				}
			})
		})
	})
}

func (sh *shell) aiFailure(chat *aiChat, text string) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.Padding(10, 12), cockpitRadius(2), s.BorderWidth(1), s.BorderColor(s.Palette.Warning.Alpha(0.5)), s.Background(s.Palette.Warning.Alpha(0.07))).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Start)).Children(func() {
			ui.Icon(warningIcon).Style(s.FontSize(14), s.TextColor(s.Palette.Warning), s.NoShrink(true))
			ui.Text(text).Selectable().Style(s.Grow(1), s.MinWidth(0))
		})
		ui.Row().Style(s.Gap(8)).Children(func() {
			label := "Try again"
			if text == tr(string(errAICut)) || text == tr(string(errAIRounds)) {
				label = "Go on"
			}
			navButton(tr(label)).OnClick(handler(func() { sh.goOnAIChat(chat) }))
			navButton(tr("AI settings")).OnClick(handler(sh.openAISettings))
		})
	})
}

func (sh *shell) openAISettings() {
	if a := sh.activeApp(); a != nil {
		a.openSettings()
		a.openSettingsSection(settingsPageAI)
	}
}

func (sh *shell) aiAnswerView(chat *aiChat, at int) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
		text := sh.aiText(chat, at)
		text.Style(s.Width(s.Fill))
		ui.Show(liveBool(func() bool { return at < len(chat.Entries) && chat.Entries[at].Stopped }), func() {
			agentMuted(tr("Stopped here"))
		})
		ui.Show(liveBool(func() bool {
			return at < len(chat.Entries) && len(chat.Entries[at].Calls) == 0 && text.Revealed().Get()
		}), func() {
			bareIconButton("Copy the answer", "Copy the answer", copyIcon, func() {
				if a := sh.activeApp(); a != nil && at < len(chat.Entries) {
					a.notifyCopied(currentServices(), "text", chat.Entries[at].Text)
				}
			}).Style(s.AlignSelf(s.Start))
		})
	})
}

func (sh *shell) aiRowView(chat *aiChat, row aiRow) {
	if row.kind == aiRowText {
		sh.aiAnswerView(chat, row.entry)
		return
	}
	if row.entry >= len(chat.Entries) {
		return
	}
	entry := chat.Entries[row.entry]
	switch row.kind {
	case aiRowMine:
		ui.Column().Style(s.Width(s.Fill), s.Align(s.End), s.Gap(3)).Children(func() {
			ui.Text(entry.Text).Selectable().Style(s.Padding(8, 12), cockpitRadius(4), s.Background(s.Palette.Accent.Alpha(0.18)), s.MaxWidth(s.Percent(86)))
			if entry.SeenName != "" {
				agentMuted(trf("Looking at: %s", entry.SeenName)).Style(s.SingleLine(true), s.MaxWidth(s.Percent(86)))
			}
		})
	case aiRowSteps:
		icon := chevronRightIcon
		if row.done {
			icon = chevronDownIcon
		}
		button := navButtonBase().OnClick(handler(func() {
			if sh.ai.view.steps == nil {
				sh.ai.view.steps = map[int]bool{}
			}
			sh.ai.view.steps[row.entry] = !row.done
		}))
		button.Style(s.Align(s.Center), s.Gap(7), s.Padding(3, 4), s.AlignSelf(s.Start), cockpitRadius(0), s.Hover(s.Background(s.Palette.SurfaceHover))).Label(trf("Looked things up %d times", row.count))
		button.Children(func() {
			ui.Icon(icon).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			agentMuted(trf("Looked things up %d times", row.count))
		})
	case aiRowStep:
		call := entry.Calls[row.call]
		line := ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(1, 4))
		if row.failed {
			if at := row.entry + 1; at < len(chat.Entries) && row.call < len(chat.Entries[at].Results) {
				line.Tooltip(shorten(chat.Entries[at].Results[row.call].Text, 300))
			}
		}
		line.Children(func() {
			switch {
			case !row.done:
				ui.Spinner().Style(s.Width(12), s.Height(12)).Label(tr("Working"))
			case row.failed:
				ui.Icon(warningIcon).Style(s.FontSize(12), s.TextColor(s.Palette.Warning), s.NoShrink(true))
			default:
				ui.Icon(checkCircleIcon).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
			}
			agentMuted(joinWords(cmp.Or(tr(aiToolWords[call.Name]), call.Name), aiAbout(call))).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true))
		})
	case aiRowOffer:
		sh.aiOfferView(chat, entry.Calls[row.call])
	}
}

func joinWords(what, about string) string {
	if about == "" {
		return what
	}
	return what + " · " + about
}

func (sh *shell) aiOfferView(chat *aiChat, call aichat.Call) {
	words, about := cmp.Or(tr(aiToolWords[call.Name]), call.Name), aiAbout(call)
	if call.Name == aiOpenTool || call.Name == aiPanelTool {
		words, about = tr("Repository"), aiPlace(call) // it is not open yet
	}
	action := "Open"
	if strings.HasPrefix(call.Name, "prepare_") {
		action = "Fill in"
	}
	scope := ""
	if call.Name == aiServerChangeTool {
		if action, about = sh.aiServerOffer(call); action == "Enable" || action == "Disable" {
			scope = tr("Applies to all your repositories")
		}
	}
	if call.Name == aiFetchTool {
		action = "Fetch"
		about, scope = sh.aiFetchOffer(chat, call)
	}
	state := live(func() string { return chat.opened[call.ID] })
	ui.Column().Style(s.Width(s.Fill), s.Gap(5), s.Padding(8, 10, 8, 12), cockpitRadius(2), s.BorderWidth(1), s.BorderColor(s.Palette.Accent.Alpha(0.45))).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Text(words).Style(s.SingleLine(true))
				if about != "" {
					agentMuted(about).Tooltip(about).Style(s.SingleLine(true))
				}
				if scope != "" {
					agentMuted(scope)
				}
			})
			navButton(tr(action)).Label(tr(action) + ": " + joinWords(words, about)).Disabled(liveBool(func() bool { return state() == aiOpening })).
				OnClick(handler(func() { sh.openAIOffer(chat, call) }))
		})
		ui.DynamicOn(state, func(failure string) {
			if failure == aiFetched {
				ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
					ui.Icon(checkCircleIcon).Style(s.FontSize(12), s.TextColor(s.Palette.Success))
					agentMuted(tr("Fetched from the remotes"))
				})
			} else if failure != "" && failure != aiOpening {
				ui.Text(failure).Selectable().Style(smallText(1), s.TextColor(s.Palette.Warning), s.Width(s.Fill))
			}
		})
	})
}

// aiBeginning is an empty chat: what it is about, and where the questions go.
func (sh *shell) aiBeginning(chat *aiChat) {
	// What is missing has the room to itself, and stands in the middle of it.
	alone := s.Dynamic(func() s.Attr {
		if trackUI(); sh.aiHurdle(chat) == "" {
			return s.Justify(s.Start)
		}
		return s.Justify(s.Center)
	})
	ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.NoShrink(true), s.Align(s.Center), s.Gap(8), s.Padding(4, 0, 0), alone).Children(func() {
		ui.DynamicOn(live(func() string { return sh.aiHurdle(chat) }), func(hurdle string) {
			switch hurdle {
			case aiNoService:
				ui.Text(tr("Add a model first")).Style(s.FontWeight(s.Bold))
				mutedNote(tr("The chat uses your own API key or a model on this computer.")).Style(s.TextAlign(s.Center))
				mutedNote(tr("Read-only: nothing changes unless you press a button for it.")).Style(s.TextAlign(s.Center))
				navPrimaryButton(tr("Add service")).OnClick(handler(func() {
					sh.openAISettings()
					if a := sh.activeApp(); a != nil && len(a.settings.AIServices) == 0 {
						a.openAIService("")
					}
				}))
			case aiNoRoom:
				ui.Text(trf("You have %d chats, as many as are kept", len(sh.ai.kept()))).Style(s.FontWeight(s.Bold))
				mutedNote(tr("Delete one that you no longer need, or allow more in Settings > AI.")).Style(s.TextAlign(s.Center))
				ui.Row().Style(s.Gap(8)).Children(func() {
					ui.Show(liveBool(func() bool { return sh.ai.view.folded }), func() {
						navButton(tr("All chats")).Label(tr("Go to the list of chats")).OnClick(handler(func() { sh.foldAIChats(false) }))
					})
					navButton(tr("AI settings")).OnClick(handler(sh.openAISettings))
				})
			default:
				ui.Text(tr("What would you like to know?")).Style(s.FontWeight(s.Bold))
				sh.aiAboutSelect(chat)
				ui.DynamicOn(live(func() aiTarget { service, _, _, _ := aiModelFor(chat, *sh.currentSettings()); return service.target() }), func(service aiTarget) {
					text := trf("Your questions, and the code it reads for them, go to %s (%s).", service.Name, service.Host)
					if service.Local {
						text = trf("Your questions, and the code it reads for them, go to %s on this computer. Whether it passes them on depends on how it is set up.", service.Name)
					}
					mutedNote(text).Style(s.TextAlign(s.Center))
					if service.Exposed {
						ui.Text(tr("The connection is not encrypted: others on the network can read along.")).Style(smallText(1), s.TextColor(s.Palette.Warning), s.TextAlign(s.Center))
					}
				})
				mutedNote(tr("Read-only: nothing changes unless you press a button for it.")).Style(s.TextAlign(s.Center))
			}
		})
		// Questions to try are for when one can be sent.
		ui.Show(liveBool(func() bool { return sh.aiHurdle(chat) == "" }), func() {
			type guided struct {
				repo  string
				plain bool
			}
			ui.DynamicOn(live(func() guided { return guided{chat.Repo, aiTalksOnly(chat, *sh.currentSettings())} }), func(guided) { sh.aiGuide(chat) })
		})
	})
}

const (
	aiNoService = "service"
	aiNoRoom    = "room"
)

// aiHurdle is what keeps a chat from beginning, "" for nothing.
func (sh *shell) aiHurdle(chat *aiChat) string {
	settings := *sh.currentSettings()
	if _, _, _, ok := aiModelFor(chat, settings); !ok {
		return aiNoService
	}
	if len(chat.Entries) == 0 && sh.ai.full(settings) {
		return aiNoRoom
	}
	return ""
}

// aiOpenRepositories are the paths of the repositories that a chat can be about:
// the one in the folder panel, which may have no tab, and those of the tabs.
func (sh *shell) aiOpenRepositories() []string {
	var paths []string
	if w := sh.panelWindow(nil); w != nil {
		if t := w.panelTab(); t != nil && t.repository() && t.path() != "" {
			paths = append(paths, t.path())
		}
	}
	for _, t := range sh.allTabs() {
		if t.repository() && !t.isTerminals() && !t.app.editorOnlyWorkspace() && !slices.Contains(paths, t.path()) {
			paths = append(paths, t.path())
		}
	}
	return paths
}

// aiAboutSelect goes by what is open while the chat is still empty.
func (sh *shell) aiAboutSelect(chat *aiChat) {
	ui.DynamicOn(live(func() string { return strings.Join(sh.aiOpenRepositories(), "\n") }), func(string) { sh.aiAboutField(chat) })
}

func (sh *shell) aiAboutField(chat *aiChat) {
	type place struct{ path, name string }
	places := []place{{"", tr("General")}}
	for _, path := range sh.aiOpenRepositories() {
		places = append(places, place{path, repoName(path)})
	}
	if chat.Repo != "" && !slices.ContainsFunc(places, func(p place) bool { return p.path == chat.Repo }) {
		places = append(places, place{chat.Repo, repoName(chat.Repo)})
	}
	names := make([]string, len(places))
	for i, p := range places {
		names[i] = p.name
		if i > 0 && slices.ContainsFunc(places, func(other place) bool { return other != p && other.name == p.name }) {
			names[i] = p.path
		}
	}
	chosen := bindFunc(func() string {
		return names[max(slices.IndexFunc(places, func(p place) bool { return p.path == chat.Repo }), 0)]
	}, func(name string) {
		if at := slices.Index(names, name); at >= 0 && len(chat.Entries) == 0 {
			chat.Repo, chat.chosen = places[at].path, true
		}
	})
	ui.Row().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.MaxWidth(s.Percent(100)), s.Padding(4, 0, 0)).Children(func() {
		agentMuted(tr("About repo")).Style(s.SingleLine(true), s.NoShrink(true))
		recordedInput(selectField(chosen, names)).Label(tr("What the chat is about")).Style(s.Width(200), s.MinWidth(0))
	})
}

// --- the field ---

func (sh *shell) aiComposer(chat *aiChat) {
	d := &sh.ai
	send := func() {
		if sh.sendAIChat(chat, chat.draft) {
			chat.draft = ""
		}
	}
	ready := func() bool {
		return strings.TrimSpace(chat.draft) != "" && !chat.busy() && sh.aiHurdle(chat) == ""
	}
	ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Padding(10, 12, 12), s.Gap(8)).Children(func() {
		sh.aiClosedNote(chat)
		sh.aiModelNote(chat)
		ui.DynamicOn(live(func() int { return d.view.focus }), func(int) {
			field := textArea(bind(&chat.draft)).Placeholder(tr("Ask about your code, or this repository's history")).Lines(2, 8)
			field.OnTextKey(func(key ui.TextKey) bool {
				if key.Key != ui.KeyEnter || key.Mods&ui.Shift != 0 || field.Composing() {
					return false
				}
				handler(func() {
					chat.draft = key.Text()
					if ready() {
						send()
						key.SetText("")
					}
				})()
				return true
			})
			field.Label(tr("Your question")).Style(s.Width(s.Fill), s.NoShrink(true))
			field.Element.AutoFocus()
			d.view.field = field.Element
		})
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			sh.aiSeenChip(chat)
			ui.Box().Style(s.Grow(1))
			sh.aiModelSelect(chat)
			ui.Show(liveBool(chat.busy), func() {
				navButton(tr("Stop")).Label(tr("Stop the answer")).OnClick(handler(func() { sh.stopAIChat(chat) }))
			}, func() {
				navPrimaryButton(tr("Send")).Label(tr("Send the question")).Tooltip(tr("Enter sends, Shift+Enter begins a new line")).
					Disabled(liveBool(func() bool { return !ready() })).OnClick(handler(send))
			})
		})
	})
}

// aiClosedNote says that the chat's repository is not open, which its tools need.
func (sh *shell) aiClosedNote(chat *aiChat) {
	ui.Show(liveBool(func() bool { return chat.Repo != "" && !sh.aiRepoOpen(chat.Repo) }), func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Icon(warningIcon).Style(s.FontSize(13), s.TextColor(s.Palette.Warning), s.NoShrink(true))
			ui.Text(trf("%s is not open, so the model cannot look into it.", repoName(chat.Repo))).Style(smallText(1), s.Grow(1), s.MinWidth(0))
			navButton(tr("Open")).Label(trf("Open %s", repoName(chat.Repo))).OnClick(handler(func() {
				sh.request(func() { sh.openTabWithPolicy(chat.Repo, openGitOnly) })
			}))
		})
	})
}

// aiRepoOpen says that a tab or the folder panel has the repository of a chat. This
// is asked each time that something changes, so the disk is read only where the paths differ.
func (sh *shell) aiRepoOpen(repo string) bool {
	return slices.Contains(sh.aiOpenRepositories(), repo) || sh.tabForPath(repo, nil) != nil
}

// aiModelNote says that the model of a chat is gone, or that what was said with one
// service goes to another with the next question, also where only the address of
// the service was changed.
func (sh *shell) aiModelNote(chat *aiChat) {
	type state struct {
		gone       bool
		name, host string
	}
	ui.DynamicOn(live(func() state {
		service, _, ref, ok := aiModelFor(chat, *sh.currentSettings())
		if !ok {
			return state{gone: len(chat.Entries) > 0}
		}
		for _, entry := range slices.Backward(chat.Entries) {
			if entry.Assistant {
				before, _, _ := strings.Cut(entry.Model, "/")
				if now, _, _ := strings.Cut(ref, "/"); before != now || entry.Server != "" && entry.Server != aichat.Origin(service.Address) {
					return state{name: service.Name, host: service.host()}
				}
				break
			}
		}
		return state{}
	}), func(now state) {
		if now == (state{}) {
			return
		}
		text := trf("With your next question, this whole chat and the code in it go to %s (%s).", now.name, now.host)
		if now.gone {
			text = tr(string(errAINoModel)) + " " + tr("This whole chat and the code in it go to the one you choose.")
		}
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Icon(warningIcon).Style(s.FontSize(13), s.TextColor(s.Palette.Warning), s.NoShrink(true))
			ui.Text(text).Style(smallText(1), s.Grow(1), s.MinWidth(0))
			if now.gone {
				navButton(tr("AI settings")).OnClick(handler(sh.openAISettings))
			}
		})
	})
}

// aiSeenChip is what the user is looking at, which goes along with the question
// unless they turn it off.
func (sh *shell) aiSeenChip(chat *aiChat) {
	type seen struct {
		name string
		off  bool
	}
	ui.DynamicOn(live(func() seen { _, name := sh.aiLookingAt(chat, false); return seen{name, chat.Blind} }), func(now seen) {
		if now.name == "" {
			return
		}
		color, icon, tip := s.Palette.Accent, eyeIcon, tr("The model is told what you have on screen and selected. Press to leave it out.")
		if now.off {
			color, icon, tip = s.Palette.TextMuted, eyeOffIcon, tr("The model is not told what you have on screen, nor what earlier questions had of it. Its own answers and the files it read stay in the chat. Press to tell it.")
		}
		chip := navButtonBase().Label(trf("Looking at: %s", now.name)).Tooltip(tip).OnClick(handler(func() {
			chat.setBlind(!chat.Blind)
			sh.saveAIChat(chat)
		}))
		chip.Style(s.Align(s.Center), s.Gap(5), s.Padding(3, 9), cornerRadius(999), s.Shrink(1), s.MinWidth(0), s.MaxWidth(190), s.Background(color.Alpha(0.14)))
		chip.Children(func() {
			ui.Icon(icon).Style(s.FontSize(12), s.TextColor(color), s.NoShrink(true))
			ui.Text(now.name).Style(smallText(1), s.TextColor(color), s.SingleLine(true), s.MinWidth(0), s.Shrink(1))
		})
	})
}

func (sh *shell) aiModelSelect(chat *aiChat) {
	type choice struct {
		list string
		gone bool
	}
	ui.DynamicOn(live(func() choice {
		var all strings.Builder
		for _, service := range sh.currentSettings().AIServices {
			for _, model := range service.Models {
				fmt.Fprintf(&all, "%s\x00%s · %s\x01", aiModelRef(service.ID, model.ID), service.Name, model.title())
			}
		}
		_, _, _, ok := aiModelFor(chat, *sh.currentSettings())
		return choice{all.String(), !ok}
	}), func(now choice) {
		var refs, names []string
		for one := range strings.SplitSeq(strings.TrimSuffix(now.list, "\x01"), "\x01") {
			if ref, name, ok := strings.Cut(one, "\x00"); ok {
				if slices.Contains(names, name) {
					name += " (" + ref + ")"
				}
				refs, names = append(refs, ref), append(names, name)
			}
		}
		if len(refs) == 0 {
			return
		}
		if now.gone {
			refs, names = append([]string{""}, refs...), append([]string{tr("Choose a model")}, names...)
		}
		chosen := bindFunc(func() string {
			_, _, ref, _ := aiModelFor(chat, *sh.currentSettings())
			return names[max(slices.Index(refs, ref), 0)]
		}, func(name string) {
			if at := slices.Index(names, name); at >= 0 && refs[at] != "" && !chat.busy() {
				chat.Model = refs[at]
			}
		})
		recordedInput(selectField(chosen, names)).Label(tr("Model")).Tooltip(live(func() string { return chosen.Get() })).
			Disabled(liveBool(chat.busy)).Style(s.Width(168), s.Shrink(1), s.MinWidth(90), s.Height(30))
	})
}
