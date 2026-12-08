package app

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	pickerHeaderHeight   float32 = 60
	pickerFooterHeight   float32 = 32
	pickerContentWidth   float32 = 1200
	pickerSplitMinWidth  float32 = 780
	recentSearchHeight   float32 = 42
	recentHeaderHeight   float32 = 39
	recentFooterHeight   float32 = 36
	recentRowHeight      float32 = 74
	recentSplitRowHeight float32 = 86
	recentRowGap         float32 = 8
	recentListPadding    float32 = 10
	recentScrollbarGap   float32 = 8
)

func (a *app) welcomeView(topInset float32) {
	c := ui.Current()
	switch a.state {
	case stateCloning:
		a.cloneProgressView()
		return
	case stateLoading:
		a.loadingView()
		return
	}

	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	width, height := c.Size()
	all := filterRecentMode(a.recentRepositories, "", nil)
	anyHistory := len(all) > 0
	hasHistory := anyHistory && !a.settings.HomeRecentHidden
	split := hasHistory && !a.pickerStacked && width >= pickerSplitMinWidth
	a.visibleRecent = filterRecentMode(a.recentRepositories, a.recentFilter, nil)
	a.sortVisibleRecent()
	if !slices.Contains(a.visibleRecent, a.selectedRecent) {
		a.selectedRecent = -1
		if len(a.visibleRecent) > 0 {
			a.selectedRecent = a.visibleRecent[0]
		}
	}

	if hasHistory && len(a.visibleRecent) > 0 && (a.shellOverlayOpen == nil || !a.shellOverlayOpen()) {
		// TODO(mygo 1.0): c.OnWindowShortcut is gone: ui.Shortcut(mods, key, fn), for as long as the component is shown
		c.OnWindowShortcut(0, ui.KeyUp, func() { a.moveRecentSelection(-1) })
		c.OnWindowShortcut(0, ui.KeyDown, func() { a.moveRecentSelection(1) })
	}

	viewport := max(height-topInset-pickerHeaderHeight-pickerFooterHeight-2, 0)

	a.observeClicks(ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background))).Children(func() {
		a.homeBackgroundView()
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			a.pickerHeaderView(anyHistory, hasHistory, width >= pickerSplitMinWidth, split)
			ui.Divider()
			ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
				// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				switch {
				case !hasHistory:
					// TODO(mygo 1.0): .MinHeight(viewport) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(s.Width(s.Fill), s.MinHeight(viewport), s.Padding(24, 20), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						a.pickerLauncher(false, true)
					})
				case split:
					// TODO(mygo 1.0): .MinHeight(viewport) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
					ui.Row().Style(s.Width(s.Fill), s.MaxWidth(pickerContentWidth), s.AlignSelf(s.Center), s.MinHeight(viewport), s.Align(s.Stretch), s.Gap(40)).Padding(48, 20, 28).Children(func() {
						a.pickerLauncher(true, false)
						a.recentSectionView(len(all), true)
					})
				default:
					// TODO(mygo 1.0): .MinHeight(viewport) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
					ui.Column().Style(s.Width(s.Fill), s.MaxWidth(pickerContentWidth), s.AlignSelf(s.Center), s.MinHeight(viewport), s.Gap(28)).Padding(26, 30, 24).Children(func() {
						a.pickerLauncher(false, false)
						a.recentSectionView(len(all), false)
					})
				}
			})
			ui.Divider()
			a.pickerFooterView()
		})
	})
}

func (a *app) moveRecentSelection(delta int) { a.moveRecentSelectionFrom(delta, false) }

// moveRecentSelectionFrom chooses another repository. With fromRow, Up from the
// first one leaves the list for the filter and the sort buttons above it; from a
// field the keys only walk the list.
func (a *app) moveRecentSelectionFrom(delta int, fromRow bool) {
	current := slices.Index(a.visibleRecent, a.selectedRecent)
	if fromRow && current <= 0 && delta < 0 && a.homeRowStop >= 0 && a.homeRowStop < len(a.buttons) {
		// Up from the first repository goes on to the filter and the sort buttons.
		a.buttonVertical(a.homeRowStop, -1)
		return
	}
	next := min(max(current+delta, 0), len(a.visibleRecent)-1)
	a.selectedRecent = a.visibleRecent[next]
	a.revealRecent = true
}

func (a *app) pickerHeaderView(anyHistory, hasHistory, wide, split bool) {
	c := ui.Current()
	theme := c.Theme()
	header := ui.Row().Style(s.Width(s.Fill), s.Height(pickerHeaderHeight), s.NoShrink(true), s.Padding(0, 20), s.Align(s.Center), s.Gap(10))
	// The header is the page's toolbar: Up with nothing above straight on
	// goes to its buttons, as on a repository's pages (toolbarAbove).
	if r := header.LayoutBounds(); r.W > 0 {
		if a.keyboardRects == nil {
			a.keyboardRects = map[string]ui.Rect{}
		}
		a.keyboardRects["toolbar"] = r
	}
	header.Children(func() {
		// The icon already sits at the left of the tab bar above, which is also
		// the Home button, so the header carries the name alone.
		ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Text(appName).Style(s.FontSize(18), s.FontWeight(s.Bold), s.SingleLine(true))
			ui.Text(tr("A native Git client, built on Lazygit")).
				Style(s.FontSize(theme.FontSize-2), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
		})
		// TODO(mygo 1.0): .Background(a.homePanel(s.Palette.Background)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Align(s.Center), s.Gap(2), s.Padding(2), s.Background(a.homePanel(s.Palette.
			Background)), s.BorderWidth(1), s.BorderColor(s.Palette.
			Border), s.Radius(7)).Children(func() {
			a.pickerLayoutButton("Side-by-side layout", splitIcon, false, hasHistory && wide, split)
			a.pickerLayoutButton("Stacked layout", splitBelowIcon, true, hasHistory, !split && hasHistory)
		})
		if anyHistory {
			a.recentToggleButton()
		}
		themeButton := navButtonBase().Style(s.Width(32), s.Height(32), s.Radius(6), s.Align(s.Center), s.Justify(s.Center), s.TextColor(s.Palette.TextMuted))
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if themeButton.Hovered() {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			themeButton.Background(s.Palette.SurfaceHover)
		}
		a.themeMenuButton(themeButton)
		flatIconButton("Keyboard shortcuts", "Keyboard shortcuts (F1)", keyboardIcon, 16, 8, false, a.openKeybindings)
		flatIconButton("Settings", "Settings (Ctrl+,)", settingsIcon, 16, 8, false, a.openSettings)
	})
}

// recentToggleButton shows or hides the recent list, so a Home image can be
// seen whole. The choice is a saved setting, also offered in Appearance.
func (a *app) recentToggleButton() {
	label, icon := "Hide recent repositories", eyeOffIcon
	if a.settings.HomeRecentHidden {
		label, icon = "Show recent repositories", eyeIcon
	}
	flatIconButton(label, label, icon, 16, 8, false, func() {
		a.settings.HomeRecentHidden = !a.settings.HomeRecentHidden
		a.saveSettings()
	})
}

func (a *app) pickerLayoutButton(label string, icon *ui.SVG, stacked, enabled, selected bool) {
	// TODO(mygo 1.0): navButtonBase no longer takes a context: give the key to the element it makes with .Key
	button := navButtonBase().Label(tr(label)).Tooltip(tr(label)).
		Disabled(!enabled).Selected(selected).Style(s.Width(24), s.Height(22), s.Radius(5), s.Align(s.Center), s.Justify(s.Center))
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	switch {
	case selected:
		// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		button.Background(s.Palette.Accent.Alpha(0.16)).TextColor(s.Palette.Accent)
	case enabled && button.Hovered():
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		button.Background(s.Palette.SurfaceHover)
	}
	button.Children(func() { ui.Icon(icon).Style(s.FontSize(14)) })
	button.OnClick(func() { a.pickerStacked = stacked })
}

func (a *app) pickerFooterView() {
	ui.Row().Style(s.Width(s.Fill), s.Height(pickerFooterHeight), s.NoShrink(true), s.Padding(0, 20), s.Align(s.Center), s.Gap(10)).Children(func() {
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Justify(s.Start)).Children(func() {
			navButtonBase().Label(tr("Git hosting settings")).Tooltip(tr("Create, edit and load named Git hosting settings")).
				Style(s.Height(26), s.Padding(0, 7), s.Align(s.Center), s.TextColor(s.Palette.TextMuted)).
				Children(func() { ui.Icon(gitIcon).Style(s.FontSize(15)) }).OnClick(a.openHostingAccess)
		})
		navButtonBase().Label(tr("Keyboard shortcuts")).Style(s.Height(26), s.Padding(0, 6), s.Align(s.Center), s.Gap(7), s.TextColor(s.Palette.
			TextMuted)).Children(func() {
			ui.Icon(keyboardIcon).Style(s.FontSize(12))
			pickerKeyHint("F1")
			ui.Text(tr("Keyboard shortcuts")).Style(s.FontSize(11), s.SingleLine(true))
		}).OnClick(a.openKeybindings)
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Justify(s.End)).Children(func() {
			hint := ui.Text("lazygitGo <path>").Style(s.FontSize(11), s.SingleLine(true), s.TextColor(s.Palette.TextMuted))
			a.terminalLaunchTooltip(hint)
		})
	})
}

// terminalCardGrace is how long the terminal card stays after the pointer
// leaves its hint and the card, for the way across between them.
const terminalCardGrace = 300 * time.Millisecond

// terminalLaunchTooltip explains opening a path from the terminal. The commands
// sit in monospace badges so they read as something to type, apart from the
// sentences around them. On macOS, where the app installs the command itself,
// its title row carries a button that installs it in one click, so the card
// is a hover popover the pointer can enter rather than a tooltip.
func (a *app) terminalLaunchTooltip(anchor ui.Element) {
	c := ui.Current()
	theme := c.Theme()
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	switch {
	case anchor.Hovered() || a.terminalCardHover:
		a.terminalCardLeft = time.Time{}
		if !a.terminalCard {
			a.terminalCard, a.terminalCardChecked = true, false
		}
	case a.terminalCard && a.terminalCardLeft.IsZero():
		a.terminalCardLeft = time.Now()
		if update := a.update; update != nil {
			time.AfterFunc(terminalCardGrace, func() { update(func() {}) })
		}
	case a.terminalCard && time.Since(a.terminalCardLeft) >= terminalCardGrace:
		a.terminalCard, a.terminalCardHover = false, false
	}
	if !a.terminalCard {
		return
	}
	installable := cliCommandSupported() && a.installTerminalCommand != nil
	if installable && !a.terminalCardChecked {
		a.terminalCardHere, a.terminalCardChecked = cliCommandPointsHere(), true
	}
	// TODO(mygo 1.0): ui.PopoverBase takes a signal in 1.0, not a pointer: keep a.terminalCard in a *ui.Signal and pass it
	panel := ui.PopoverBase(anchor, &a.terminalCard, func(tip ui.Element) {
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		tip.Padding(10, 12).Radius(theme.Radius+2).Background(s.Palette.Surface).Border(1, s.Palette.Border).
			Shadow(0, 2, 10, 0, s.RGBA(0, 0, 0, 0.25)).Margin(2, 0, 2, 0).
			Children(func() {
				ui.Column().Style(s.Gap(8)).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
						ui.Icon(terminalIcon).Style(s.FontSize(14), s.TextColor(s.Palette.Accent))
						ui.Text(tr("Open a repository or folder from the terminal")).Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.Text), s.Grow(1))
						if installable {
							a.terminalInstallButton()
						}
					})
					ui.Column().Style(s.Gap(5)).Children(func() {
						for _, command := range []string{"lazygitGo .", "lazygitGo ~/work/project", "lazygitGo ssh://user@host/path"} {
							// TODO(mygo 1.0): .Background(s.Palette.Accent.Alpha(0.12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Border(s.Palette.Accent.Alpha(0.3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Box().Style(s.Padding(3, 8), s.Radius(theme.Radius), s.Background(s.Palette.
								Accent.Alpha(0.12)), s.BorderWidth(1), s.BorderColor(s.Palette.
								Accent.Alpha(0.3))).Children(func() {
								// TODO(mygo 1.0): .Font(a.settings.BufferFont) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(command).Style(s.Font(a.settings.BufferFont), s.FontSize(theme.FontSize-1), s.TextColor(s.Palette.
									Text), s.SingleLine(true))
							})
						}
					})
					ui.Text(tr("If the app is already running, the path opens in a new tab.")).
						Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
				})
			})
	})
	a.terminalCardHover = panel.Valid() && panel.Hovered()
}

// terminalInstallButton installs the terminal command in one click. Once it
// is installed for this app, it shows so with a check, and a click installs
// it again, as after the link was changed by hand.
func (a *app) terminalInstallButton() {
	c := ui.Current()
	theme := c.Theme()
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch {
	case a.terminalInstalling:
		flatIconButton("Installing the terminal command", "Installing the terminal command", downloadIcon, 14, 4, true, func() {})
	case a.terminalCardHere:
		button := navButtonBase().Style(s.Padding(4), s.Radius(theme.Radius))
		button.Label(tr("Reinstall the lazygitGo terminal command")).
			Tooltip(tr("The terminal command is installed. Click to reinstall it."))
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if button.Hovered() {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			button.Background(s.Palette.SurfaceHover)
		}
		button.Children(func() {
			ui.Icon(checkCircleIcon).Style(s.FontSize(14), s.TextColor(s.Palette.Success))
		})
		button.OnClick(func() {
			a.installTerminalCommand()
		})
	default:
		// The arrow bobs into its tray to draw the eye to the one thing
		// left to do here.
		button := navButtonBase().Style(s.Padding(4), s.Radius(theme.Radius))
		button.Label(tr("Install the lazygitGo terminal command")).
			Tooltip(tr("Link lazygitGo into /usr/local/bin so lazygitGo . opens a folder from a terminal"))
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if button.Hovered() {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			button.Background(s.Palette.SurfaceHover)
		}
		button.Children(func() { bobbingDownloadIcon(14, s.Palette.Accent) })
		button.OnClick(func() {
			a.installTerminalCommand()
		})
	}
}

// bobbingDownloadIcon draws downloadIcon's arrow moving gently up and down
// over its still tray, once every 1.2 seconds. Where the system asks for less
// motion, the arrow keeps still.
func bobbingDownloadIcon(size float32, color s.Color) ui.Element {
	return ui.Box().Style(s.Width(size), s.Height(size), s.NoShrink(true)).Draw(func(p *ui.Painter, r ui.Rect) {
		// downloadIcon's 16-unit box, scaled to the icon's size.
		unit := r.W / 16
		at := func(x, y float32) (float32, float32) { return r.X + x*unit, r.Y + y*unit }
		var dy float32
		if !p.Preferences().ReduceMotion {
			const period = 1200
			phase := float64(p.Now().UnixMilli()%period) / period
			dy = float32(math.Sin(2*math.Pi*phase)) * 1.3
			// A slow wave: 30 frames a second is smooth enough and spares
			// the display's full rate.
			p.AnimationFrameRate(30)
		}
		width := 1.5 * unit
		var arrow ui.Path
		arrow.MoveTo(at(8, 2.6+dy)).LineTo(at(8, 9.8+dy))
		arrow.MoveTo(at(4.8, 6.7+dy)).LineTo(at(8, 9.8+dy)).LineTo(at(11.2, 6.7+dy))
		p.StrokePath(&arrow, width, color)
		// x and y scale downloadIcon's units for the four numbers QuadTo
		// takes.
		x := func(v float32) float32 { return r.X + v*unit }
		y := func(v float32) float32 { return r.Y + v*unit }
		var tray ui.Path
		tray.MoveTo(at(2.9, 11.4)).LineTo(at(2.9, 12.7)).QuadTo(x(2.9), y(13.8), x(4), y(13.8)).
			LineTo(at(12, 13.8)).QuadTo(x(13.1), y(13.8), x(13.1), y(12.7)).LineTo(at(13.1, 11.4))
		p.StrokePath(&tray, width, color)
	})
}

func pickerKeyHint(key string) {
	ui.Box().Style(s.Padding(1, 4), s.Align(s.Center), s.Justify(s.Center), s.Radius(4), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() {
		ui.Text(key).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
	})
}

func (a *app) pickerLauncher(split, empty bool) {
	launcher := ui.Column().Key("workspace-launcher").Style(s.Gap(22), s.Width(s.Fill))
	align := s.Center
	titleSize := float32(30)
	switch {
	case split:
		// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .AlignSelf is an attribute now: put s.AlignSelf(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Shrink is an attribute now: put s.Shrink(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
		launcher.Width(310).Shrink(0).AlignSelf(s.Start).Padding(6, 0, 0).Gap(25)
		align = s.Start
	case empty:
		// TODO(mygo 1.0): .MaxWidth is an attribute now: put s.MaxWidth(…) in the element's Style, given a signal or a function of the state
		launcher.MaxWidth(650)
		titleSize = 36
	}
	launcher.Children(func() {
		ui.Column().Style(s.Align(align), s.Gap(8)).Children(func() {
			ui.Text(strings.ToUpper(tr("Workspace"))).Style(s.FontSize(10), s.LetterSpacing(1.5), s.FontWeight(s.Bold), s.TextColor(s.Palette.
				TextMuted))
			ui.Text(tr("Open a workspace")).Style(s.FontSize(titleSize), s.FontWeight(s.Bold))
			ui.Text(tr("Pick up where you left off, or start something new.")).
				Style(s.FontSize(14), s.TextAlign(align), s.TextColor(s.Palette.TextMuted))
		})
		a.pickerPathView(split)
		switch {
		case a.state == stateError:
			a.pickerErrorView()
		case a.offerInitPath != "":
			a.initPromptView()
		}
		if split {
			ui.Divider()
		}
		a.pickerActionsView(split)
	})
}

func (a *app) pickerPathView(split bool) {
	c := ui.Current()
	theme := c.Theme()
	label, placeholder := "Folder path", "/path/to/folder"
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	width, _ := c.Size()
	stack := split || width < 480
	ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
		ui.Text(tr(label)).Style(s.AlignSelf(s.Start), s.FontSize(12), s.FontWeight(s.Bold)).
			OnClick(func() { a.pickerPathFocus.Focus() })
		fields := ui.Row
		if stack {
			fields = ui.Column
		}
		fields().FillWidth().Gap(10).Children(func() {
			// TODO(mygo 1.0): .Background(a.homePanel(s.Palette.Surface)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			bar := ui.Row().Key("workspace-path-field").Style(s.Height(44), s.Padding(0, 13), s.Align(s.Center), s.Gap(10), s.Background(a.homePanel(s.Palette.
				Surface)), s.BorderWidth(1), s.BorderColor(s.Palette.
				Border), s.Radius(8))
			if stack {
				// TODO(mygo 1.0): .FillWidth is an attribute now: put s.Width(s.Fill) in the element's Style, given a signal or a function of the state
				bar.FillWidth()
			} else {
				// TODO(mygo 1.0): .MinWidth is an attribute now: put s.MinWidth(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Grow is an attribute now: put s.Grow(…) in the element's Style, given a signal or a function of the state
				bar.Grow(1).MinWidth(0)
			}
			bar.Children(func() {
				ui.Icon(folderIcon).Style(s.FontSize(16), s.TextColor(s.Palette.TextMuted))
				// TODO(mygo 1.0): ui.TextInputBase takes a signal in 1.0, not a pointer: keep a.path in a *ui.Signal and pass it
				// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
				recordedInput(ui.TextInputBase(&a.path).Key("workspace-path")).
					Label(tr(label)).Placeholder(tr(placeholder)).Bind(&a.pickerPathFocus).AutoFocus().
					Style(s.Grow(1), s.MinWidth(0), s.Height(38)).OnSubmit(a.openFromPicker)
			})
			// A solid accent fill is harsh (saturated orange on white, bright blue
			// on dark), so the button is a tint of the accent with a matching
			// outline. On dark the tint is stronger: a faint one sinks into the
			// panel, and this is the page's main action.
			fill, line, hover := float32(0.14), float32(0.5), float32(0.24)
			if theme.Dark {
				fill, line, hover = 0.30, 0.75, 0.42
			}
			// TODO(mygo 1.0): navButton no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): .Background(s.Palette.Accent.Alpha(fill)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(s.Palette.Accent.Alpha(line)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			browse := navButton("").
				Style(s.Background(s.Palette.Accent.Alpha(fill)), s.BorderWidth(1), s.BorderColor(s.Palette.Accent.Alpha(line)))
			// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Center is an attribute now: put s.Align(s.Center), s.Justify(s.Center) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
			browse.Label(tr("Browse folder")).Tooltip(tr("Choose a folder — it opens once you pick it")).
				Height(44).Padding(0, 18).Radius(8).Center().Gap(9)
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			if browse.Hovered() {
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				browse.Background(s.Palette.Accent.Alpha(hover))
			}
			if stack {
				// TODO(mygo 1.0): .FillWidth is an attribute now: put s.Width(s.Fill) in the element's Style, given a signal or a function of the state
				browse.FillWidth()
			} else {
				// TODO(mygo 1.0): .MinWidth is an attribute now: put s.MinWidth(…) in the element's Style, given a signal or a function of the state
				browse.MinWidth(162)
			}
			browse.Children(func() {
				icon := ui.Icon(folderIcon).Style(s.FontSize(16))
				text := ui.Text(tr("Browse folder")).Style(s.FontWeight(s.Bold), s.SingleLine(true))
				// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
				icon.TextColor(s.Palette.Accent)
				// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
				text.TextColor(s.Palette.Text)
			}).OnClick(a.browse)
		})
		ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
			pickerKeyHint("↵")
			ui.Text(tr("Enter opens the path")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		})
	})
}

func (a *app) pickerActionsView(split bool) {
	layout := ui.Row
	if split {
		layout = ui.Column
	}
	actions := layout().Gap(8)
	if !split {
		actions.AlignSelf(s.Center).Justify(s.Center).Wrap()
	}
	actions.Children(func() {
		pickerAction("Clone repository", "From a remote Git URL", downloadIcon, split, a.openCloneForm)
		pickerAction("Open SSH", "Connect to a remote workspace", remotesIcon, split, a.openSSHWorkspacePicker)
		if a.openOverviewTab != nil {
			pickerAction("Overview", "View your repositories together", workspaceOverviewIcon, split, a.openOverviewPicker)
		}
	})
}

func pickerAction(label, description string, icon *ui.SVG, split bool, run func()) {
	// TODO(mygo 1.0): navButtonBase no longer takes a context: give the key to the element it makes with .Key
	button := navButtonBase().Label(tr(label)).Tooltip(tr(description)).
		Style(s.Align(s.Center), s.Padding(0, 12), s.Gap(12), s.Radius(8))
	if split {
		// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .FillWidth is an attribute now: put s.Width(s.Fill) in the element's Style, given a signal or a function of the state
		button.FillWidth().Height(50)
	} else {
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
		button.Height(38).Border(1, s.Palette.Border)
	}
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if button.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		button.Background(s.Palette.SurfaceHover)
	}
	button.Children(func() {
		ui.Icon(icon).Style(s.FontSize(16), s.TextColor(s.Palette.Accent))
		if split {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Text(tr(label)).Style(s.FontSize(14), s.SingleLine(true))
				ui.Text(tr(description)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
			})
			ui.Icon(chevronRightIcon).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
		} else {
			ui.Text(tr(label)).Style(s.FontSize(14), s.SingleLine(true))
		}
	}).OnClick(run)
}

func (a *app) recentSectionView(total int, split bool) {
	c := ui.Current()
	theme := c.Theme()
	// TODO(mygo 1.0): c.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
	services := c.Services()
	title, searchLabel, noMatches := "Recent folders", "Search recent folders", "No folders match your search"
	columnLabel, singular, plural := "Folder", "%d folder", "%d folders"
	actionWidth := float32(84)
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	width, _ := c.Size()
	showTime := width >= 490
	rowHeight := recentRowHeight
	gap := float32(12)
	section := ui.Column().Key("workspace-recent").Style(s.Grow(1), s.MinWidth(0))
	if split {
		rowHeight = recentSplitRowHeight
		gap = 20
	} else {
		// TODO(mygo 1.0): .FillWidth is an attribute now: put s.Width(s.Fill) in the element's Style, given a signal or a function of the state
		section.FillWidth()
	}
	// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
	section.Gap(gap).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Grow(1)).Children(func() {
				ui.Text(tr(title)).Style(s.FontSize(20), s.FontWeight(s.Bold))
				ui.Text(strconv.Itoa(total)).Style(s.FontSize(theme.FontSize-1), s.TextColor(s.Palette.TextMuted))
			})
			// TODO(mygo 1.0): ui.SearchField takes a signal in 1.0, not a pointer: keep a.recentFilter in a *ui.Signal and pass it
			filter := recordedInput(ui.SearchField(&a.recentFilter).Key("recent-filter"))
			// Down chooses among the matching repositories, as it always
			// has; Up leaves the filter for the header's buttons.
			if stop := a.lastRecorded; stop >= 0 {
				a.onElementShortcut(filter, 0, ui.KeyUp, shortcut("home/filter-up", "Up", tr("Move up out of the filter")), func() {
					a.buttonVertical(stop, -1)
				})
			}
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .FontSize is an attribute now: put s.FontSize(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .MaxWidthPercent is an attribute now: put s.MaxWidth(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
			filter.
				Label(tr(searchLabel)).Placeholder(tr("Filter by name or path")).
				Width(234).MaxWidthPercent(100).Height(recentSearchHeight).FontSize(theme.FontSize).Radius(8).
				Background(a.homePanel(s.Palette.Surface)).
				OnSubmit(func() {
					if a.selectedRecent >= 0 {
						a.openRecent(a.recentRepositories[a.selectedRecent].Path)
					}
				})
		})

		// TODO(mygo 1.0): .Background(a.homePanel(s.Palette.Surface)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.Background(a.homePanel(s.Palette.Surface)), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(12), s.Overflow(s.Clip)).Children(func() {
			// TODO(mygo 1.0): .Background(a.homePanel(s.Palette.SurfaceHover)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(s.Width(s.Fill), s.Height(recentHeaderHeight), s.Padding(0, 16+recentListPadding+recentScrollbarGap, 0, 16+recentListPadding), s.Align(s.Center), s.Background(a.homePanel(s.Palette.
				SurfaceHover)), s.Gap(8)).Children(func() {
				a.recentSortHeader(columnLabel, true, 0)
				if showTime {
					a.recentSortHeader("Last opened", false, recentTimeWidth)
				}
				ui.Box().Style(s.Width(actionWidth))
			})
			ui.Divider()
			minRowsHeight := 2*rowHeight + recentRowGap + 2*recentListPadding
			// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			switch {
			case len(a.visibleRecent) == 0:
				// TODO(mygo 1.0): .MinHeight(minRowsHeight) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(a.homePanel(s.Palette.Background)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(minRowsHeight), s.Background(a.homePanel(s.Palette.
					Background)), s.Align(s.Center), s.Justify(s.Center), s.Gap(7), s.Padding(26)).Children(func() {
					ui.Icon(searchIcon).Style(s.FontSize(20), s.TextColor(s.Palette.TextMuted))
					ui.Text(tr(noMatches)).Style(s.FontWeight(s.Bold))
					ui.Text(tr("Try a different name or path.")).Style(s.TextColor(s.Palette.TextMuted))
				})
			default:
				// TODO(mygo 1.0): .MinHeight(minRowsHeight) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(a.homePanel(s.Palette.Background)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				list := ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.Basis(0), s.MinHeight(minRowsHeight), s.Background(a.homePanel(s.Palette.
					Background))).KeepScrollbars(true).Label(tr(title))
				// The chosen row is the list's one stop; for the arrows it
				// stands for the whole list (recentRowView).
				a.homeListRect = list.LayoutBounds()
				list.Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Padding(recentListPadding, recentListPadding+recentScrollbarGap, recentListPadding, recentListPadding), s.Gap(recentRowGap)).Children(func() {
						for _, i := range a.visibleRecent {
							a.recentRowView(i, rowHeight, showTime, services)
						}
					})
				})
			}
			ui.Divider()
			ui.Row().Style(s.Width(s.Fill), s.Height(recentFooterHeight), s.Padding(0, 16), s.Align(s.Center), s.Gap(8)).Children(func() {
				count := len(a.visibleRecent)
				countLabel := plural
				if count == 1 {
					countLabel = singular
				}
				ui.Text(trf(countLabel, count)).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.FontSize(theme.FontSize-1), s.TextColor(s.Palette.
					TextMuted))
			})
		})
	})
}

// TODO(mygo 1.0): ui.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
func (a *app) recentRowView(i int, height float32, showTime bool, services ui.Services) {
	c := ui.Current()
	theme := c.Theme()
	repo := a.recentRepositories[i]
	selected := a.selectedRecent == i
	// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
	c.Key(fmt.Sprintf("recent:%t:%s", repo.EditorOnly, repo.Path))
	// TODO(mygo 1.0): .Background(a.homePanel(s.Palette.Surface)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	row := ui.Row().Style(s.Width(s.Fill), s.Height(height), s.Align(s.Stretch), s.Background(a.homePanel(s.Palette.
		Surface)), s.BorderWidth(1), s.BorderColor(s.Palette.
		Border), s.Radius(8), s.Overflow(s.Clip)).
		Focusable().Role(ui.RoleButton).Label(trf("Open %s", repo.Path)).FocusRing(true).AccessSelected(selected)
	stop := -1
	if selected {
		// The list is one stop: the chosen repository. Up and Down choose
		// another; Right goes on to its actions, Left back to the page's left side.
		recordedInput(row)
		stop = a.lastRecorded
		a.homeRowStop = stop
		if stop >= 0 && a.homeListRect.W > 0 {
			a.buttonArea[stop] = a.homeListRect
		}
		if stop >= 0 {
			a.onElementShortcut(row, 0, ui.KeyUp, shortcut("home/recent-up", "Up", tr("Choose the repository above")), func() { a.moveRecentSelectionFrom(-1, true) })
			a.onElementShortcut(row, 0, ui.KeyDown, shortcut("home/recent-down", "Down", tr("Choose the repository below")), func() { a.moveRecentSelection(1) })
			a.onElementShortcut(row, 0, ui.KeyRight, shortcut("home/recent-actions", "Right", tr("Move to the repository's actions")), func() {
				// The last frame's record, whole: this frame draws the
				// row's actions after the row asks for its keys.
				if to, ok := a.buttonEnterPrev[stop]; ok {
					a.focusButton(to, 1)
				} else if to, ok := a.buttonEnter[stop]; ok {
					a.focusButton(to, 1)
				}
			})
			a.onElementShortcut(row, 0, ui.KeyLeft, shortcut("home/recent-left", "Left", tr("Move to the left side of the page")), func() { a.buttonMove(stop, -1) })
		}
	}
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	switch {
	case selected:
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Background(a.homePanel(s.Palette.Accent.Alpha(0.12).Over(theme.Surface)))
		if a.revealRecent {
			// TODO(mygo 1.0): .ScrollIntoView takes ui.ScrollIntoViewOptions{Align: …} in 1.0 (zero: as little as shows it) and returns nothing
			row.ScrollIntoView()
			if !c.FocusTakesText() {
				// TODO(mygo 1.0): .Focus() gives the focus once and returns nothing in 1.0 (called every frame, it kept it): in a view, .AutoFocus(); from a handler, el.Focus()
				row.Focus()
			}
			a.revealRecent = false
		}
	case row.Hovered():
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Background(a.homePanel(s.Palette.SurfaceHover))
	}
	// Enter and Space open the repository only while the row itself has the
	// focus. On one of its action buttons they belong to that button: More
	// actions opens its menu, it does not open the repository. The row asks for
	// the keys only when no button inside it holds the focus.
	if a.recentRowHandles == nil {
		// TODO(mygo 1.0): ui.Handle is gone: an ui.Element lasts as long as the element; keep it with .Ref(&el)
		a.recentRowHandles = map[string]*ui.Handle{}
	}
	selfHandle := a.recentRowHandles[repo.Path]
	if selfHandle == nil {
		selfHandle = &ui.Handle{}
		a.recentRowHandles[repo.Path] = selfHandle
	}
	// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
	row.Bind(selfHandle)
	if !selfHandle.FocusWithin() || selfHandle.Focused() {
		row.OnShortcut(0, ui.KeyEnter, func() { a.openRecent(repo.Path) }).
			OnShortcut(0, ui.KeySpace, func() { a.openRecent(repo.Path) })
	}
	row.Children(func() {
		marker := ui.Box().Style(s.Width(3))
		if selected {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			marker.Background(s.Palette.Accent)
		}
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Padding(0, 16, 0, 13), s.Gap(8)).Children(func() {
			// TODO(mygo 1.0): .Background(s.Palette.Accent.Alpha(0.14)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(s.Width(35), s.Height(35), s.NoShrink(true), s.Radius(9), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.
				Accent.Alpha(0.14))).Children(func() {
				ui.Icon(folderIcon).Style(s.FontSize(16), s.TextColor(s.Palette.Accent))
			})
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2), s.Padding(0, 0, 0, 4)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(6), s.MinWidth(0)).Children(func() {
					title := ui.Text(repo.displayName()).Style(s.FontSize(14), s.FontWeight(s.Bold), s.SingleLine(true))
					if repo.renamed() {
						title.Tooltip(repo.Path)
					}
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if repo.Pinned {
						ui.Icon(pinIcon).Style(s.FontSize(12), s.TextColor(s.Palette.Accent), s.NoShrink(true)).
							Label(tr("Pinned")).Tooltip(tr("Pinned to the top"))
					}
				})
				ui.Text(repo.Path).Style(s.FontSize(theme.FontSize-1), s.TextColor(s.Palette.TextMuted), s.SingleLine(true)).Tooltip(repo.Path)
				identity := strings.TrimSpace(repo.Branch)
				if identity == "(no branch)" {
					identity = ""
				}
				if repo.Worktree {
					if identity == "" {
						identity = strings.TrimSpace(repo.WorktreeName)
					}
					if identity == "" {
						identity = tr("Worktree")
					} else {
						identity = tr("Worktree") + " · " + identity
					}
				}
				if repo.EditorOnly {
					a.noGitBadge()
				}
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if !repo.EditorOnly && identity != "" {
					ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
						a.branchBadge(identity, repo.Worktree)
						if ownerPath := strings.TrimSpace(repo.RepositoryPath); repo.Worktree && ownerPath != "" {
							ui.Text(tr("Main worktree")+" · "+repoName(ownerPath)).
								Style(s.MinWidth(0), s.SingleLine(true), s.FontSize(theme.FontSize-1), s.TextColor(s.Palette.TextMuted)).
								Tooltip(tr("Main worktree") + ": " + ownerPath)
						}
					})
				}
			})
			if showTime {
				ui.Text(relTime(repo.LastOpened)).Style(s.Width(recentTimeWidth), s.NoShrink(true), s.SingleLine(true), s.FontSize(theme.FontSize-1), s.TextColor(s.Palette.
					TextMuted))
			}
			if !selected {
				a.buttonSuppress++
			}
			before := len(a.buttons)
			if selected {
				// Up and Down on the chosen repository's actions choose the
				// repository above or below, as on the row.
				a.buttonVerticalHook = func(dir float32) {
					a.revealRecent = true
					a.moveRecentSelectionFrom(int(dir), true)
				}
			}
			a.recentRowActions(repo, services)
			a.buttonVerticalHook = nil
			if !selected {
				a.buttonSuppress--
			} else if stop >= 0 && len(a.buttons) > before {
				a.buttonEnter[stop], a.buttonReturn[before] = before, stop
			}
		})
	}).OnClick(func() {
		a.selectedRecent = i
		a.openRecent(repo.Path)
	}).PopoverMenu(func(m *ui.Menu) {
		a.recentRowMenu(m, repo, services)
	})
}

// TODO(mygo 1.0): ui.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
func (a *app) recentRowActions(repo recentRepository, services ui.Services) {
	c := ui.Current()
	theme := c.Theme()
	ui.Row().Style(s.NoShrink(true), s.Align(s.Center)).Children(func() {
		if !repo.EditorOnly {
			// Existing checkouts are one click away from the row, without
			// opening the source repository first or replacing the whole row.
			worktrees := navButtonBase().Style(s.Width(28), s.Height(30), s.Radius(theme.Radius), s.Align(s.Center), s.Justify(s.Center)).
				Label(tr("Open worktree") + " " + repo.Path).
				Tooltip(tr("Choose a main or linked worktree to open"))
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			if worktrees.Hovered() {
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				worktrees.Background(s.Palette.SurfacePressed)
			}
			worktrees.Children(func() {
				ui.Icon(worktreesIcon).Style(s.FontSize(16), s.TextColor(s.Palette.TextMuted))
			})
			// Only the card whose menu is active owns the shared open state.
			// Binding every row to it makes the next row steal and close the
			// menu during the same frame, when several rows are visible.
			menuOptions := ui.PopoverMenuButtonOptions{At: s.AnchorBottomEnd, Self: s.AnchorTopEnd}
			if a.homeWorktrees.source == repo.Path {
				menuOptions.Open = &a.homeWorktrees.menuOpen
			}
			worktrees.PopoverMenuButton(func(m *ui.Menu) {
				a.homeWorktreeMenu(m, repo.Path)
			}, menuOptions)
		}
		editorTooltip := "Open this repository in the editor"
		if repo.EditorOnly {
			editorTooltip = "Open this folder in the editor"
		}
		editor := navButtonBase().Style(s.Width(28), s.Height(30), s.Radius(theme.Radius), s.Align(s.Center), s.Justify(s.Center)).
			Label(trf("Open %s in editor", repo.Path)).
			Tooltip(tr(editorTooltip))
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if editor.Hovered() {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			editor.Background(s.Palette.SurfacePressed)
		}
		editor.Children(func() {
			ui.Icon(fileCodeIcon).Style(s.FontSize(16), s.TextColor(s.Palette.TextMuted))
		})
		editor.OnClick(func() {
			a.openRecentInEditor(repo.Path)
		})
		more := navButtonBase().Style(s.Width(28), s.Height(30), s.Radius(theme.Radius), s.Align(s.Center), s.Justify(s.Center)).
			Label(tr("More actions") + " " + repo.Path).Tooltip(tr("More actions"))
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if more.Hovered() {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			more.Background(s.Palette.SurfacePressed)
		}
		more.Children(func() {
			ui.Icon(moreIcon).Style(s.FontSize(16), s.TextColor(s.Palette.TextMuted))
		})
		more.PopoverMenuButton(func(m *ui.Menu) {
			a.recentRowMenu(m, repo, services)
		}, ui.PopoverMenuButtonOptions{At: s.AnchorBottomEnd, Self: s.AnchorTopEnd})
	})
}

// TODO(mygo 1.0): ui.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
// recentRowMenu is shared by the More button and the row’s context menu.
func (a *app) recentRowMenu(m *ui.Menu, repo recentRepository, services ui.Services) {
	m.Item(tr("Open")).OnClick(func() {
		a.openRecent(repo.Path)
	})
	m.Item(tr("Open in editor")).OnClick(func() {
		a.openRecentInEditor(repo.Path)
	})
	// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
	if !repo.EditorOnly && a.openTab != nil && m.Item(tr("Open in new tab")).Chosen() {
		a.openTab(repo.Path, a.pickerOpenPolicy())
	}
	// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
	if !repo.EditorOnly && m.Item(tr("Open worktree")).Chosen() {
		a.openHomeWorktrees(repo.Path)
	}
	pinLabel := "Pin to top"
	if repo.Pinned {
		pinLabel = "Unpin from top"
	}
	m.Item(tr(pinLabel)).OnClick(func() {
		a.setRecentPinned(repo.Path, repo.EditorOnly, !repo.Pinned)
	})
	m.Item(tr("Copy path")).OnClick(func() {
		a.notifyCopied(services, "repository path", repo.Path)
	})
	m.Item(tr("Rename")).OnClick(func() {
		a.openRecentRename(repo.Path)
	})
	// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
	if !repo.EditorOnly && m.Item(tr("Git hosting settings")).Chosen() {
		a.openHostingAccessForRepository(repo.Path)
	}
	// TODO(mygo 1.0): this handler changes a.pendingForget, a.pendingForgetEditorOnly, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	m.Item(tr("Remove from list")).OnClick(func() {
		// The menu must not rewrite the list this build is reading;
		// view() applies it next pass.
		a.pendingForget = repo.Path
		a.pendingForgetEditorOnly = repo.EditorOnly
	})
}

// sortVisibleRecent orders the filtered list by the clicked column. The default,
// last opened with the newest first, is the history's own order and is left
// alone; the sort is stable, so ties keep that order.
func (a *app) sortVisibleRecent() {
	repos := a.recentRepositories
	// Pinned cards stay on top in every order; the sort only orders each group.
	defer slices.SortStableFunc(a.visibleRecent, func(left, right int) int {
		switch {
		case repos[left].Pinned == repos[right].Pinned:
			return 0
		case repos[left].Pinned:
			return -1
		}
		return 1
	})
	if !a.recentSortByName && !a.recentSortReversed {
		return
	}
	slices.SortStableFunc(a.visibleRecent, func(left, right int) int {
		var order int
		if a.recentSortByName {
			order = strings.Compare(strings.ToLower(repos[left].displayName()), strings.ToLower(repos[right].displayName()))
		} else {
			// Newest first.
			order = cmp.Compare(repos[right].LastOpened, repos[left].LastOpened)
		}
		if a.recentSortReversed {
			order = -order
		}
		return order
	})
}

// recentSortHeader is one column title that sorts by itself when clicked: a
// first click picks the column, the next ones flip its direction. The active
// column shows its direction with a sort icon; the other shows one on hover.
// Each column starts in the direction people expect: names from A to Z, and
// times with the newest first.
func (a *app) recentSortHeader(label string, byName bool, width float32) {
	c := ui.Current()
	theme := c.Theme()
	active := a.recentSortByName == byName
	name := strings.ToLower(tr(label))
	button := navButtonBase().Style(s.Padding(2, 0), s.Align(s.Center), s.Justify(s.Start), s.Gap(5))
	button.Label(trf("Sort by %s", name)).Checked(active)
	tooltip := trf("Sort by %s", name)
	switch {
	case active && !a.recentSortReversed:
		tooltip = trf("Sorted by %s. Click to reverse.", name)
	case active:
		tooltip = trf("Sorted by %s, reversed. Click to restore.", name)
	}
	button.Tooltip(tooltip)
	if width > 0 {
		// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
		button.Width(width)
	} else {
		// TODO(mygo 1.0): .MinWidth is an attribute now: put s.MinWidth(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Grow is an attribute now: put s.Grow(…) in the element's Style, given a signal or a function of the state
		button.Grow(1).MinWidth(0)
	}
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	hovered := button.Hovered()
	// TODO(mygo 1.0): this handler changes a.recentSortReversed, a.recentSortByName, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	button.OnClick(func() {
		if active {
			a.recentSortReversed = !a.recentSortReversed
		} else {
			a.recentSortByName, a.recentSortReversed = byName, false
		}
	})
	button.Children(func() {
		color, alpha := s.Palette.TextMuted, float32(0.55)
		if active {
			color, alpha = s.Palette.Text, 1
		}
		ui.Text(tr(label)).Style(s.SingleLine(true), s.FontSize(theme.FontSize-1), s.TextColor(color), s.Shrink(1), s.MinWidth(0))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if active || hovered {
			// Names run A to Z and times newest first, so reversing flips each.
			glyph := sortDescendingIcon
			if byName != (active && a.recentSortReversed) {
				glyph = sortAscendingIcon
			}
			// TODO(mygo 1.0): .TextColor(color.Alpha(alpha)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(glyph).Style(s.FontSize(theme.FontSize-1), s.TextColor(color.Alpha(alpha)), s.NoShrink(true))
		}
	})
}

// openRecentInEditor opens the repository in a tab and lands on the Code page,
// where its files and the editor are, instead of on the page the settings pick.
func (a *app) openRecentInEditor(path string) {
	if !a.sectionVisible(sectionCode) {
		a.setSectionVisible(sectionCode, true)
		a.saveSettings()
	}
	a.startSectionOnce = sectionCode + 1
	a.openRecent(path)
}

// recentTimeWidth is the last-opened column's width, in the header and in every
// row, wide enough for its title and the sort icon beside it.
const recentTimeWidth = float32(112)
